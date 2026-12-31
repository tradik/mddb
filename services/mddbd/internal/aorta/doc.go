// Package aorta finds the aorta in a CT series of the chest or the abdomen,
// measures it along its centreline and lists the places where a measurement
// reaches a limit. The results are measurements for a clinician to judge. The
// package does not name a condition.
//
// # Method
//
// No trained model is used, and the same series always gives the same result.
//
//  1. The series is averaged into cells of 2.5 mm along the axes of the patient,
//     so the result does not depend on how the patient lay (survey.go). The
//     vertebral column is followed in them (column.go).
//  2. At every height round things of the size of an aorta are looked for in
//     front and to the left of the column (circle.go). The aorta is the line
//     through them that goes on longest and changes least (track.go).
//  3. From the upper end of that line the vessel is followed against the blood,
//     over the arch and down to the heart, when the scan shows them (arch.go).
//  4. In cross-sections at right angles to the line the outer wall is the closed
//     curve with the clearest edge to fat, lung or bone (outline.go). The line is
//     moved into the middle of the curves and the cross-sections are taken again
//     (vessel.go).
//  5. Where a muscle or a vein of the same density touches the vessel, its edge
//     does not show. The radius then comes from the vessel above and below, and
//     the station says that its boundary is not clear.
//  6. The lower end is where two vessels of about equal size begin side by side
//     (branch.go).
//  7. Inside the outline follow calcium in the wall (tube.go, calcium.go), layers
//     (details.go), a second channel and gas (inside.go).
//
// # Coordinates
//
// Index coordinates are those of the series, counted from 0. Places in mm are in
// the axes of the patient: x to the left, y to the back, z to the head. Series,
// Place, Box and Vec are the types of package spine.
//
// # Measurement errors
//
// Every measurement has an Uncertainty: the truth is expected from PlusMinus below
// the value to PlusMinus above it, and Basis lists what that comes from
// (uncertainty.go). For a diameter these are the size of a voxel, the slant of the
// cross-section, found by turning it by the error of the centreline's direction,
// the sharpness of the edge, found by tracing it at a higher and a lower value, and
// the part of the wall that does not show. Without contrast agent the last two are
// the largest. Independent parts add by their squares. The bounds were checked with
// drawn vessels, not in a study with patients.
//
// Compare adds the errors of both series and that of the place in the other one. It
// marks a change only when it reaches the threshold and is larger than its error.
//
// Aorta.Confidence is the part of the wall on which an edge shows. It is not a
// probability of anything.
//
// # Refusals
//
// A series that does not allow reliable measurements gives a *Refusal and no
// numbers. Its Reason is one of the Reason constants.
//
// # Limits
//
//   - The scan needs at least 60 mm of the aorta of an adult beside the vertebral
//     column. An aorta that runs down on the right side is not found.
//   - Slices may be at most 5 mm apart and thick.
//   - Without contrast agent only the outer wall shows. Layers and channels
//     inside the vessel need contrast agent, apart from a layer in the wall that is
//     denser than the blood.
//   - Tissue of the same density that lies evenly around the vessel along most of
//     its length is measured as part of it in a scan without contrast agent. The
//     errors do not cover that.
//   - Calcium is not counted where bone or another vessel with contrast agent
//     touches the wall. Station.CalciumHidden says on how much of it.
//   - A tear between two channels shows only when it reaches from wall to wall in
//     a cross-section.
//   - The root of the aorta moves with the heart. Without gating its diameter is
//     not reliable.
//
// # Memory
//
// Analyse holds up to 12 bytes for every cell of the survey, and 2 bytes for every
// voxel of a box around the vessel. Bytes gives an upper bound, and
// Options.MaxBytes refuses a larger box. The masks take a bit per voxel in the
// slices they reach.
//
// Up to 8 cross-sections are worked on at the same time. The context is checked
// before every slice that is read and every cross-section.
package aorta
