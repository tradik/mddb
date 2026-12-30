package fts

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"mddb/internal/binlog"
	"mddb/internal/boltx"
	"mddb/internal/sliceutil"
	"sort"
	"strings"
	"unicode"

	json "mddb/internal/jsonx"

	bolt "go.etcd.io/bbolt"
)

var (
	bucketFTS      = []byte("fts")
	bucketFTSRev   = []byte("ftsrev")
	bucketFTSF     = []byte("ftsf")
	bucketFTSFMeta = []byte("ftsfmeta")
	bucketFTSFStat = []byte("ftsfstat")
	bucketFTSFRev  = []byte("ftsfrev")
)

// FTSIndex provides full-text search using an inverted index in BoltDB.
type FTSIndex struct {
	db              *bolt.DB
	router          *boltx.RouterSlot // #336: which file holds a collection; shared with every QueryView
	stopWords       map[string]bool
	binlog          *binlog.Binlog
	stemmer         Stemmer
	langRegistry    *LangRegistry
	synonymManager  *SynonymManager
	stopWordManager *StopWordManager
	pmiData         *PMIData
	// noStem is set only on a QueryView: it turns off every stemmer,
	// including the per-language ones the registry resolves.
	noStem bool
}

// QueryView returns the index as one request should see it: the same storage,
// with stemming and/or synonym expansion off for that request alone.
//
// The HTTP and hybrid handlers used to implement disableStem by setting the
// shared index's stemmer to nil for the duration of the request. Every other
// request in flight lost stemming meanwhile, and a document written at the
// same moment was indexed unstemmed, where no stemmed query would find it.
// The index holds only pointers, so a copy shares everything but the two
// switches.
func (f *FTSIndex) QueryView(noStem, noSynonyms bool) *FTSIndex {
	if f == nil || (!noStem && !noSynonyms) {
		return f
	}
	v := *f
	if noStem {
		v.stemmer = nil
		v.noStem = true
	}
	if noSynonyms {
		v.synonymManager = nil
	}
	return &v
}

// ForLang returns the index as a request in the given language should see
// it: the same storage, with that language's stemmer and stop words as the
// defaults every search mode tokenizes a query with. Only bm25f used to honour
// a request's language; a phrase, a boolean or a plain bm25 query was stemmed
// in the default language and missed documents indexed in another one.
// An empty language leaves the defaults as they are; an unknown one gets the
// registry's default language, as bm25f always did.
func (f *FTSIndex) ForLang(lang string) *FTSIndex {
	if f == nil || lang == "" {
		return f
	}
	v := *f
	v.stemmer, v.stopWords = f.resolveLang(lang)
	return &v
}

// SetStemmer sets the stemmer for term normalization.
func (f *FTSIndex) SetStemmer(s Stemmer) { f.stemmer = s }

// SetLangRegistry sets the language registry for multi-language FTS support.
func (f *FTSIndex) SetLangRegistry(r *LangRegistry) { f.langRegistry = r }

// SetSynonymManager sets the synonym manager for query expansion.
func (f *FTSIndex) SetSynonymManager(sm *SynonymManager) { f.synonymManager = sm }

// SetStopWordManager sets the stop word manager for per-collection custom stop words.
func (f *FTSIndex) SetStopWordManager(swm *StopWordManager) { f.stopWordManager = swm }

// SetBinlog sets the binlog for replication logging.
func (f *FTSIndex) SetBinlog(bl *binlog.Binlog) {
	f.binlog = bl
}

// Stemmer returns the active stemmer (nil when stemming is disabled).
func (f *FTSIndex) Stemmer() Stemmer { return f.stemmer }

// SynonymManager returns the active synonym manager (nil when disabled).
func (f *FTSIndex) SynonymManager() *SynonymManager { return f.synonymManager }

// LangRegistry returns the language registry (nil when multi-language FTS is off).
func (f *FTSIndex) LangRegistry() *LangRegistry { return f.langRegistry }

// FTSResult represents a full-text search result.
type FTSResult struct {
	DocID        string   `json:"docId"`
	Score        float64  `json:"score"`
	MatchedTerms []string `json:"matchedTerms"`
}

