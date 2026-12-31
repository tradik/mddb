package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mddb/internal/storage"
	"mime/multipart"
	"net/http"
	"path"
	"strconv"
	"strings"

	json "mddb/internal/jsonx"
)

const (
	defaultMaxUploadSize = 10 << 20  // 10 MB
	maxUploadSizeLimit   = 100 << 20 // 100 MB hard cap
)

// uploadBodyLimit caps a whole /v1/upload request body: the per-file hard cap
// times ten, for multi-file uploads and multipart overhead. A variable only so
// a test can lower it.
var uploadBodyLimit int64 = maxUploadSizeLimit * 10

var errUploadFields = errors.New("missing required fields: collection, lang")

// UploadResponse is the JSON response for a single uploaded file.
type UploadResponse struct {
	Key       string      `json:"key"`
	Format    string      `json:"format"`
	Converted bool        `json:"converted"`
	Doc       storage.Doc `json:"document"`
	// ConversionConfidence (0–1) and ConversionWarnings say how well a
	// converted file converted (GO-046); absent for Markdown and text.
	ConversionConfidence *float64 `json:"conversionConfidence,omitempty"`
	ConversionWarnings   []string `json:"conversionWarnings,omitempty"`
	// Parts are the further documents the file held: a mailbox's messages,
	// an email's convertible attachments, each with meta.parent.
	Parts []UploadResponse `json:"parts,omitempty"`
}

// UploadBatchResponse is the JSON response for multi-file upload.
type UploadBatchResponse struct {
	Added   int              `json:"added"`
	Updated int              `json:"updated"`
	Failed  int              `json:"failed"`
	Errors  []string         `json:"errors,omitempty"`
	Results []UploadResponse `json:"results,omitempty"`

	// What was imported from DICOM files (module dicom). Added and Updated
	// count each of its series, Failed each file and series that was refused.
	*dicomImportResult
}

// handleUpload handles POST /v1/upload (multipart/form-data).
//
// Form fields:
//
//	file / files[]  – one or more files (required)
//	collection      – target collection (required)
//	lang            – document language (required)
//	key             – document key; derived from filename when empty (optional)
//	meta            – JSON-encoded metadata map (optional)
//	ttl             – TTL in seconds (optional)
//	maxSize         – per-file size limit in bytes (optional, default 10 MB, max 100 MB)
//	extractImages   – "true": images in the files become image documents (RAG-010);
//	                  image files sent alongside a Markdown file are what its links name
//	fetchRemoteImages – "true": a Markdown image link to an http(s) URL is fetched
//
// Supported file types: see supportedFormatsHint (document_convert.go).
// Default (md/txt) is stored as-is; others are converted to markdown.
//
// With the dicom module on, DICOM files and ZIPs that hold them, recognised by
// content, go to the import (dicom_import.go) before the other files. They
// take the fields subjectId and bodyPart; lang, key and maxSize do not apply.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	release := noRelease
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		release() // the disk has its space back
	}()
	dicomOn := s.featureEnabled(FeatureDicom)
	resp := UploadBatchResponse{}
	if dicomOn {
		answer := &auditResponseWriter{ResponseWriter: w, status: http.StatusOK}
		w = answer
		// While the files are still there: they say whether they are DICOM.
		defer func() { s.auditDicomUpload(r, resp.dicomImportResult, answer.status) }()
	}

	if s.uploadsTakeDicom() {
		admitted, err := s.admitUpload(r)
		if err != nil {
			writeUploadRefusal(w, err)
			return
		}
		release = admitted
	}
	maxSize, parsed := s.parseUploadForm(w, r)
	if !parsed {
		return
	}

	collection := s.Aliases.Resolve(r.FormValue("collection")) // GO-044: multipart bodies skip the alias middleware
	lang := r.FormValue("lang")
	if collection == "" || lang == "" && !dicomOn {
		bad(w, errUploadFields)
		return
	}

	// Check write permission
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), collection, PermWrite); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	// Parse optional meta JSON
	var meta map[string][]string
	if raw := r.FormValue("meta"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &meta); err != nil {
			bad(w, fmt.Errorf("invalid meta JSON: %w", err))
			return
		}
	}

	keyOverride := r.FormValue("key")

	var ttl int64
	if v := r.FormValue("ttl"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			ttl = n
		}
	}

	// RAG-004: the ingest profile, as a multipart field. A typo must not fall
	// back silently — a caller who asked for "fast" and got the default would
	// see a slow upload and no reason why. ResolveIngestProfile validates the
	// name and returns that error.
	resolved, err := ResolveIngestProfile(&IngestOptionsHTTP{
		Profile:  r.FormValue("profile"),
		TextOnly: r.FormValue("textOnly") == "true",
	})
	if err != nil {
		bad(w, err)
		return
	}

	files := uploadedFiles(r.MultipartForm)
	if len(files) == 0 {
		bad(w, errors.New("no files uploaded; use field name 'file' or 'files[]'"))
		return
	}

	files, dicomParts := s.splitDicomUploads(files)
	if len(files) > 0 && lang == "" {
		bad(w, errUploadFields)
		return
	}
	if len(dicomParts) > 0 && !s.uploadDicom(w, r, collection, meta, ttl, dicomParts, &resp) {
		return
	}
	if len(files) == 0 {
		s.Metrics.IncOp("upload")
		ok(w, resp)
		return
	}

	// RAG-010: with extraction on, image files sent with Markdown files are
	// the files their links name, not documents of their own — except in a
	// collection of type images, where an image file is a document.
	images := s.imageOptionsFor(collection, r.FormValue("extractImages") == "true", r.FormValue("fetchRemoteImages") == "true", nil)
	if images.Extract && len(files) > 1 && !s.imagesCollection(collection) {
		var assets map[string][]byte
		files, assets = splitImageUploads(files)
		images.Local = localFiles(assets)
	}
	if len(files) == 0 {
		err := errors.New("only image files were uploaded; they are stored in a collection of type images")
		if len(dicomParts) == 0 {
			bad(w, err)
			return
		}
		resp.Failed++
		resp.Errors = append(resp.Errors, err.Error())
	}

	// Single file → simple response; multiple → batch response
	if len(files) == 1 && len(dicomParts) == 0 {
		res, err := s.processUploadedFile(r.Context(), files[0], collection, lang, keyOverride, meta, ttl, maxSize, resolved.TextOnly, images)
		if err != nil {
			bad(w, err)
			return
		}
		s.Metrics.IncOp("upload")
		ok(w, res)
		return
	}

	// Multi-file upload
	for _, fh := range files {
		res, err := s.processUploadedFile(r.Context(), fh, collection, lang, "", meta, ttl, maxSize, resolved.TextOnly, images)
		if err != nil {
			resp.Failed++
			resp.Errors = append(resp.Errors, fmt.Sprintf("%s: %s", fh.Filename, err.Error()))
			continue
		}
		resp.Results = append(resp.Results, *res)
		resp.Added++ // simplified: treats all as adds
	}

	s.Metrics.IncOp("upload")
	ok(w, resp)
}

