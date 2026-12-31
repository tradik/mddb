// Package segment extracts one connected structure, for example a kidney or
// the spleen of an abdominal CT, from a volume of rescaled values, measures it
// and encodes it for storage.
//
// The package does not recognise anatomy. Grow collects the voxels that are
// connected to the given seeds and whose value lies in a range; whether the
// result is the structure the caller had in mind is for a person to judge.
// FromLabels takes masks made elsewhere from a label volume.
//
// # Coordinates
//
// A voxel is (slice, row, column), counted from 0, in the order in which the
// reader numbers slices. Ranges of indices are half-open, ranges of values
// include both ends.
//
// # Guarantees
//
//   - Neighbours are the 6 voxels that share a face. Without opening the mask
//     is exactly the set of voxels in the range that a path of neighbours
//     connects to a seed. The result does not depend on the order of the seeds.
//   - A region that reaches MaxVoxels or MaxWork, or that lies against the
//     border of the volume or box with more than MaxBorderFraction of its
//     surface, is refused with ErrUnbounded and the numbers in the Report. It is
//     never cut short silently.
//   - Decoding checks every byte: damaged or hostile data gives ErrCorruptMask
//     and leaves the mask as it was.
//   - Error texts hold numbers the caller supplied and counts, no values from
//     the volume.
//
// # Limits
//
// Growing by value alone separates only what differs in value. Organs that
// touch without a layer of another density between them (kidney and psoas
// muscle, spleen and stomach wall in a scan without contrast) become one
// region. Opening cuts contacts thinner than twice the radius, not broad ones,
// and it also removes details of the structure itself that are as thin. Noise
// leaves holes in a narrow range, cysts and stones are left out of a kidney,
// and a uniform value drift along the scan needs a wider range. A leak into a
// structure that is itself bounded is not detected: the size and the outline
// have to be looked at.
//
// # Cost
//
// Filling visits a word of 64 voxels only when it got new voxels, and a visit
// looks at 7 words, so the time grows with the size of the region and not with
// its shape: at most one visit for every voxel, usually one or two for every
// word the region covers. MaxWork bounds it once more. The rest is a fixed
// number of passes over the slices the region comes near. The context is
// checked before every slice and every 4096 visits.
//
// # Memory
//
// A row takes whole words, so a bitset is Slices × Rows × ⌈Columns/64⌉ × 8
// bytes: a bit per voxel for the usual widths, but 64 for a volume with one
// column. MaskBytes gives the size of one and GrowBytes what Grow needs at
// most: one slice of values (2 bytes per voxel) and 3 bitsets, or
// 5 + OpeningRadius with opening. Grow refuses more than MaxBytes before it
// allocates anything. Only slices inside the box and near the region are
// allocated, so most requests need far less. For 512×512×300 a bitset is
// 9.8 MB, so the most is 30 MB without opening and 79 MB with radius 3. Memory
// that is free but not collected yet comes on top. A Mask is one bitset.
//
// # Surface of a mask
//
// To build a surface, present the mask as slices of 0 and 1 and select the
// value 1: clear the destination, then set the pixels of every Run of
// Mask.Slice. The package example shows such a reader.
package segment
