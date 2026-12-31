package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strconv"
	"sync"

	"mddb/internal/aorta"
	"mddb/internal/appendix"
	"mddb/internal/bodycomp"
	"mddb/internal/bowel"
	"mddb/internal/entheses"
	json "mddb/internal/jsonx"
	"mddb/internal/spine"
	"mddb/internal/storage"
	"mddb/internal/vessels"
	"mddb/internal/wall"

	bolt "go.etcd.io/bbolt"
)

// Stored results of the analyses, so that they outlast the server and a report
// can show the earlier dates.
//
// A result is a document of the series, {series}/analyses/{slot}, with two slots
// for each analysis: one for the default options and one for the last others, so
// that nobody can fill the store by asking. The numbers themselves are too large
// for metadata and no text to search: they lie next to the masks, named by
// meta.maskBits like the bits of a mask (dicom_mask_store.go), and go with the
// document. The document goes with the series (deleteAnalysesOf).
//
// Measuring needs read permission only. The document is the module's own, like a
// cache, and holds nothing the caller chose except the options, so it is written
// for a reader too. A server that does not write now keeps the result in memory.

// dicomAnalysisCodec turns a result into bytes and back. The version grows when an
// analysis measures differently or its result changes, which makes the stored
// ones unusable.
type dicomAnalysisCodec struct {
	version int
	encode  func(any) ([]byte, error)
	decode  func([]byte) (any, error)
}

func decodeAnalysis[R any](data []byte) (any, error) {
	out := new(R)
	return out, json.Unmarshal(data, out)
}

var dicomAnalysisCodecs = map[string]dicomAnalysisCodec{
	dicomAnalysisSpine: {1, json.Marshal, decodeAnalysis[spine.Spine]},
	dicomAnalysisAorta: {1, json.Marshal, decodeAnalysis[aorta.Aorta]},
	dicomAnalysisBody: {1,
		func(v any) ([]byte, error) { return v.(*bodycomp.Body).Save() },
		func(data []byte) (any, error) { return bodycomp.Load(data) },
	},
	dicomAnalysisWall:     {5, json.Marshal, decodeAnalysis[wall.Wall]},
	dicomAnalysisBowel:    {1, json.Marshal, decodeAnalysis[bowel.Bowel]},
	dicomAnalysisVessels:  {1, json.Marshal, decodeAnalysis[vessels.Vessels]},
	dicomAnalysisAppendix: {1, json.Marshal, decodeAnalysis[appendix.Appendix]},
	dicomAnalysisEntheses: {2, json.Marshal, decodeAnalysis[entheses.Entheses]}, // 1 listed bone as dense foci
}

// dicomSavedAnalysis is what is stored. Options is the text a result is found by,
// see dicomAnalysisInput.name.
type dicomSavedAnalysis struct {
	Options string          `json:"options"`
	Result  json.RawMessage `json:"result"`
}

const (
	dicomAnalysesPart = "/analyses/"
	// dicomOtherOptions ends the slot of a result with other options.
	dicomOtherOptions = "-options"
)

// dicomAnalysisMu lets one result be stored at a time.
var dicomAnalysisMu sync.Mutex

func dicomAnalysisSlots(kind string) [2]string { return [2]string{kind, kind + dicomOtherOptions} }

func dicomAnalysisSlot(kind string, options any) string {
	slots := dicomAnalysisSlots(kind)
	if reflect.ValueOf(options).IsZero() {
		return slots[0]
	}
	return slots[1]
}

// savedAnalysis reads a stored result of the slices as they are now and the
// options it is found by; nil when there is none that can be used.
func (s *Server) savedAnalysis(collection string, d *dicomSeries, kind, slot string) (any, string) {
	doc, err := s.loadDocByRef(collection, d.key+dicomAnalysesPart+slot, dicomDocumentLang)
	if err != nil {
		return nil, ""
	}
	m, codec := dicomMeta(doc.Meta), dicomAnalysisCodecs[kind]
	if m.text(metaKind) != dicomKindAnalysis || m.text(dicomMetaAnalysisVersion) != strconv.Itoa(codec.version) || m.text(dicomMetaSeriesDigest) != dicomSeriesDigest(d.manifest) {
		return nil, ""
	}
	var saved dicomSavedAnalysis
	data, err := s.readAnalysis(maskRef{collection, doc.ID, m.text(dicomMetaMaskBits)})
	if err == nil {
		err = json.Unmarshal(data, &saved)
	}
	var result any
	if err == nil {
		result, err = codec.decode(saved.Result)
	}
	if err != nil {
		slog.Warn("a stored analysis cannot be read and will be made again", "analysis", kind, "err", err)
		return nil, ""
	}
	return result, saved.Options
}