// fieldTermEntry is used in the field-level reverse index for BM25F cleanup.
type fieldTermEntry struct {
	Field string `json:"f"`
	Term  string `json:"t"`
}

// NewFTSIndex creates a new full-text search index.
func NewFTSIndex(db *bolt.DB) *FTSIndex {
	return &FTSIndex{
		db:        db,
		router:    new(boltx.RouterSlot),
		stopWords: defaultStopWords,
	}
}

// SetRouter makes the index read and write each collection in the file the
// router names (#336). Without one, everything goes to the db it was built on.
func (f *FTSIndex) SetRouter(r boltx.Router) { f.router.Set(r) }

func (f *FTSIndex) rt() boltx.Router { return f.router.Get(f.db) }

// view and update run a transaction on the file holding collection.
func (f *FTSIndex) view(collection string, fn func(*bolt.Tx) error) error {
	return boltx.View(f.rt(), collection, fn)
}

func (f *FTSIndex) update(collection string, fn func(*bolt.Tx) error) error {
	return boltx.Update(f.rt(), collection, fn)
}

// Reload points the index at a freshly swapped database handle after a
// restore, and drops the in-memory PMI data built from the old one. The caller
// must hold the server's restore write lock, so no search is mid-flight on the
// old handle (SEC-015/SEC-016).
func (f *FTSIndex) Reload(db *bolt.DB) {
	f.db = db
	if f.pmiData != nil {
		f.pmiData = NewPMIData()
	}
}

// EnsureBuckets creates the FTS buckets if they don't exist.
func (f *FTSIndex) EnsureBuckets() error {
	return boltx.EnsureBuckets(f.db, bucketFTS, bucketFTSRev, bucketFTSF, bucketFTSFMeta, bucketFTSFStat, bucketFTSFRev, bucketFTSPos)
}

// Tokenize splits text into a frequency map of normalized terms.
// If a stemmer is configured, terms are stemmed after stop word filtering.
func (f *FTSIndex) Tokenize(text string) map[string]int {
	terms := make(map[string]int)
	text = strings.ToLower(text)

	var word strings.Builder
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			word.WriteRune(r)
		} else {
			if word.Len() >= 2 {
				w := word.String()
				if !f.stopWords[w] {
					if f.stemmer != nil {
						w = f.stemmer.Stem(w)
					}
					terms[w]++
				}
			}
			word.Reset()
		}
	}
	if word.Len() >= 2 {
		w := word.String()
		if !f.stopWords[w] {
			if f.stemmer != nil {
				w = f.stemmer.Stem(w)
			}
			terms[w]++
		}
	}
	return terms
}

// TokenizeQuery tokenizes query text and expands with synonyms.
func (f *FTSIndex) TokenizeQuery(collection, text string) map[string]int {
	terms := f.Tokenize(text)
	if f.synonymManager == nil {
		mergeCodeQueryTerms(terms, text, f.stopWords)
		return terms
	}
	// Expand with synonyms
	expanded := make(map[string]int, len(terms)*2)
	for term, count := range terms {
		expanded[term] = count
		synonyms := f.synonymManager.Expand(collection, []string{term})
		for _, syn := range synonyms {
			if syn == term {
				continue
			}
			// Stem the synonym too
			stemmed := syn
			if f.stemmer != nil {
				stemmed = f.stemmer.Stem(syn)
			}
			if _, exists := expanded[stemmed]; !exists {
				expanded[stemmed] = 1
			}
		}
	}
	mergeCodeQueryTerms(expanded, text, f.stopWords)
	return expanded
}

// resolveLang returns the stemmer and stop words for the given language code.
// If no lang registry or language is configured, falls back to defaults.
func (f *FTSIndex) resolveLang(lang string) (Stemmer, map[string]bool) {
	if f.langRegistry != nil && lang != "" {
		cfg := f.langRegistry.Resolve(lang)
		if cfg != nil {
			if f.noStem {
				return nil, cfg.StopWords
			}
			return cfg.Stemmer, cfg.StopWords
		}
	}
	return f.stemmer, f.stopWords
}

