package spine

import (
	"slices"
	"testing"
)

func TestAnchors(t *testing.T) {
	wholeScan(t)
	without := func(names ...string) func(*phantom) {
		return func(p *phantom) {
			p.blocks = slices.DeleteFunc(p.blocks, func(b block) bool { return slices.Contains(names, b.name) })
		}
	}
	for name, c := range map[string]struct {
		change   func(*phantom)
		basis    string
		labels   []string
		warnings int
	}{
		"ribs alone":   {without("L5", "S1"), BasisRibs, []string{"T11", "T12", "L1", "L2", "L3"}, 1},
		"sacrum alone": {without("T10", "T11", "T12"), BasisSacrum, []string{"L2", "L3", "L4", "L5"}, 1},
		"neither": {
			without("T10", "T11", "T12", "S1"), BasisNone, []string{"level 1", "level 2", "level 3"}, 1,
		},
		"six lumbar vertebrae": {
			func(p *phantom) {
				extra := *p.find("L5")
				extra.name = "L6"
				p.blocks = slices.Insert(p.blocks, len(p.blocks)-1, extra)
			},
			BasisConflict, []string{"level 1", "level 2", "level 3", "level 4", "level 5", "level 6", "level 7", "level 8"}, 1,
		},
		"rib on one side": {
			func(p *phantom) { p.find("L1").rib = 1 },
			BasisSacrum, []string{"T11", "T12", "L1", "L2", "L3", "L4", "L5"}, 1,
		},
		"ribs to the end": {
			func(p *phantom) {
				p.blocks = p.blocks[:6]
				for i := range p.blocks {
					p.blocks[i].ribs = true
				}
			},
			BasisNone, []string{"level 1", "level 2", "level 3", "level 4"}, 1,
		},
		"lost boundary among the ribs": {
			func(p *phantom) { p.find("T11").fused = true },
			BasisSacrum, []string{"L1", "L2", "L3", "L4", "L5"}, 2,
		},
		"no lungs": {
			func(p *phantom) { p.lungs = false },
			BasisSacrum, []string{"T11", "T12", "L1", "L2", "L3", "L4", "L5"}, 1,
		},
		"disc inside the sacrum": {
			func(p *phantom) {
				extra := *p.find("S1")
				extra.name = "S2"
				p.blocks = append(p.blocks, extra)
			},
			BasisRibsAndSacrum, []string{"T11", "T12", "L1", "L2", "L3", "L4", "L5"}, 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := lumbar()
			c.change(p)
			s := analysed(t, p, supine, millimetre)
			if s.LabelBasis != c.basis || !slices.Equal(labels(s), c.labels) {
				t.Errorf("labels %v by %s", labels(s), s.LabelBasis)
			}
			certain := c.basis != BasisNone && c.basis != BasisConflict
			if s.LabelsCertain != certain || len(s.Warnings) != c.warnings {
				t.Errorf("certain %v, warnings %v", s.LabelsCertain, s.Warnings)
			}
			onlyMarks(t, s)
		})
	}
}

func TestTooManyLevelsForNames(t *testing.T) {
	if n := nameLevels(2, -1, 30); n.basis != BasisConflict || n.certain() || len(n.all) != 31 {
		t.Errorf("30 discs below the ribs: %+v", n)
	}
	if n := nameLevels(-1, 25, 26); n.basis != BasisConflict || n.disc(0) != "above level 1/level 1" {
		t.Errorf("26 discs above the sacrum: %+v", n)
	}
}

func TestRibsBesideAnUnknownBody(t *testing.T) {
	if got := (&survey{}).lowestRibs(nil, &levels{bodies: []*body{nil}}); got != -1 {
		t.Errorf("ribs at body %d", got)
	}
}
