package volume

import "testing"

var benchmarkBands = []struct {
	name   string
	values func() []uint16
}{
	{"smooth", func() []uint16 { return ctLike(512, 512, 0, true) }},
	{"mixed", func() []uint16 { return ctLike(512, 512, 12, true) }},
	{"mixedNoisy", func() []uint16 { return ctLike(512, 512, 25, true) }},
	{"noisy", func() []uint16 { return ctLike(512, 512, 60, false) }},
	{"random", func() []uint16 { return randomBand(512, 512) }},
}

func BenchmarkEncodeBand(b *testing.B) {
	for _, band := range benchmarkBands {
		values := band.values()
		b.Run(band.name, func(b *testing.B) {
			b.SetBytes(int64(len(values) * bytesPerValue))
			b.ReportAllocs()
			stored := 0
			for b.Loop() {
				chunk, err := EncodeBand(values, 512)
				if err != nil {
					b.Fatal(err)
				}
				stored = len(chunk)
			}
			b.ReportMetric(float64(len(values)*bytesPerValue)/float64(stored), "ratio")
		})
	}
}

func BenchmarkDecodeBandInto(b *testing.B) {
	for _, band := range benchmarkBands {
		values := band.values()
		chunk, err := EncodeBand(values, 512)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(band.name, func(b *testing.B) {
			b.SetBytes(int64(len(values) * bytesPerValue))
			b.ReportAllocs()
			for b.Loop() {
				if err := DecodeBandInto(values, chunk, 512); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
