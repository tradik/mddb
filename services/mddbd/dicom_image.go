package main

import (
	"cmp"
	"context"
	"image"
	"net/http"

	"mddb/internal/dicom"
)

// GET /v1/dicom/image and the dicom_image tool: one slice, or a coronal or
// sagittal image through all of them (dicom_plane.go), drawn with a window.
// dicom_image_answer.go sends it.

// dicomImageResult is a drawn slice and what a reader has to know about it.
type dicomImageResult struct {
	Image *image.Gray
	Info  dicomImageInfo
	// RecognizableDeclared: a file of the series says that a person can be
	// recognized, see dicomBurnedInPolicy.checkRecognizable.
	RecognizableDeclared bool
	// png is Image as a REST answer sends it, see dicomImagePNG.
	png []byte
}

// dicomImageInfo describes a drawn slice: the headers of the REST answer, the
// text of the tool's.
type dicomImageInfo struct {
	Key       string `json:"key"`
	StudyDate string `json:"studyDate"`
	Modality  string `json:"modality"`
	Plane     string `json:"plane"`
	Index     int    `json:"index"`
	// IndexCount is the number of images in this plane, SliceCount that of the
	// stored slices.
	IndexCount int `json:"indexCount"`
	SliceCount int `json:"sliceCount"`
	// Rows and Columns are the size of the source image.
	Rows    int `json:"rows"`
	Columns int `json:"columns"`
	// WindowCenter and WindowWidth are the window the image was drawn with, in
	// Unit: HU, or empty for uncalibrated values.
	WindowCenter float64 `json:"windowCenter"`
	WindowWidth  float64 `json:"windowWidth"`
	Unit         string  `json:"unit"`
	// SlicePositionMm is the place along the slice normal; absent when the
	// source gives none, and for a plane through all slices.
	SlicePositionMm *float64 `json:"slicePositionMm,omitempty"`
	// PixelWidthMm and PixelHeightMm are the size of a pixel of the image as it
	// is sent; absent when the source gives none in the patient.
	PixelWidthMm  float64 `json:"pixelWidthMm,omitempty"`
	PixelHeightMm float64 `json:"pixelHeightMm,omitempty"`
	// The pixel x, y of the image, counted from 0, shows the voxel VoxelOrigin +
	// x·VoxelStepX + y·VoxelStepY.
	VoxelOrigin dicomVoxelPoint `json:"voxelOrigin"`
	VoxelStepX  dicomVoxelPoint `json:"voxelStepX"`
	VoxelStepY  dicomVoxelPoint `json:"voxelStepY"`
	// BurnedIn is yes, no or unknown, as stored with the slice, or with all of
	// them when the image goes through all.
	BurnedIn string `json:"burnedIn"`
	// Recognizable is yes, no or unknown: whether a person could be recognized
	// from the images of the series.
	Recognizable string `json:"recognizable"`
	// Mask is outline, or none when the mask does not reach this slice. It and
	// MaskLabel are absent when no mask was asked for.
	Mask      string `json:"mask,omitempty"`
	MaskLabel string `json:"maskLabel,omitempty"`
}

func (s *Server) handleDicomImage(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomImageRequest, *dicomImageResult]{
		method: http.MethodGet, decode: decodeDicomImage, run: s.dicomImagePNG, write: s.writeDicomImage,
	})
}

// dicomImage draws the image a validated request names. It reports the
// burned-in state the manifest has for its slices; the callers apply the policy.
func (s *Server) dicomImage(ctx context.Context, req *dicomImageRequest) (*dicomImageResult, error) {
	mask, err := s.seriesMask(ctx, req.Collection, req.Key, req.Mask)
	if err != nil {
		return nil, err
	}
	if req.Plane != "" && req.Plane != dicomAxial {
		var res *dicomImageResult
		err = s.readDicomSeries(ctx, req.Collection, req.Key, func(series *dicomSeries) (err error) {
			res, err = series.planeImage(ctx, req, mask)
			return err
		})
		return res, err
	}
	series, err := s.openDicomSeries(ctx, req.Collection, req.Key)
	if err != nil {
		return nil, err
	}
	res, err := series.sliceImage(req, mask)
	return res, dicomSeriesError(err)
}

// sliceImage draws a stored slice.
func (d *dicomSeries) sliceImage(req *dicomImageRequest, mask *dicomMask) (*dicomImageResult, error) {
	m := d.manifest
	if err := mask.fits(m); err != nil {
		return nil, err
	}
	in, err := d.instance(req.Index, dicomRange{End: m.Rows}, dicomRange{End: m.Cols})
	if err != nil {
		return nil, err
	}
	res, err := d.draw(req, in, dicomAxial, d.axialGrid(req.Index))
	if err != nil {
		return nil, err
	}
	res.Info.BurnedIn = sliceBurnedIn(&m.Slices[req.Index])
	if m.Geometry != nil {
		res.Info.SlicePositionMm = &m.Slices[req.Index].Position
	}
	if mask != nil {
		res.Info.MaskLabel = mask.Label
		res.Info.Mask = drawMaskOutline(res.Image, mask.Mask, req.Index)
	}
	return res, nil
}

// planeImage draws a coronal or sagittal image.
func (d *dicomSeries) planeImage(ctx context.Context, req *dicomImageRequest, mask *dicomMask) (*dicomImageResult, error) {
	if err := mask.fits(d.manifest); err != nil {
		return nil, err
	}
	grid, err := d.reformatGrid(req.Plane, req.Index)
	if err != nil {
		return nil, err
	}
	in, err := d.planeInstance(ctx, grid)
	if err != nil {
		return nil, err
	}
	res, err := d.draw(req, in, req.Plane, grid)
	if err != nil {
		return nil, err
	}
	res.Info.BurnedIn = slicesBurnedIn(d.manifest.Slices)
	if mask != nil {
		res.Info.MaskLabel = mask.Label
		res.Info.Mask = drawPlaneMaskOutline(res.Image, mask.Mask, grid.scaled(res.Image.Rect.Size()))
	}
	return res, nil
}

// draw draws in, whose pixels lie on grid, in the size and with the window of
// the request, and describes the image as far as all planes have it in common.
func (d *dicomSeries) draw(req *dicomImageRequest, in *dicom.Instance, plane string, grid dicomPlaneGrid) (*dicomImageResult, error) {
	window, windowErr := req.window(in)
	img, err := in.Render(dicom.RenderOptions{Window: &window, MaxEdge: req.MaxSize})
	if err = cmp.Or(windowErr, err); err != nil {
		return nil, err
	}
	m := d.manifest
	grid = grid.scaled(img.Rect.Size())
	return &dicomImageResult{Image: img, RecognizableDeclared: m.RecognizableDeclared, Info: dicomImageInfo{
		Key: d.key, StudyDate: d.studyDate, Modality: d.modality, Plane: plane, Index: req.Index, IndexCount: grid.count,
		SliceCount: len(m.Slices), Rows: m.Rows, Columns: m.Cols, WindowCenter: window.Center, WindowWidth: window.Width,
		Unit: d.unit(), Recognizable: volumeRecognizable(m), PixelWidthMm: grid.widthMm, PixelHeightMm: grid.heightMm,
		VoxelOrigin: grid.origin, VoxelStepX: grid.stepX, VoxelStepY: grid.stepY,
	}}, nil
}
