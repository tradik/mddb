package aorta

import (
	"context"

	"golang.org/x/sync/errgroup"
)

// maxWorkers bounds how many cross-sections are looked at at once, so that one
// request leaves room for others.
const maxWorkers = 8

// parallel calls work for 0 to n-1, several at once, until ctx ends.
func parallel(ctx context.Context, n int, work func(int)) error {
	var group errgroup.Group
	group.SetLimit(maxWorkers)
	for i := range n {
		group.Go(func() error {
			err := ctx.Err()
			if err == nil {
				work(i)
			}
			return err
		})
	}
	return group.Wait()
}