// TokenizeLang tokenizes text using the stemmer and stop words for the given language.
func (f *FTSIndex) TokenizeLang(text, lang string) map[string]int {
	stemmer, stopWords := f.resolveLang(lang)
	terms := make(map[string]int)
	text = strings.ToLower(text)

	var word strings.Builder
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			word.WriteRune(r)
		} else {
			if word.Len() >= 2 {
				w := word.String()
				if !stopWords[w] {
					if stemmer != nil {
						w = stemmer.Stem(w)
					}
					terms[w]++
				}
			}
			word.Reset()
		}
	}
	if word.Len() >= 2 {
		w := word.String()
		if !stopWords[w] {
			if stemmer != nil {
				w = stemmer.Stem(w)
			}
			terms[w]++
		}
	}
	return terms
}

// TokenizeQueryLang tokenizes query text with synonym expansion, language-aware.
func (f *FTSIndex) TokenizeQueryLang(collection, text, lang string) map[string]int {
	terms := f.TokenizeLang(text, lang)
	_, stopWords := f.resolveLang(lang)
	if f.synonymManager == nil {
		mergeCodeQueryTerms(terms, text, stopWords)
		return terms
	}
	stemmer, _ := f.resolveLang(lang)
	expanded := make(map[string]int, len(terms)*2)
	for term, count := range terms {
		expanded[term] = count
		synonyms := f.synonymManager.Expand(collection, []string{term})
		for _, syn := range synonyms {
			if syn == term {
				continue
			}
			stemmed := syn
			if stemmer != nil {
				stemmed = stemmer.Stem(syn)
			}
			if _, exists := expanded[stemmed]; !exists {
				expanded[stemmed] = 1
			}
		}
	}
	mergeCodeQueryTerms(expanded, text, stopWords)
	return expanded
}

// IndexWithLang adds or updates the FTS index for a document using language-specific tokenization.
func (f *FTSIndex) IndexWithLang(collection, docID, content, lang string) error {
	terms := f.TokenizeLang(content, lang)
	if len(terms) == 0 {
		return nil
	}

	var bo binlog.BinlogOps
	err := f.update(collection, bo.InTx(f.binlog, func(tx *bolt.Tx) error {
		return f.indexTermsInTx(tx, &bo, putNow, collection, docID, terms)
	}))
	err = bo.Settle(f.binlog, err)
	if err == nil {
		f.InvalidatePMI(collection)
	}
	return err
}

// indexTermsInTx writes one document's inverted-index entries inside a caller's
// transaction. Split out of IndexWithLang so a bulk import can index many
// documents in a single transaction (GO-027) while running exactly the same
// logic — the batch path cannot drift from the single-document one because
// there is only one implementation.
func (f *FTSIndex) indexTermsInTx(tx *bolt.Tx, bo *binlog.BinlogOps, put putFunc, collection, docID string, terms map[string]int) error {
	bFTS := tx.Bucket(bucketFTS)
	bRev := tx.Bucket(bucketFTSRev)

	// Remove old entries via reverse index
	revKey := ftsRevKey(collection, docID)
	if old := bRev.Get(revKey); old != nil {
		oldTerms := strings.Split(string(old), ",")
		for _, term := range oldTerms {
			if term != "" {
				k := ftsKey(collection, term, docID)
				_ = bFTS.Delete(k)
				bo.Delete("fts", k)
			}
		}
	}

	// Store new entries
	termList := make([]string, 0, len(terms))
	for term, count := range terms {
		var buf [4]byte
		binary.LittleEndian.PutUint32(buf[:], uint32(count)) // #nosec G115 -- value always positive and bounded
		k := ftsKey(collection, term, docID)
		if err := put(bFTS, k, buf[:]); err != nil {
			return err
		}
		bo.Put("fts", k, buf[:])
		termList = append(termList, term)
	}

	// Store reverse index. Sorted because the list comes from a Go map, whose
	// iteration order is randomised: without this, indexing the same document
	// twice writes different bytes for the same content, which defeats content
	// hashing and makes two replicas' indexes impossible to compare. Order
	// carries no meaning here — the list is only ever split to delete a
	// document's previous terms.
	sort.Strings(termList)
	revVal := []byte(strings.Join(termList, ","))
	bo.Put("ftsrev", revKey, revVal)
	if err := bRev.Put(revKey, revVal); err != nil {
		return err
	}

	// Store BM25 metadata
	var docLength uint32
	for _, count := range terms {
		docLength += uint32(count) // #nosec G115 -- value always positive and bounded
	}
	return f.IndexBM25Meta(tx, collection, docID, docLength)
}

