// Package imgcompare compares measurements of one subject's image series across
// dates and names the time points a person should look at, together with the
// numbers and the rule that selected them.
//
// It is pure computation: the caller fills Series from stored manifests and
// gets a JSON-ready Result. The same input, in any order, gives the same bytes.
//
// A result states measured differences and candidates for review. It makes no
// statement about what a difference means. The studies are not aligned to each
// other, so only whole-series values are compared, never positions. The outlines
// of masks are compared by package register; a caller adds them to the points.
package imgcompare
