package dicom

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// filler turns raw values into the fields of an Instance.
type filler struct {
	inst   *Instance
	order  binary.ByteOrder
	decode textDecoder
}

// setter stores one raw, non-empty value and reports whether it was valid.
type setter func(f *filler, raw []byte) bool

// trimPadding removes the space or NUL that pads a value to an even length.
func trimPadding(raw []byte) string { return strings.Trim(string(raw), " \x00") }

// textual builds a setter for a value made of characters; blank means absent.
func textual(store func(in *Instance, s string) bool) setter {
	return func(f *filler, raw []byte) bool {
		s := strings.TrimSpace(strings.Map(dropControl, f.decode(raw)))
		return s == "" || store(f.inst, s)
	}
}

func dropControl(r rune) rune {
	if unicode.IsControl(r) {
		return -1
	}
	return r
}

func text(field func(*Instance) *string) setter {
	return textual(func(in *Instance, s string) bool {
		*field(in) = s
		return true
	})
}

func texts(field func(*Instance) *[]string) setter {
	return textual(func(in *Instance, s string) bool {
		values := strings.Split(s, `\`)
		for i := range values {
			values[i] = strings.TrimSpace(values[i])
		}
		*field(in) = values
		return true
	})
}

func personName(field func(*Instance) *PersonName) setter {
	return textual(func(in *Instance, s string) bool {
		*field(in) = parsePersonName(s)
		return true
	})
}

// flag reads a CS value that is YES or NO.
func flag(field func(*Instance) *Flag) setter {
	return textual(func(in *Instance, s string) bool {
		switch s {
		case "YES":
			*field(in) = FlagYes
		case "NO":
			*field(in) = FlagNo
		default:
			return false
		}
		return true
	})
}

// noContrast is how sites write "none" into Contrast/Bolus Agent.
var noContrast = []string{"NO", "NONE", "NO CONTRAST", "WITHOUT", "WITHOUT CONTRAST", "W/O"}

func setContrast(in *Instance, s string) bool {
	in.Tech.ContrastUsed = FlagYes
	if slices.Contains(noContrast, strings.ToUpper(s)) {
		in.Tech.ContrastUsed = FlagNo
	}
	return true
}

const maxUIDLength = 64

func uid(field func(*Instance) *string) setter {
	return textual(func(in *Instance, s string) bool {
		if len(s) > maxUIDLength || strings.Trim(s, "0123456789.") != "" {
			return false
		}
		*field(in) = s
		return true
	})
}

// date accepts DA and the ACR-NEMA form with dots (PS3.5 section 6.2).
func date(field func(*Instance) *string) setter {
	return textual(func(in *Instance, s string) bool {
		t, err := time.Parse("20060102", strings.ReplaceAll(s, ".", ""))
		if err != nil {
			return false
		}
		*field(in) = t.Format(time.DateOnly)
		return true
	})
}

// clock accepts TM, whose minutes, seconds and fraction are optional, and the
// ACR-NEMA form with colons. The fraction is dropped.
func clock(field func(*Instance) *string) setter {
	layouts := map[int][2]string{2: {"15", "15"}, 4: {"1504", "15:04"}, 6: {"150405", time.TimeOnly}}
	return textual(func(in *Instance, s string) bool {
		whole, _, _ := strings.Cut(strings.ReplaceAll(s, ":", ""), ".")
		layout, ok := layouts[len(whole)]
		if !ok {
			return false
		}
		t, err := time.Parse(layout[0], whole)
		if err != nil {
			return false
		}
		*field(in) = t.Format(layout[1])
		return true
	})
}

// integer reads an IS value.
func integer(field func(*Instance) **int) setter {
	return textual(func(in *Instance, s string) bool {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return false
		}
		v := int(n)
		*field(in) = &v
		return true
	})
}

// maxDecimal is beyond any real attribute and small enough that arithmetic on
// accepted values never reaches infinity.
const maxDecimal = 1e30

func parseDecimals(s string) ([]float64, bool) {
	parts := strings.Split(s, `\`)
	values := make([]float64, len(parts))
	for i, p := range parts {
		p = strings.TrimSpace(p)
		// ParseFloat also takes hexadecimal, "Inf" and "NaN", which DS does not.
		if strings.Trim(p, "0123456789+-.eE") != "" {
			return nil, false
		}
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || math.Abs(v) > maxDecimal {
			return nil, false
		}
		values[i] = v
	}
	return values, true
}

func decimals(field func(*Instance) *[]float64) setter {
	return textual(func(in *Instance, s string) bool {
		values, ok := parseDecimals(s)
		if ok {
			*field(in) = values
		}
		return ok
	})
}

// vector reads a DS value of exactly n numbers.
func vector(n int, store func(in *Instance, v []float64)) setter {
	return textual(func(in *Instance, s string) bool {
		values, ok := parseDecimals(s)
		if !ok || len(values) != n {
			return false
		}
		store(in, values)
		return true
	})
}

func decimal(field func(*Instance) **float64) setter {
	return vector(1, func(in *Instance, v []float64) { *field(in) = &v[0] })
}

func pair(field func(*Instance) **[2]float64) setter {
	return vector(2, func(in *Instance, v []float64) { *field(in) = (*[2]float64)(v) })
}

// short reads a US value.
func short(field func(*Instance) **int) setter {
	return word(field, func(*Instance) bool { return false })
}

// word reads a 16-bit binary value that is signed when signed says so.
func word(field func(*Instance) **int, signed func(*Instance) bool) setter {
	return func(f *filler, raw []byte) bool {
		if len(raw) != 2 {
			return false
		}
		v := int(f.order.Uint16(raw))
		if signed(f.inst) && v > math.MaxInt16 {
			v -= 1 << 16
		}
		*field(f.inst) = &v
		return true
	}
}
