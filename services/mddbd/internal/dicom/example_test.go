package dicom_test

import (
	"fmt"
	"image/png"
	"io"
	"os"

	"mddb/internal/dicom"
)

func Example() {
	open := func(path string, mode dicom.PixelMode) (*dicom.Instance, error) {
		f, err := os.Open(path) // #nosec G304 -- the caller chooses the path
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		return dicom.Parse(f, dicom.Options{Pixels: mode})
	}
	study := func(paths []string, key []byte, preview io.Writer) error {
		var headers []*dicom.Instance
		pathOf := map[*dicom.Instance]string{}
		for _, path := range paths {
			in, err := open(path, dicom.StopBeforePixels)
			if err != nil {
				return err
			}
			headers = append(headers, in)
			pathOf[in] = path
		}
		series := dicom.OrderSeries(headers)
		fmt.Println(series.Geometry.Spacing, series.Geometry.Coverage, series.Geometry.Problems())
		volume, err := dicom.NewVolume(series)
		if err != nil {
			return err
		}
		fmt.Println(dicom.Pseudonym(key, headers[0].Identity.PatientID))
		load := func(_ int, header *dicom.Instance) (*dicom.Instance, error) {
			return open(pathOf[header], dicom.LoadPixels)
		}
		return volume.EachSlice(load, func(s dicom.VolumeSlice) error {
			if s.Index != volume.Slices/2 {
				return nil
			}
			img, err := s.Instance.Render(dicom.RenderOptions{MaxEdge: 512})
			if err != nil {
				return err
			}
			return png.Encode(preview, img)
		})
	}
	fmt.Println(study(nil, nil, io.Discard) != nil)
	// Output:
	// 0 0 [fewer than two slices]
	// true
}
