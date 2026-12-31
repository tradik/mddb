package j2k

import "testing"

func FuzzDecode(f *testing.F) {
	for name, data := range goldenFiles(f) {
		g := goldenFormat(name)
		f.Add(data, g.Width, g.Height, g.Precision, g.Signed)
	}
	for order := range progressionCPRL + 1 {
		p := newPicture(20, 15, 12, true)
		p.progression, p.layers, p.style, p.tileWidth, p.tileHeight = order, 3, order*13, 11, 9
		p.precincts = []byte{0x22, 0x33, 0x33, 0x44}
		f.Add(p.encode(), p.Width, p.Height, p.Precision, p.Signed)
	}
	f.Fuzz(func(t *testing.T, data []byte, width, height, precision int, signed bool) {
		if width < 1 || width > 256 || height < 1 || height > 256 || precision < 1 || precision > 16 {
			return
		}
		got, err := Decode(data, Format{width, height, precision, signed})
		if err != nil {
			return
		}
		if len(got) != width*height {
			t.Fatalf("%d samples", len(got))
		}
		for _, v := range got {
			if int(v) >= 1<<precision {
				t.Fatalf("sample %d is out of range", v)
			}
		}
	})
}

// BenchmarkDecode512 decodes a slice of the usual size with noise as a scanner
// has it.
func BenchmarkDecode512(b *testing.B) {
	p := newPicture(512, 512, 16, true)
	p.levels = 5
	for i := range p.samples {
		p.samples[i] = 1<<15 + p.samples[i]>>7
	}
	data := p.encode()
	b.SetBytes(int64(2 * len(p.samples)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Decode(data, p.Format); err != nil {
			b.Fatal(err)
		}
	}
}
