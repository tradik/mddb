package spine

import "math"

// bestPath finds the way through layers of states with the highest sum of
// scores less the cost of every step from a layer to the next. moves lists the
// states that lead to a state and what each step costs. A layer has as many
// states as scores.
func bestPath(scores [][]float32, moves func(state int, from func(previous int, cost float32))) []int {
	if len(scores) == 0 {
		return nil
	}
	total := append([]float32(nil), scores[0]...)
	came := make([][]int32, len(scores))
	for layer := 1; layer < len(scores); layer++ {
		next := make([]float32, len(total))
		came[layer] = make([]int32, len(total))
		for state := range next {
			best := float32(math.Inf(-1))
			moves(state, func(previous int, cost float32) {
				if v := total[previous] - cost; v > best {
					best, came[layer][state] = v, int32(previous) // #nosec G115 -- a few thousand states
				}
			})
			next[state] = best + scores[layer][state]
		}
		total = next
	}
	last := 0
	for state, v := range total {
		if v > total[last] {
			last = state
		}
	}
	path := make([]int, len(scores))
	for layer := len(scores) - 1; layer >= 0; layer-- {
		path[layer] = last
		if layer > 0 {
			last = int(came[layer][last])
		}
	}
	return path
}

// gridMoves are the steps within a grid of a×b states to the same state and its
// 8 neighbours; every place moved costs perStep.
func gridMoves(a, b int, perStep float32) func(int, func(int, float32)) {
	return func(state int, from func(int, float32)) {
		i, j := state/b, state%b
		for di := -1; di <= 1; di++ {
			for dj := -1; dj <= 1; dj++ {
				if i+di >= 0 && i+di < a && j+dj >= 0 && j+dj < b {
					from((i+di)*b+j+dj, perStep*float32(di*di+dj*dj))
				}
			}
		}
	}
}

// smoothed is the running mean of values with weights that fall off like a
// normal distribution, sigma places wide. Beyond the ends the line goes on
// straight, so that a slope is kept there.
func smoothed(values []float64, sigma float64) []float64 {
	reach := int(math.Ceil(2.5 * sigma))
	last := len(values) - 1
	value := func(i int) float64 {
		switch {
		case i < 0:
			return 2*values[0] - values[min(-i, last)]
		case i > last:
			return 2*values[last] - values[max(2*last-i, 0)]
		}
		return values[i]
	}
	out := make([]float64, len(values))
	for i := range out {
		var sum, weights float64
		for d := -reach; d <= reach; d++ {
			w := math.Exp(-float64(d*d) / (2 * sigma * sigma))
			sum, weights = sum+w*value(i+d), weights+w
		}
		out[i] = sum / weights
	}
	return out
}
