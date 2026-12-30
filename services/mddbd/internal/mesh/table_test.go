package mesh

import "testing"

func TestEveryCaseHasTriangulationWithoutFaceDiagonals(t *testing.T) {
	longest := 0
	for cubeCase := range cubeCases {
		next := cutFaces(cubeCase)
		for start := range next {
			loop := takeLoop(&next, start)
			longest = max(longest, len(loop))
			if _, ok := triangulate(loop); !ok {
				t.Errorf("case %d: loop %v has no triangulation", cubeCase, loop)
			}
		}
	}
	t.Log("longest loop", longest)
}

func TestCaseTableCoversEveryCutEdge(t *testing.T) {
	for cubeCase, triangles := range caseTable {
		used := map[int]bool{}
		for _, edge := range triangles {
			used[int(edge)] = true
		}
		for index, edge := range edgeTable {
			cut := isInside(cubeCase, edge.base) != isInside(cubeCase, edge.base|1<<edge.axis)
			if cut != used[index] {
				t.Errorf("case %d: edge %d cut %v, used %v", cubeCase, index, cut, used[index])
			}
		}
	}
}

func TestTriangulateReportsLoopInOneFace(t *testing.T) {
	// The four edges of the face z = 0 allow only diagonals inside that face.
	face := cubeFaces()[4]
	var loop []int
	for i, corner := range face {
		loop = append(loop, edgeBetween(corner, face[(i+1)%4]))
	}
	if triangles, ok := triangulate(loop); ok {
		t.Errorf("triangles = %v", triangles)
	}
}
