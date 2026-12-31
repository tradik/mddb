package main

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"slices"
)

// Receiving the form of a mask import. The collection is in the body, so the
// access gate cannot check it (its rule is ruleHandler) and this does, as the
// form arrives: first that the caller may write anywhere at all, then, before
// the volume is read, that they may write to the collection the form names.
// Nothing else in the request names a collection. How large the volume may be
// is known then too: the size of the series.

const (
	// dicomMaskFormBytes bounds everything in the form but the volume.
	dicomMaskFormBytes = 256 << 10
	dicomMaskFilePart  = "volume"
)

var errDicomMaskTooLarge = dicomErrorf(http.StatusRequestEntityTooLarge,
	"the form is too large: the volume holds one byte per voxel of the series, and the other parts are at most %d bytes", dicomMaskFormBytes)

// budgetBody is a request body that ends with errDicomMaskTooLarge once more
// than left bytes were read.
type budgetBody struct {
	io.ReadCloser

	left int64
}

func (b *budgetBody) Read(p []byte) (int, error) {
	if b.left < 0 {
		return 0, errDicomMaskTooLarge
	}
	n, err := b.ReadCloser.Read(p[:min(int64(len(p)), b.left+1)])
	if b.left -= int64(n); b.left < 0 {
		return n, errDicomMaskTooLarge
	}
	return n, err
}

// dicomMaskUpload is a form on its way in. The volume goes to a temporary file,
// so that a slow client holds neither memory nor a search slot.
type dicomMaskUpload struct {
	s    *Server
	w    http.ResponseWriter
	file *os.File
	// places are the places taken in the limits, to be released.
	places []func()
}

// close removes the temporary file and then gives the places back, whatever
// became of the request.
func (u *dicomMaskUpload) close() {
	if u.file != nil {
		_ = u.file.Close()
		_ = os.Remove(u.file.Name())
	}
	for _, release := range u.places {
		release()
	}
}

// hold keeps a place until close.
func (u *dicomMaskUpload) hold(release func(), err error) error {
	if err == nil {
		u.places = append(u.places, release)
	}
	return err
}

// receive reads the form.
func (u *dicomMaskUpload) receive(r *http.Request) (*dicomMaskImport, error) {
	if err := u.s.mayUploadMask(r.Context()); err != nil {
		return nil, err
	}
	if err := u.hold(uploads.take(r.Context())); err != nil {
		return nil, err
	}
	body := &budgetBody{newPacedBody(r.Body, http.NewResponseController(u.w)), dicomMaskFormBytes}
	r.Body = body
	form, err := r.MultipartReader()
	if err != nil {
		return nil, dicomInvalid("the request must be a multipart/form-data form")
	}
	fields, volume, err := readMaskFields(form)
	if err != nil {
		return nil, err
	}
	req, err := newDicomMaskImport(u.s.Aliases.Resolve(fields["collection"]), fields)
	if err != nil {
		return nil, err
	}
	if err := u.s.authorize(r.Context(), ruleWrite, []string{req.Collection}); err != nil {
		return nil, dicomDenied(err)
	}
	size, _, err := u.s.maskVolumeSize(r.Context(), req)
	if err != nil {
		return nil, err
	}
	// A volume that does not compress grows by less than a thousandth.
	allowed := size + size>>10 + dicomMaskFormBytes
	if r.ContentLength > allowed {
		return nil, errDicomMaskTooLarge
	}
	body.left += allowed - dicomMaskFormBytes
	if u.file, err = os.CreateTemp("", "mddb-mask-*"); err != nil {
		return nil, err
	}
	if _, err := io.Copy(u.file, maskFormReader{volume}); err != nil {
		return nil, err
	}
	// Read to its end, the request may take as long as the answer needs.
	if _, err := io.Copy(io.Discard, maskFormReader{body}); err != nil {
		return nil, err
	}
	req.volume = u.file
	// The masks made of the volume take as much memory as the images of an
	// import. Not before it is here: a slow transfer would keep imports waiting.
	return req, u.hold(takeDicomImportSlot())
}

// mayUploadMask refuses a caller who cannot write to any collection.
func (s *Server) mayUploadMask(ctx context.Context) error {
	if !s.authOn() {
		return nil
	}
	err := s.authorize(ctx, ruleAuthenticated, nil)
	if err == nil {
		err = s.AuthManager.checkUpload(ctx, "")
	}
	if err != nil {
		return dicomDenied(err)
	}
	return nil
}

// dicomDenied is the answer of the access gate as an error.
func dicomDenied(err error) error {
	if errors.Is(err, ErrUnauthorized) {
		return dicomErrorf(http.StatusUnauthorized, "unauthorized")
	}
	return dicomErrorf(http.StatusForbidden, "forbidden")
}

// maskFormReader reads a part of the form or its rest. Its errors are refusals:
// what fails is the request, not the server.
type maskFormReader struct{ io.Reader }

func (r maskFormReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = maskFormError(err)
	}
	return n, err
}

func maskFormError(err error) error {
	switch {
	case errors.Is(err, errDicomMaskTooLarge):
		return errDicomMaskTooLarge
	case errors.Is(err, errUploadTooSlow):
		return dicomErrorf(http.StatusRequestTimeout, "%s", errUploadTooSlow)
	}
	return dicomInvalid("the form is damaged or incomplete")
}

// readMaskFields reads the fields in front of the volume and returns them with
// the part that holds it.
func readMaskFields(form *multipart.Reader) (map[string]string, *multipart.Part, error) {
	fields := map[string]string{}
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, nil, dicomInvalid("the form has no part %s", dicomMaskFilePart)
		}
		if err != nil {
			return nil, nil, maskFormError(err)
		}
		name := part.FormName()
		if name == dicomMaskFilePart {
			return fields, part, nil
		}
		if _, twice := fields[name]; twice || !slices.Contains([]string{"collection", "key", "labels"}, name) {
			return nil, nil, dicomInvalid("the form holds collection, key and labels, each once, and then %s", dicomMaskFilePart)
		}
		value, err := io.ReadAll(maskFormReader{part})
		if err != nil {
			return nil, nil, err
		}
		fields[name] = string(value)
	}
}

// maskVolumeSize is the number of bytes an uncompressed volume has, and how many
// of its masks are held at once. It refuses a series no mask can be stored for
// and one whose masks take too much memory.
func (s *Server) maskVolumeSize(ctx context.Context, req *dicomMaskImport) (size int64, batch int, err error) {
	series, err := s.openDicomSeries(ctx, req.Collection, req.Key)
	if err == nil {
		err = series.checkHU()
	}
	if err != nil {
		return 0, 0, err
	}
	batch, err = dicomMaskBatch(dicomDims(series.manifest), len(req.labels))
	return series.sliceValues() * int64(len(series.manifest.Slices)), batch, err
}

// openMaskVolume returns the uncompressed volume from its beginning. It is gzip
// when it starts like it and does not have the size of an uncompressed volume,
// whose first labels may look the same.
func openMaskVolume(file io.ReadSeeker, size int64) (r io.Reader, compressed bool, err error) {
	stored, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, false, err
	}
	head := make([]byte, 2)
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, false, err
	}
	_, _ = io.ReadFull(file, head) // a volume this short is refused for its size
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, false, err
	}
	if stored == size || head[0] != 0x1f || head[1] != 0x8b {
		return file, false, nil
	}
	unpacked, err := gzip.NewReader(file)
	if err != nil {
		return nil, true, errDicomMaskGzip
	}
	return io.LimitReader(unpacked, size+1), true, nil
}

var errDicomMaskGzip = dicomInvalid("the volume is damaged: it cannot be unpacked as gzip")