// uploadedFiles collects the files of the field names clients use.
func uploadedFiles(form *multipart.Form) (files []*multipart.FileHeader) {
	for _, name := range []string{"file", "files[]", "files"} {
		files = append(files, form.File[name]...)
	}
	return files
}

// parseUploadForm reads the multipart form and returns the size limit of one
// file. When it reports false it has answered the request.
func (s *Server) parseUploadForm(w http.ResponseWriter, r *http.Request) (maxSize int64, ok bool) {
	// Cap the body before anything reads it. The FormValue("maxSize") below
	// parses the whole multipart body, so a cap applied after it (as this
	// handler used to) wrapped a body that had already been read to the end:
	// an upload of any size reached the multipart temp files on disk.
	bodyLimit, err := s.openUploadBody(w, r)
	if err != nil {
		writeUploadRefusal(w, err)
		return 0, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)

	// Determine max upload size
	maxSize = defaultMaxUploadSize
	if v := r.FormValue("maxSize"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			maxSize = n
		}
	}
	if maxSize > maxUploadSizeLimit {
		maxSize = maxUploadSizeLimit
	}

	if err := r.ParseMultipartForm(maxSize); err != nil { // #nosec G120 -- bounded by http.MaxBytesReader above
		var tooLarge *http.MaxBytesError
		if bodyLimit != uploadBodyLimit && errors.As(err, &tooLarge) {
			message := fmt.Sprintf("the upload is too large: more than %d bytes", bodyLimit)
			if bodyLimit == uploadUnnamedLimit {
				message += " without a collection: send the field collection before the files, or collection in the query"
			}
			writeAPIError(w, http.StatusRequestEntityTooLarge, message)
			return 0, false
		}
		if errors.Is(err, errUploadTooSlow) {
			writeAPIError(w, http.StatusRequestTimeout, errUploadTooSlow.Error())
			return 0, false
		}
		bad(w, fmt.Errorf("parse multipart: %w", err))
		return 0, false
	}
	return maxSize, true
}

// processUploadedFile reads a single multipart file, converts to markdown if needed,
// and stores via addDocument.
func (s *Server) processUploadedFile(ctx context.Context, fh *multipart.FileHeader, collection, lang, keyOverride string, baseMeta map[string][]string, ttl, maxSize int64, textOnly bool, images imageOptions) (*UploadResponse, error) {
	if fh.Size > maxSize {
		return nil, fmt.Errorf("file %q exceeds max size (%d bytes)", fh.Filename, maxSize)
	}

	data, err := readUpload(fh, maxSize)
	if err != nil {
		return nil, err
	}

	conv, err := s.convertFile(ctx, collection, formatFromFilename(fh.Filename), data, textOnly, images)
	if err != nil {
		return nil, err
	}
	// Extract frontmatter for md/txt files
	if !conv.Converted {
		conv.Markdown, baseMeta = mergeFrontmatter(conv.Markdown, baseMeta)
	}

	// Derive key
	key := keyOverride
	if key == "" {
		key = deriveKeyFromFilename(fh.Filename)
	}
	if key == "" {
		return nil, errors.New("cannot derive key from filename; provide key explicitly")
	}

	// The file's own document first, then what it held (GO-046).
	return s.storeUploadedDocs(collection, lang, ttl, convertedDocs(conv, key, uploadDocMeta(baseMeta, conv, fh.Filename)))
}