// IndexFieldsWithLang indexes a document's fields using language-specific tokenization.
func (f *FTSIndex) IndexFieldsWithLang(collection, docID string, fields map[string]string, lang string) error {
	fieldTokens := make(map[string]map[string]int, len(fields))
	for field, text := range fields {
		tokens := f.TokenizeLang(text, lang)
		if len(tokens) > 0 {
			fieldTokens[field] = tokens
		}
	}
	if len(fieldTokens) == 0 {
		return nil
	}

	return f.update(collection, func(tx *bolt.Tx) error {
		return f.indexFieldTokensInTx(tx, putNow, collection, docID, fieldTokens)
	})
}

// indexFieldTokensInTx writes one document's per-field index entries inside a
// caller's transaction — the shared body behind IndexFieldsWithLang and the
// bulk path (GO-027). It replaces every field the document had.
func (f *FTSIndex) indexFieldTokensInTx(tx *bolt.Tx, put putFunc, collection, docID string, fieldTokens map[string]map[string]int) error {
	if err := f.removeFieldData(tx, collection, docID); err != nil {
		return err
	}
	b, ok := openFieldBuckets(tx)
	if !ok {
		return nil
	}
	var allEntries []fieldTermEntry
	for field, tokens := range fieldTokens {
		entries, err := writeFieldInTx(put, b, collection, field, docID, tokens)
		if err != nil {
			return err
		}
		allEntries = append(allEntries, entries...)
	}
	return putFieldRev(b.rev, ftsfRevKey(collection, docID), allEntries)
}

// fieldBuckets are the per-field index buckets of one transaction: the
// postings, the field lengths, the field statistics and the reverse index.
type fieldBuckets struct {
	postings, meta, stat, rev *bolt.Bucket
}

// openFieldBuckets returns tx's per-field index buckets; false when any of
// them is missing.
func openFieldBuckets(tx *bolt.Tx) (fieldBuckets, bool) {
	b := fieldBuckets{postings: tx.Bucket(bucketFTSF), meta: tx.Bucket(bucketFTSFMeta),
		stat: tx.Bucket(bucketFTSFStat), rev: tx.Bucket(bucketFTSFRev)}
	return b, b.postings != nil && b.meta != nil && b.stat != nil && b.rev != nil
}

// writeFieldInTx writes one field of one document: its postings, its length
// and its share of the field's collection statistics. It returns the field's
// reverse-index entries. The content field is skipped: BM25F reads it from
// the main index (#317).
func writeFieldInTx(put putFunc, b fieldBuckets, collection, field, docID string, tokens map[string]int) ([]fieldTermEntry, error) {
	if field == contentField || len(tokens) == 0 {
		return nil, nil
	}
	entries := make([]fieldTermEntry, 0, len(tokens))
	var docLength uint32
	for term, count := range tokens {
		var buf [4]byte
		binary.LittleEndian.PutUint32(buf[:], uint32(count)) // #nosec G115 -- value always positive and bounded
		if err := put(b.postings, ftsfKey(collection, field, term, docID), buf[:]); err != nil {
			return nil, err
		}
		entries = append(entries, fieldTermEntry{Field: field, Term: term})
		docLength += uint32(count) // #nosec G115 -- value always positive and bounded
	}

	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], docLength)
	if err := b.meta.Put(ftsfMetaKey(collection, field, docID), buf[:]); err != nil {
		return nil, err
	}

	sk := ftsfStatKey(collection, field)
	stats := decodeCollectionStats(b.stat.Get(sk))
	stats.TotalDocs++
	stats.TotalTerms += uint64(docLength)
	return entries, b.stat.Put(sk, encodeCollectionStats(stats))
}

