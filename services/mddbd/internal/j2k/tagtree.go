package j2k

// tagTree is the quad tree in which packet headers code a number per
// code-block (Annex B.10.2). levels[0] holds the leaves.
type tagTree struct{ levels []tagLevel }

type tagLevel struct {
	columns int
	nodes   []tagNode
}

// tagNode is known to be at least low; final says it is exactly that.
type tagNode struct {
	low   int32
	final bool
}

func newTagTree(columns, rows int) tagTree {
	var t tagTree
	for columns*rows > 0 {
		t.levels = append(t.levels, tagLevel{columns, make([]tagNode, columns*rows)})
		if columns*rows == 1 {
			break
		}
		columns, rows = (columns+1)/2, (rows+1)/2
	}
	return t
}

// below reads as many bits as it takes to tell whether the leaf is less than
// the limit.
func (t *tagTree) below(bits *bitReader, column, row int, limit int32) (bool, error) {
	low := int32(0)
	for i := len(t.levels) - 1; i >= 0; i-- {
		level := &t.levels[i]
		node := &level.nodes[row>>i*level.columns+column>>i]
		// A node is never less than its parent.
		node.low = max(node.low, low)
		for !node.final && node.low < limit {
			bit, err := bits.bit()
			if err != nil {
				return false, err
			}
			if bit == 1 {
				node.final = true
			} else {
				node.low++
			}
		}
		low = node.low
	}
	return low < limit, nil
}
