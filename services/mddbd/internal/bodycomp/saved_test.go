package bodycomp

import (
	"math"
	"reflect"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
)

func TestSaved(t *testing.T) {
	before := abdomen(t, func(*bodyphantom.Body) {}, bodyphantom.Supine, 0)
	after := abdomen(t, func(p *bodyphantom.Body) { p.HalfWide, p.FatMm = 150, 10 }, bodyphantom.Supine, 5)
	want, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	again := func(b *Body) *Body {
		data, err := b.Save()
		if err != nil {
			t.Fatal(err)
		}
		out, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got, err := Compare(again(before), again(after)); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("saved results compare otherwise: %+v, want %+v, %v", got, want, err)
	}
	for _, data := range []string{"{", "{}", `{"body":{}}`, `{"body":{},"planes":[{"v":[1]}]}`} {
		if _, err := Load([]byte(data)); err == nil {
			t.Errorf("%s was loaded", data)
		}
	}
	before.stack.planes[0].raw[0] = math.NaN()
	if _, err := before.Save(); err == nil {
		t.Error("saved what is no number")
	}
}
