package bowel

import "math"

// extents are the largest and the smallest extent of a patch over all directions.
func (p *plumb) extents(columns []int32) (most, least float64) {
	const directions = 18
	least = math.Inf(1)
	for d := range directions {
		sin, cos := math.Sincos(math.Pi * float64(d) / directions)
		low, high := math.Inf(1), math.Inf(-1)
		for _, i := range columns {
			x, z, _ := p.over.Place(int(i))
			at := float64(x)*p.over.Size[0]*cos + float64(z)*p.over.Size[1]*sin
			low, high = min(low, at), max(high, at)
		}
		size := high - low + math.Abs(cos)*p.over.Size[0] + math.Abs(sin)*p.over.Size[1]
		most, least = max(most, size), min(least, size)
	}
	return most, least
}

// fill follows the fluid below a level. Its lower border is only seen where fat
// or gas lies beyond.
func (p *plumb) fill(s *surface) {
	near := p.over.Near(p.over.SetOf(s.columns), spillShare*s.width/2)
	top := int(math.Ceil(s.height / p.size))
	last := min(p.count-1, top+int(deepShare*s.width/p.size))
	seen := map[int]bool{}
	type spot struct{ column, depth int }
	var queue []spot
	add := func(column, depth int) {
		if depth > last || !near[column] {
			return
		}
		i := p.cell(column, depth)
		if seen[i] || p.what[i] != other || p.hu[i] < fluidLow || p.hu[i] > fluidHigh {
			return
		}
		seen[i] = true
		queue = append(queue, spot{column, depth})
		s.fluid = append(s.fluid, int32(i)) // #nosec G115 -- a cell of the scene
	}
	for _, column := range s.columns {
		// The cells at the surface hold gas, too.
		for depth := max(0, top-1); depth <= top; depth++ {
			if i := p.cell(int(column), depth); p.what[i] == other && depth <= last && !seen[i] {
				seen[i] = true
				queue = append(queue, spot{int(column), depth})
				s.fluid = append(s.fluid, int32(i)) // #nosec G115 -- a cell of the scene
			}
		}
	}
	for next := 0; next < len(queue); next++ {
		at := queue[next]
		add(at.column, at.depth+1)
		p.over.Neighbours(at.column, func(i int) { add(i, at.depth) })
	}
	p.mark(s.fluid, fluid)
}
