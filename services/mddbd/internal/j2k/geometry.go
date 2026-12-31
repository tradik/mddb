package j2k

// rect is an area of a grid; x1 and y1 lie outside it.
type rect struct{ x0, y0, x1, y1 int }

func (r rect) width() int  { return r.x1 - r.x0 }
func (r rect) height() int { return r.y1 - r.y0 }
func (r rect) empty() bool { return r.x1 <= r.x0 || r.y1 <= r.y0 }

func (r rect) intersect(o rect) rect {
	return rect{max(r.x0, o.x0), max(r.y0, o.y0), min(r.x1, o.x1), min(r.y1, o.y1)}
}

// reduce divides the corners by 2^n, rounding up, after moving the area by the
// given offset. This is how the standard maps a tile to its resolution levels
// and subbands (equations B-14 and B-15).
func (r rect) reduce(n, offsetX, offsetY int) rect {
	return rect{
		ceilShift(r.x0-offsetX, n), ceilShift(r.y0-offsetY, n),
		ceilShift(r.x1-offsetX, n), ceilShift(r.y1-offsetY, n),
	}
}

func ceilShift(v, n int) int { return (v + 1<<n - 1) >> n }

// cells counts the cells of 2^n by 2^m that an area touches when the grid of
// cells starts at the origin, and returns the first one.
func (r rect) cells(n, m int) (firstX, firstY, columns, rows int) {
	if r.empty() {
		return 0, 0, 0, 0
	}
	firstX, firstY = r.x0>>n, r.y0>>m
	return firstX, firstY, ceilShift(r.x1, n) - firstX, ceilShift(r.y1, m) - firstY
}

// cell is the area of one cell of 2^n by 2^m.
func cell(x, y, n, m int) rect {
	return rect{x << n, y << m, (x + 1) << n, (y + 1) << m}
}
