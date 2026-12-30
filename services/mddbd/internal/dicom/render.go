package dicom

import (
	"fmt"
	"image"
	"math"
)

const (
	photometricInverse = "MONOCHROME1"
	shapeInverse       = "INVERSE"
)

// RenderOptions selects what Render draws.
type RenderOptions struct {
	// Frame is counted from zero.
	Frame int
	// Window is the window to use. Without one, see Instance.DefaultWindow.
	Window *Window
	// MaxEdge shrinks the image so that neither edge is longer; zero keeps the
	// original size. Images are never enlarged.
	MaxEdge int
}

// Render draws one frame as an 8-bit grayscale image, dark for low values unless
// the file asks for the inverse. Pixels are taken as square.
func (in *Instance) Render(opts RenderOptions) (*image.Gray, error) {
	if in.pixels.err != nil {
		return nil, in.pixels.err
	}
	window := opts.Window
	if window == nil {
		w, err := in.DefaultWindow(opts.Frame)
		if err != nil {
			return nil, err
		}
		window = &w
	}
	if !window.valid() {
		return nil, fmt.Errorf("%w: window", ErrInvalidOption)
	}
	// PS3.3 section C.8.11.3 pairs MONOCHROME1 with the shape INVERSE: together
	// they ask for one inversion, not two.
	inverse := in.Tech.PhotometricInterpretation == photometricInverse ||
		in.Tech.PresentationLUTShape == shapeInverse
	gray := table(in.pixels.layout, func(stored int) float64 {
		level := window.level(in.Tech.rescaled(stored))
		if inverse {
			level = 1 - level
		}
		return math.Round(level * math.MaxUint8)
	})
	return in.pixels.draw(opts.Frame, opts.MaxEdge, gray)
}

// draw averages the gray levels of the source pixels under each output pixel. It
// works row by row, so shrinking needs no second full-size buffer.
func (p *pixelStore) draw(frame, maxEdge int, gray []float64) (*image.Gray, error) {
	l := p.layout
	width, height := fit(l.columns, l.rows, maxEdge)
	columnOf := make([]int, l.columns)
	perColumn := make([]float64, width)
	for x := range columnOf {
		columnOf[x] = x * width / l.columns
		perColumn[columnOf[x]]++
	}
	// Grown row by row, so a frame that turns out to be broken stays cheap.
	var pix []uint8
	sums := make([]float64, width)
	merged := 0.0
	err := p.eachRow(frame, func(row int, codes []uint16) error {
		for x, c := range codes {
			sums[columnOf[x]] += gray[c]
		}
		merged++
		if row+1 < l.rows && (row+1)*height/l.rows == row*height/l.rows {
			return nil
		}
		for x, sum := range sums {
			pix = append(pix, uint8(math.Round(sum/(perColumn[x]*merged))))
		}
		clear(sums)
		merged = 0
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &image.Gray{Pix: pix, Stride: width, Rect: image.Rect(0, 0, width, height)}, nil
}

// fit scales a size down to maxEdge and keeps its proportions.
func fit(width, height, maxEdge int) (int, int) {
	longest := max(width, height)
	if maxEdge <= 0 || longest <= maxEdge {
		return width, height
	}
	return max(1, width*maxEdge/longest), max(1, height*maxEdge/longest)
}