// latestAnalysis returns a result of the slices as they are now and the options it
// is found by: the one with the default options before another, and one that
// could not be stored last. nil when the analysis was not made.
func (s *Server) latestAnalysis(collection string, d *dicomSeries, kind string) (any, string) {
	for _, slot := range dicomAnalysisSlots(kind) {
		if result, options := s.savedAnalysis(collection, d, kind, slot); result != nil {
			return result, options
		}
	}
	result, name := dicomAnalyses.latest(d.analysisName(kind))
	return result, name.options
}

// saveAnalysis stores a result in place of the one in its slot. The caller has
// the result already, so a failure is only logged.
func (s *Server) saveAnalysis(ctx context.Context, collection, seriesKey string, name dicomAnalysisName, options, result any) {
	if effectiveMode(s.Mode, s.Config.HTTP.Mode) == ModeRead || s.writeBlocked() != nil {
		return
	}
	data, err := dicomAnalysisCodecs[name.kind].encode(result)
	if err == nil {
		data, _ = json.Marshal(dicomSavedAnalysis{name.options, data}) // encoded already
		err = s.putAnalysis(ctx, collection, seriesKey, name, options, data)
	}
	if err != nil {
		slog.Warn("storing an analysis failed", "analysis", name.kind, "err", err)
	}
}

func (s *Server) putAnalysis(ctx context.Context, collection, seriesKey string, name dicomAnalysisName, options any, data []byte) error {
	series, err := s.loadDicomSeriesDoc(ctx, collection, seriesKey)
	if err != nil {
		return err
	}
	dicomAnalysisMu.Lock()
	defer dicomAnalysisMu.Unlock()
	key := series.Key + dicomAnalysesPart + dicomAnalysisSlot(name.kind, options)
	ref := maskRef{collection, genID(collection, key, dicomDocumentLang), newMaskBits()}
	m, from := dicomMeta{}, dicomMeta(series.Meta)
	m.set(metaKind, dicomKindAnalysis)
	m.set(metaParent, series.Key)
	for _, k := range []string{dicomMetaSubjectID, dicomMetaStudyUID, dicomMetaStudyDate} {
		m.set(k, from.text(k))
	}
	m.set(dicomMetaAnalysis, name.kind)
	m.set(dicomMetaAnalysisOptions, dicomAnalysisText(options))
	m.set(dicomMetaAnalysisVersion, strconv.Itoa(dicomAnalysisCodecs[name.kind].version))
	m.set(dicomMetaAnalysisSoftware, "mddbd "+VERSION)
	m.set(dicomMetaSeriesDigest, name.digest)
	m.set(dicomMetaMaskBits, ref.bits)
	text := "# Measurements of the " + name.kind + "\n\nMade by the server in this series. The numbers are stored beside this document and shown by the imaging module."
	if err = s.writeAnalysis(ref, data); err == nil {
		_, _, err = s.dicomChildWriter(collection, series).putDocument(key, m, text, false, writeCondition{})
	}
	s.deleteMask(collection, ref.docID) // whichever numbers the document does not name
	if err == nil {
		err = s.dropDicomOrphan(collection, series.Key, key)
	}
	return err
}

func (s *Server) writeAnalysis(ref maskRef, data []byte) error {
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	_, _ = z.Write(data) // a buffer takes everything
	_ = z.Close()
	sealed, err := sealForCollection(packed.Bytes(), ref.collection)
	if err == nil {
		w := &volumeWriter{s: s, ref: volumeRef{collection: ref.collection}}
		err = errors.Join(w.queue(volumeChunk{ref.key(0), sealed}, len(sealed)), w.flush())
	}
	return err
}

func (s *Server) readAnalysis(ref maskRef) ([]byte, error) {
	var packed []byte
	err := s.DBViewC(ref.collection, func(tx *bolt.Tx) error {
		if b := tx.Bucket(bucketVolumes); b != nil {
			opened, err := maybeDecrypt(b.Get(ref.key(0)))
			packed = bytes.Clone(opened)
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

// deleteAnalysesOf removes the stored results of a series that is deleted or that
// another import describes differently.
func (s *Server) deleteAnalysesOf(collection string, deleted *storage.Doc) {
	if first(deleted.Meta[metaKind]) != dicomKindSeries {
		return
	}
	for kind := range dicomAnalysisCodecs {
		for _, slot := range dicomAnalysisSlots(kind) {
			key := deleted.Key + dicomAnalysesPart + slot
			_, err := s.loadDocByRef(collection, key, dicomDocumentLang)
			if err == nil {
				err = s.deleteDocumentInternal(collection, key, dicomDocumentLang)
			}
			if err != nil && !errors.Is(err, errDocNotFound) {
				slog.Warn("removing an analysis of a series failed", "analysis", kind, "err", err)
			}
		}
	}
}
