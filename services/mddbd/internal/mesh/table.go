package mesh

// The marching cubes case table (W. E. Lorensen, H. E. Cline, "Marching Cubes:
// A High Resolution 3D Surface Construction Algorithm", SIGGRAPH 1987).
//
// The table is generated here from the definition of the algorithm, not copied
// from a printed or published one. The original table leaves holes where a cube
// face has inside corners on one diagonal only, because two neighbouring cubes
// may cut that face differently. Generating the table face by face avoids this:
// the cut of a face depends on its four corners alone, so both cubes that share
// it draw the same segments.
//
// Corner c of a cube lies at x = c&1, y = c>>1&1, z = c>>2&1. A case is the
// bit set of the inside corners.

const (
	cubeCorners = 8
	cubeEdges   = 12
	cubeCases   = 1 << cubeCorners
	noEdge      = -1
)

// cubeEdge is an edge parallel to axis (0 = x, 1 = y, 2 = z), starting at the
// corner base, which has a zero in that axis.
type cubeEdge struct {
	axis int
	base int
}

// segmentMap links each cut edge to the cut edge that follows it around the
// surface, noEdge where the edge is not cut.
type segmentMap [cubeEdges]int

var (
	edgeTable = buildEdgeTable()
	// caseTable lists, per case, the cube edges of its triangles, three per
	// triangle, counter-clockwise seen from outside in a right-handed frame.
	caseTable = buildCaseTable()
)

func buildEdgeTable() [cubeEdges]cubeEdge {
	var edges [cubeEdges]cubeEdge
	n := 0
	for axis := range 3 {
		for corner := range cubeCorners {
			if corner>>axis&1 == 0 {
				edges[n] = cubeEdge{axis: axis, base: corner}
				n++
			}
		}
	}
	return edges
}

func buildCaseTable() [cubeCases][]uint8 {
	var table [cubeCases][]uint8
	for cubeCase := range table {
		next := cutFaces(cubeCase)
		for start := range next {
			if loop := takeLoop(&next, start); loop != nil {
				triangles, _ := triangulate(loop)
				table[cubeCase] = append(table[cubeCase], triangles...)
			}
		}
	}
	return table
}

// cutFaces draws the segments of all six faces. Every maximal run of inside
// corners around a face is cut off by one segment, so inside corners that touch
// only across the diagonal of a face stay separate there. Faces are walked
// counter-clockwise seen from outside the cube, which gives all segments the
// same orientation: they join into closed directed loops.
func cutFaces(cubeCase int) segmentMap {
	var next segmentMap
	for i := range next {
		next[i] = noEdge
	}
	for _, face := range cubeFaces() {
		for i, corner := range face {
			before := face[(i+3)%4]
			if !isInside(cubeCase, corner) || isInside(cubeCase, before) {
				continue
			}
			end := i
			for isInside(cubeCase, face[(end+1)%4]) {
				end++
			}
			next[edgeBetween(before, corner)] = edgeBetween(face[end%4], face[(end+1)%4])
		}
	}
	return next
}

// cubeFaces returns the corners of each face, counter-clockwise from outside.
func cubeFaces() [6][4]int {
	var faces [6][4]int
	for axis := range 3 {
		u, v := 1<<((axis+1)%3), 1<<((axis+2)%3)
		faces[2*axis] = [4]int{0, v, u | v, u}
		high := 1 << axis
		faces[2*axis+1] = [4]int{high, high | u, high | u | v, high | v}
	}
	return faces
}

func isInside(cubeCase, corner int) bool { return cubeCase>>corner&1 == 1 }

// edgeBetween returns the index of the edge that joins two adjacent corners.
func edgeBetween(a, b int) int {
	want := cubeEdge{axis: (a ^ b) >> 1, base: a & b}
	index := 0
	for edgeTable[index] != want {
		index++
	}
	return index
}

// takeLoop removes the loop through start from next and returns its edges.
func takeLoop(next *segmentMap, start int) []int {
	var loop []int
	for edge := start; next[edge] != noEdge; {
		loop = append(loop, edge)
		edge, next[edge] = next[edge], noEdge
	}
	return loop
}

// triangulate splits a loop into triangles without a diagonal that lies in a
// face of the cube. Such a diagonal could coincide with one of the neighbouring
// cube and leave an edge shared by four triangles. It reports false when the
// loop has no such triangulation; the tests show that none of the 256 cases
// does.
func triangulate(loop []int) ([]uint8, bool) {
	last := len(loop) - 1
	if last < 2 {
		return nil, true
	}
	for middle := 1; middle < last; middle++ {
		if middle > 1 && shareFace(loop[0], loop[middle]) || middle < last-1 && shareFace(loop[middle], loop[last]) {
			continue
		}
		left, leftOK := triangulate(loop[:middle+1])
		right, rightOK := triangulate(loop[middle:])
		if leftOK && rightOK {
			triangle := []uint8{uint8(loop[0]), uint8(loop[middle]), uint8(loop[last])} // #nosec G115 -- edge numbers are below cubeEdges
			return append(append(triangle, left...), right...), true
		}
	}
	return nil, false
}

// shareFace reports whether two cube edges lie in a common face.
func shareFace(a, b int) bool {
	for _, face := range cubeFaces() {
		if edgeInFace(a, face) && edgeInFace(b, face) {
			return true
		}
	}
	return false
}

func edgeInFace(edge int, face [4]int) bool {
	first := edgeTable[edge].base
	second := first | 1<<edgeTable[edge].axis
	found := 0
	for _, corner := range face {
		if corner == first || corner == second {
			found++
		}
	}
	return found == 2
}