// putFieldRev stores a document's field reverse index, sorted so identical
// input produces identical bytes, as the term lists are. A document with no
// field postings has no entry at all, so a document whose last meta field
// went away looks exactly like one that never had any.
func putFieldRev(bRev *bolt.Bucket, revKey []byte, entries []fieldTermEntry) error {
	if len(entries) == 0 {
		return bRev.Delete(revKey)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Field != entries[j].Field {
			return entries[i].Field < entries[j].Field
		}
		return entries[i].Term < entries[j].Term
	})
	revData, _ := json.Marshal(entries) // pairs of strings always encode
	return bRev.Put(revKey, revData)
}

// Index adds or updates the FTS index for a document.
func (f *FTSIndex) Index(collection, docID, content string) error {
	terms := f.Tokenize(content)
	if len(terms) == 0 {
		return nil
	}

	var bo binlog.BinlogOps
	err := f.update(collection, bo.InTx(f.binlog, func(tx *bolt.Tx) error {
		bFTS := tx.Bucket(bucketFTS)
		bRev := tx.Bucket(bucketFTSRev)

		// Remove old entries via reverse index
		revKey := ftsRevKey(collection, docID)
		if old := bRev.Get(revKey); old != nil {
			oldTerms := strings.Split(string(old), ",")
			for _, term := range oldTerms {
				if term != "" {
					k := ftsKey(collection, term, docID)
					_ = bFTS.Delete(k)
					bo.Delete("fts", k)
				}
			}
		}

		// Store new entries
		termList := make([]string, 0, len(terms))
		for term, count := range terms {
			var buf [4]byte
			binary.LittleEndian.PutUint32(buf[:], uint32(count)) // #nosec G115 -- value always positive and bounded
			k := ftsKey(collection, term, docID)
			if err := bFTS.Put(k, buf[:]); err != nil {
				return err
			}
			bo.Put("fts", k, buf[:])
			termList = append(termList, term)
		}

		// Store reverse index, sorted for a stable byte representation —
		// see the note in indexTermsInTx.
		sort.Strings(termList)
		revVal := []byte(strings.Join(termList, ","))
		bo.Put("ftsrev", revKey, revVal)
		if err := bRev.Put(revKey, revVal); err != nil {
			return err
		}

		// Store BM25 metadata (document length = sum of term frequencies)
		var docLength uint32
		for _, count := range terms {
			docLength += uint32(count) // #nosec G115 -- value always positive and bounded
		}
		return f.IndexBM25Meta(tx, collection, docID, docLength)
	}))
	err = bo.Settle(f.binlog, err)
	if err == nil {
		f.InvalidatePMI(collection)
	}
	return err
}

// Remove deletes all FTS entries for a document.
func (f *FTSIndex) Remove(collection, docID string) error {
	return f.RemoveDocs(collection, []string{docID})
}

// removeBatch bounds a write transaction in RemoveDocs: a collection delete
// removes tens of thousands of documents, and one transaction per document
// paid an fsync each.
const removeBatch = 1000

// RemoveDocs removes documents from every FTS structure — postings, BM25
// metadata, field data and positions — in transactions of up to removeBatch
// documents (#331: a deleted collection kept its whole index).
func (f *FTSIndex) RemoveDocs(collection string, docIDs []string) error {
	for start := 0; start < len(docIDs); start += removeBatch {
		end := min(start+removeBatch, len(docIDs))
		var bo binlog.BinlogOps
		err := f.update(collection, bo.InTx(f.binlog, func(tx *bolt.Tx) error {
			for _, docID := range docIDs[start:end] {
				if err := f.removeInTx(tx, &bo, collection, docID); err != nil {
					return err
				}
			}
			return nil
		}))
		err = bo.Settle(f.binlog, err)
		if err != nil {
			return err
		}
	}
	if len(docIDs) > 0 {
		f.InvalidatePMI(collection)
	}
	return nil
}

