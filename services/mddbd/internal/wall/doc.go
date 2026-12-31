// Package wall follows the layer of muscle and fascia around the abdomen in a CT
// series, measures the distance between the rectus muscles, and lists places
// where contents of the abdomen may lie beyond the layer. The places are
// suggestions for a clinician to look at. The package makes no diagnosis.
//
// # Method
//
// No trained model is used, and the same series always gives the same result.
//
//  1. Package trunk averages the series into cross-sections of the patient and
//     finds the outline of the trunk. The values of fat and muscle come from the
//     scan itself (tones.go).
//  2. In every cross-section the outermost muscle or bone is taken in 720
//     directions. A smooth course through it, steadied by the cross-sections above
//     and below, bridges gaps and leaves out what sticks out (baseline.go,
//     fit.go).
//  3. The front and the sides are read again in full resolution and unrolled along
//     that course, so that the layer is flat (sheet.go), and its outer side is
//     placed where the value is halfway between fat and muscle (layer.go).
//  4. An opening is a part of the flat layer where nothing denser than fat closes
//     the wall and which leads to the inside of the abdomen (opening.go). From it
//     the fat beyond is followed to its border; soft tissue and gas on the layer
//     are added (protrusion.go).
//  5. The femoral heads and the pubic bones are found by their shape (pelvis.go).
//     In front of the pubic bones the structures in the fat are measured on both
//     sides (groin.go).
//  6. With the result of package spine, the space behind the heart is looked at
//     above the lowest height with lung on both sides (hiatus.go).
//  7. The umbilicus is where the skin comes closest to the layer (navel.go), and the
//     xiphoid process the end of the bone followed down the middle of the front of
//     the chest (xiphoid.go). The distance between the rectus muscles is measured in
//     every row (midline.go) and placed by them (separation.go, midlineplace.go). A
//     part above the reference by more than the error is suggested for review
//     (midlinereview.go).
//
// # Coordinates
//
// Index coordinates are those of the series, counted from 0. Places in mm are in
// the axes of the patient: x to the left, y to the back, z to the head. The clock
// is seen from the feet: 12 is the front and 3 the left side of the patient.
//
// # Refusals
//
// A series that does not allow reliable measurements gives a *Refusal and no
// numbers. Its Reason is one of the Reason constants. Parts of the wall that
// cannot be judged are listed in Wall.NotAssessed, and the rest is measured.
//
// # Limits
//
//   - A protrusion of fat is suggested only when it has a border of its own.
//     Other places where the layer cannot be followed are in UnclearPlaces, which
//     is seldom empty: the linea alba is often thinner than a voxel.
//   - Contents without fat and gas, such as fluid-filled bowel, cannot be told
//     from a bulging muscle and are listed as unclear, too.
//   - Bowel that lies directly on the linea alba can look like a muscle, and the
//     distance between the rectus muscles is then too small.
//   - Rib cartilage can be as dense as muscle, so ribs near the midline can be
//     missed, and a xiphoid process ends for the scan where its bone ends.
//   - The back wall, spinal discs and hernias inside the abdomen are not covered,
//     and a defect that opens only under strain does not show in a scan at rest.
//
// # Memory
//
// Bytes gives an upper bound, and Options.MaxBytes refuses a series that needs
// more. 512×512×600 voxels of 0.8 mm need about 400 MB. Up to 8 cross-sections are
// worked on at the same time. The context is checked before every slice that is
// read, every cross-section and every place.
package wall
