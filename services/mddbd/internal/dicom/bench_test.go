package dicom

import "testing"

func benchmarkFile() []byte {
	values := make([]int, 512*512)
	for i := range values {
		values[i] = i % 512 * 4
	}
	return picture{rows: 512, columns: 512, allocated: 16, stored: 16, photometric: "MONOCHROME2"}.
		fields(ctSlice(explicitLE), words(explicitLE, values...)).file(uidExplicit)
}

func BenchmarkParse(b *testing.B) {
	file := benchmarkFile()
	for name, mode := range map[string]PixelMode{"header": StopBeforePixels, "skip": SkipPixels, "load": LoadPixels} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				mustParse(b, file, Options{Pixels: mode})
			}
		})
	}
}

func BenchmarkParseAndRender512(b *testing.B) {
	file := benchmarkFile()
	b.ReportAllocs()
	for b.Loop() {
		mustRender(b, mustParse(b, file, loadPixels), RenderOptions{})
	}
}