func (f *FTSIndex) removeInTx(tx *bolt.Tx, bo *binlog.BinlogOps, collection, docID string) error {
	bFTS := tx.Bucket(bucketFTS)
	bRev := tx.Bucket(bucketFTSRev)

	revKey := ftsRevKey(collection, docID)
	if old := bRev.Get(revKey); old != nil {
		oldTerms := strings.Split(string(old), ",")
		for _, term := range oldTerms {
			if term != "" {
				k := ftsKey(collection, term, docID)
				_ = bFTS.Delete(k)
				bo.Delete("fts", k)
			}
		}
	}
	// Clean up BM25 metadata
	if err := f.RemoveBM25Meta(tx, collection, docID); err != nil {
		return err
	}
	// Clean up field-level FTS data (BM25F)
	if err := f.removeFieldData(tx, collection, docID); err != nil {
		return err
	}
	// Clean up positional index
	f.removePositionsInTx(tx, collection, docID)
	// The signature goes with the postings it describes (#367); it is not
	// in the binlog, see fts_incremental.go.
	_ = bRev.Delete(ftsSigKey(collection, docID))
	bo.Delete("ftsrev", revKey)
	return bRev.Delete(revKey)
}

// Search performs a full-text search and returns matching document IDs with scores.
func (f *FTSIndex) Search(collection, query string, limit int) ([]FTSResult, error) {
	queryTerms := f.TokenizeQuery(collection, query)
	if len(queryTerms) == 0 {
		return nil, nil
	}

	type docScore struct {
		id           string
		totalTF      float64
		matchedTerms []string
	}

	scores := make(map[string]*docScore)

	err := f.view(collection, func(tx *bolt.Tx) error {
		bFTS := tx.Bucket(bucketFTS)
		if bFTS == nil {
			return nil
		}

		for _, term := range sortedKeys(queryTerms) {
			prefix := ftsKey(collection, term, "")
			c := bFTS.Cursor()
			for k, v := c.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = c.Next() {
				// Extract docID from key
				docID := string(k[len(prefix):])
				if docID == "" {
					continue
				}

				tf := float64(1)
				if len(v) >= 4 {
					tf = float64(binary.LittleEndian.Uint32(v))
				}
				// Use log(1+tf) to dampen high frequency terms
				logTF := math.Log1p(tf)

				ds, ok := scores[docID]
				if !ok {
					ds = &docScore{id: docID}
					scores[docID] = ds
				}
				ds.totalTF += logTF
				ds.matchedTerms = append(ds.matchedTerms, term)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Score = (matched terms / total query terms) * average log TF
	queryTermCount := float64(len(queryTerms))
	results := make([]FTSResult, 0, len(scores))
	for _, ds := range scores {
		matchRatio := float64(len(ds.matchedTerms)) / queryTermCount
		avgTF := ds.totalTF / float64(len(ds.matchedTerms))
		score := matchRatio * (0.5 + 0.5*math.Min(avgTF/5.0, 1.0)) // normalize

		results = append(results, FTSResult{
			DocID:        ds.id,
			Score:        score,
			MatchedTerms: sliceutil.Unique(ds.matchedTerms),
		})
	}

	return rankResults(results, limit), nil
}

// ftsKey builds the FTS bucket key.
func ftsKey(collection, term, docID string) []byte {
	return []byte(fmt.Sprintf("fts|%s|%s|%s", collection, term, docID))
}

// ftsRevKey builds the FTS reverse lookup key.
func ftsRevKey(collection, docID string) []byte {
	return []byte(fmt.Sprintf("ftsrev|%s|%s", collection, docID))
}

// --- Field-level FTS key builders (BM25F) ---

func ftsfKey(collection, field, term, docID string) []byte {
	return []byte(fmt.Sprintf("ftsf|%s|%s|%s|%s", collection, field, term, docID))
}

func ftsfMetaKey(collection, field, docID string) []byte {
	return []byte(fmt.Sprintf("ftsfmeta|%s|%s|%s", collection, field, docID))
}

func ftsfStatKey(collection, field string) []byte {
	return []byte(fmt.Sprintf("ftsfstat|%s|%s", collection, field))
}

func ftsfRevKey(collection, docID string) []byte {
	return []byte(fmt.Sprintf("ftsfrev|%s|%s", collection, docID))
}

// removeFieldData removes all field-level FTS data for a document within a transaction.
func (f *FTSIndex) removeFieldData(tx *bolt.Tx, collection, docID string) error {
	bF := tx.Bucket(bucketFTSF)
	bRev := tx.Bucket(bucketFTSFRev)
	if bF == nil || bRev == nil {
		return nil
	}

	revKey := ftsfRevKey(collection, docID)
	old := bRev.Get(revKey)
	if old == nil {
		return nil
	}

	var entries []fieldTermEntry
	if err := json.Unmarshal(old, &entries); err != nil {
		return bRev.Delete(revKey)
	}

	// Collect unique fields and delete term entries
	fields := make(map[string]bool)
	for _, e := range entries {
		_ = bF.Delete(ftsfKey(collection, e.Field, e.Term, docID))
		fields[e.Field] = true
	}
	for field := range fields {
		dropFieldLength(tx, collection, field, docID)
	}
	return bRev.Delete(revKey)
}

// dropFieldLength removes one field's length entry for a document and takes
// it out of the field's collection statistics. A field no document holds any
// more loses its statistics key, so the index matches one built without it.
func dropFieldLength(tx *bolt.Tx, collection, field, docID string) {
	bMeta, bStat := tx.Bucket(bucketFTSFMeta), tx.Bucket(bucketFTSFStat)
	if bMeta == nil || bStat == nil {
		return
	}
	mk := ftsfMetaKey(collection, field, docID)
	raw := bMeta.Get(mk)
	if len(raw) < 4 {
		_ = bMeta.Delete(mk)
		return
	}
	oldLen := uint64(binary.LittleEndian.Uint32(raw))
	sk := ftsfStatKey(collection, field)
	stats := decodeCollectionStats(bStat.Get(sk))
	if stats.TotalDocs > 0 {
		stats.TotalDocs--
	}
	stats.TotalTerms -= min(stats.TotalTerms, oldLen)
	if stats.TotalDocs == 0 {
		_ = bStat.Delete(sk)
	} else {
		_ = bStat.Put(sk, encodeCollectionStats(stats))
	}
	_ = bMeta.Delete(mk)
}

// IndexFields indexes a document's fields separately for BM25F scoring.
// Each field (e.g. "content", "meta.title") is tokenized and stored independently.
func (f *FTSIndex) IndexFields(collection, docID string, fields map[string]string) error {
	fieldTokens := make(map[string]map[string]int, len(fields))
	for field, text := range fields {
		tokens := f.Tokenize(text)
		if len(tokens) > 0 {
			fieldTokens[field] = tokens
		}
	}
	if len(fieldTokens) == 0 {
		return nil
	}
	return f.update(collection, func(tx *bolt.Tx) error {
		return f.indexFieldTokensInTx(tx, putNow, collection, docID, fieldTokens)
	})
}

// Default English stop words
var defaultStopWords = map[string]bool{
	"the": true, "be": true, "to": true, "of": true, "and": true,
	"in": true, "that": true, "have": true, "it": true, "for": true,
	"not": true, "on": true, "with": true, "he": true, "as": true,
	"you": true, "do": true, "at": true, "this": true, "but": true,
	"his": true, "by": true, "from": true, "they": true, "we": true,
	"say": true, "her": true, "she": true, "or": true, "an": true,
	"will": true, "my": true, "one": true, "all": true, "would": true,
	"there": true, "their": true, "what": true, "so": true, "up": true,
	"out": true, "if": true, "about": true, "who": true, "get": true,
	"which": true, "go": true, "me": true, "when": true, "make": true,
	"can": true, "like": true, "no": true, "just": true, "him": true,
	"know": true, "take": true, "come": true, "could": true, "than": true,
	"look": true, "use": true, "into": true, "some": true, "them": true,
	"see": true, "other": true, "then": true, "now": true, "only": true,
	"its": true, "also": true, "after": true, "way": true, "our": true,
	"how": true, "where": true, "most": true, "been": true, "is": true,
	"was": true, "are": true, "were": true, "had": true, "has": true,
	"did": true, "does": true, "am": true,
}
