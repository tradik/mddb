package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"strconv"
)

// Sending a drawn image: its headers and the PNG.

// dicomImageHeaders are the headers of a REST image, which a page of another
// origin may read only when the answer exposes them.
const dicomImageHeaders = "X-Dicom-Plane, X-Dicom-Index, X-Dicom-Index-Count, X-Dicom-Slice-Count, X-Dicom-Rows, X-Dicom-Columns, X-Dicom-Window-Center, " +
	"X-Dicom-Window-Width, X-Dicom-Unit, X-Dicom-Slice-Position-Mm, X-Dicom-Burned-In, X-Dicom-Recognizable, X-Dicom-Mask, X-Dicom-Warning, " +
	"X-Dicom-Pixel-Width-Mm, X-Dicom-Pixel-Height-Mm, X-Dicom-Voxel-Origin, X-Dicom-Voxel-Step-X, X-Dicom-Voxel-Step-Y"

// writeDicomImage writes the PNG. REST serves an image whatever its burned-in
// state: the headers carry the state and the warning for the reader.
func (s *Server) writeDicomImage(w http.ResponseWriter, res *dicomImageResult) error {
	h, info := w.Header(), res.Info
	h.Set(headerContentType, "image/png")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Add("Access-Control-Expose-Headers", dicomImageHeaders)
	h.Set("X-Dicom-Plane", info.Plane)
	h.Set("X-Dicom-Index", strconv.Itoa(info.Index))
	h.Set("X-Dicom-Index-Count", strconv.Itoa(info.IndexCount))
	h.Set("X-Dicom-Slice-Count", strconv.Itoa(info.SliceCount))
	h.Set("X-Dicom-Rows", strconv.Itoa(info.Rows))
	h.Set("X-Dicom-Columns", strconv.Itoa(info.Columns))
	h.Set("X-Dicom-Window-Center", dicomNumber(info.WindowCenter))
	h.Set("X-Dicom-Window-Width", dicomNumber(info.WindowWidth))
	h.Set("X-Dicom-Unit", info.Unit)
	if info.SlicePositionMm != nil {
		h.Set("X-Dicom-Slice-Position-Mm", dicomNumber(*info.SlicePositionMm))
	}
	if info.PixelWidthMm > 0 {
		h.Set("X-Dicom-Pixel-Width-Mm", dicomNumber(info.PixelWidthMm))
		h.Set("X-Dicom-Pixel-Height-Mm", dicomNumber(info.PixelHeightMm))
	}
	h.Set("X-Dicom-Voxel-Origin", info.VoxelOrigin.String())
	h.Set("X-Dicom-Voxel-Step-X", info.VoxelStepX.String())
	h.Set("X-Dicom-Voxel-Step-Y", info.VoxelStepY.String())
	decision := s.Dicom.BurnedIn.decide(info.BurnedIn)
	h.Set("X-Dicom-Burned-In", decision.State)
	setDicomPrivacyHeaders(h, info.Recognizable, decision.Warning)
	if info.Mask != "" {
		h.Set("X-Dicom-Mask", info.Mask)
	}
	_, _ = w.Write(res.png) // #nosec G705 -- a PNG this server encoded, sent as image/png with nosniff
	return nil
}

// dicomImagePNG is dicomImage with the slice encoded, which is part of the work
// a search slot is held for.
func (s *Server) dicomImagePNG(ctx context.Context, req *dicomImageRequest) (*dicomImageResult, error) {
	res, err := s.dicomImage(ctx, req)
	if err == nil {
		res.png, err = encodeDicomPNG(res.Image)
	}
	return res, err
}

// encodeDicomPNG encodes a drawn slice, for REST and MCP alike.
func encodeDicomPNG(img *image.Gray) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// String is column, row and slice as a header has them.
func (p dicomVoxelPoint) String() string {
	return dicomNumber(p[0]) + "," + dicomNumber(p[1]) + "," + dicomNumber(p[2])
}