// mergeFrontmatter takes the frontmatter off a Markdown or text upload and
// returns the body with the upload's meta: the request's meta wins over the
// frontmatter's for a key both name.
func mergeFrontmatter(content string, baseMeta map[string][]string) (string, map[string][]string) {
	fmMeta, body := parseFrontmatter(content)
	if fmMeta == nil {
		return content, baseMeta
	}
	if baseMeta == nil {
		return body, fmMeta
	}
	for k, v := range fmMeta {
		if _, exists := baseMeta[k]; !exists {
			baseMeta[k] = v
		}
	}
	return body, baseMeta
}

// uploadDocMeta is a copy of baseMeta with what the upload records about the
// file: its format, its name, and whether it was converted.
func uploadDocMeta(baseMeta map[string][]string, conv conversion, filename string) map[string][]string {
	docMeta := make(map[string][]string, len(baseMeta)+3)
	for k, v := range baseMeta {
		docMeta[k] = v
	}
	docMeta["upload_format"] = []string{conv.Format}
	docMeta["upload_filename"] = []string{filename}
	if conv.Converted {
		docMeta["upload_converted"] = []string{"true"}
	}
	return docMeta
}

// storeUploadedDocs validates and stores the documents of one uploaded file.
// The first is the file's own document; the rest are its parts.
func (s *Server) storeUploadedDocs(collection, lang string, ttl int64, docs []convertedDoc) (*UploadResponse, error) {
	var res *UploadResponse
	for _, d := range docs {
		if err := s.checkMetaSchema(collection, d.Key, lang, d.Meta); err != nil {
			return res, fmt.Errorf("%s: %w", d.Key, err)
		}
		var saved storage.Doc
		if err := s.withImageBytes(collection, lang, d, func() (err error) {
			saved, _, err = s.addDocument(collection, d.Key, lang, d.Meta, d.Markdown, ttl, true)
			return err
		}); err != nil {
			return res, fmt.Errorf("%s: %w", d.Key, err)
		}
		r := uploadResult(d, saved)
		if res == nil {
			res = &r
		} else {
			res.Parts = append(res.Parts, r)
		}
	}
	return res, nil
}

// uploadResult is what an upload reports for one stored document, with the
// conversion's confidence and warnings when it was converted.
func uploadResult(d convertedDoc, saved storage.Doc) UploadResponse {
	r := UploadResponse{Key: d.Key, Format: d.Format, Converted: d.Converted, Doc: saved}
	if d.Converted {
		confidence := d.Confidence
		r.ConversionConfidence, r.ConversionWarnings = &confidence, d.Warnings
	}
	return r
}

// splitImageUploads separates the image files of an upload, read into a
// map by file name, from the files to store. An image file that cannot be
// read or is too large stays a file to store, and fails there with its
// reason.
func splitImageUploads(files []*multipart.FileHeader) ([]*multipart.FileHeader, map[string][]byte) {
	assets := map[string][]byte{}
	var rest []*multipart.FileHeader
	for _, fh := range files {
		if imageFormats[formatFromFilename(fh.Filename)] == "" || fh.Size > maxImageBytes {
			rest = append(rest, fh)
			continue
		}
		data, err := readUpload(fh, maxImageBytes)
		if err != nil {
			rest = append(rest, fh)
			continue
		}
		assets[fh.Filename] = data
	}
	return rest, assets
}

// readUpload reads an uploaded file of at most limit bytes.
func readUpload(fh *multipart.FileHeader, limit int64) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file %q exceeds max size (%d bytes)", fh.Filename, limit)
	}
	return data, nil
}

// deriveKeyFromFilename strips the extension and returns a URL-safe key.
func deriveKeyFromFilename(filename string) string {
	base := path.Base(filename)
	ext := path.Ext(base)
	if ext != "" {
		base = base[:len(base)-len(ext)]
	}
	base = strings.TrimSpace(base)
	// "." and ".." are not names — they are path operators, and consumers
	// that write a file per document key (ssg, wpexporter) would resolve them
	// against their output directory. A filename that yields one of these has
	// no usable key, and inventing one puts the document somewhere the caller
	// cannot find it (TEST-002).
	if base == "" || base == "." || base == ".." {
		return ""
	}
	// Replace spaces with hyphens, lowercase
	base = strings.ToLower(base)
	base = strings.ReplaceAll(base, " ", "-")
	return base
}

// ---------------------------------------------------------------------------
// Lightweight format converters (zero external dependencies)
// ---------------------------------------------------------------------------
