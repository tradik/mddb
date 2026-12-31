// Package bodycomp measures the build of a person's trunk in a CT series: the
// size of the cross-section, the fat under the skin and in the belly, and the
// muscles. It gives numbers with their measurement errors, no diagnosis, and it
// does not estimate a weight.
//
// # Method
//
//  1. Package trunk averages the series into planes across the patient and finds
//     the trunk without the table, clothing and arms.
//  2. The spine gives the middle of every plane (column.go). Around it, muscle
//     and bone form the wall of the belly. Gaps in the wall are bridged
//     (wall.go, hull.go).
//  3. A cell counts as fat or muscle by its density (options.go has the bands)
//     and by its place: outside the wall, in it, or inside (classes.go).
//  4. Areas are measured at the reference level and as the mean of a slab around
//     it (measures.go), and as volumes over the abdomen in the scan (stack.go).
//
// # Reference level
//
// The level is the middle of vertebra L3 when the vertebrae are named with
// certainty. Otherwise it is, in this order, the mean height of the lower ends of
// the kidneys, 45 mm above the iliac wings, or the middle of the scanned abdomen.
// LevelCertain is false for all of the others, and Basis names the rule (level.go).
//
// # Errors of the values
//
// Package measured combines, for every value, the error from the size of the
// cells, the limits of the density bands, the inner border of the muscles and the
// level. When the body reaches beyond the scanned field, the values are lower
// bounds.
//
// # Limits
//
// The bands are for adults and CT without contrast agent. Bowel that lies against
// the wall can count as muscle, and parts of the psoas muscles as belly contents.
// Content of the bowel that holds fat counts as visceral fat. A person who lies
// in another position has another outline, so Compare does not judge diameters
// and circumference then.
//
// # Memory
//
// Slices are read one at a time. Bytes tells the memory a series needs, and
// Options.MaxBytes bounds it.
package bodycomp
