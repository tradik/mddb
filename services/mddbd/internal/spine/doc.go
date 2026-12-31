// Package spine finds the vertebral column in a CT series, separates it into
// vertebral bodies and disc spaces, measures them and lists the levels where a
// measurement stands out against the neighbours. The results are measurements
// for a clinician to judge. The package does not name a condition.
//
// # Method
//
// No trained model is used, and the same series always gives the same result.
//
//  1. The series is averaged into cells of 2.5 mm along the axes of the patient,
//     so the result does not depend on how the patient lay. The values that part
//     soft tissue from bone come from the scan itself (survey.go).
//  2. The spinal canal is followed as the place with bone around it (canal.go),
//     and the vertebral bodies in front of it by their edge (column.go).
//  3. Along the line through the bodies a disc is a plane of low density between
//     two endplates. The discs are chosen together, so that the distances between
//     them change little (discs.go).
//  4. The surface of an endplate lies halfway between the density of the disc and
//     that of the endplate (endplate.go), and the outline of a body where the
//     density drops most (outline.go).
//  5. Labels are counted from the lowest pair of ribs or from the sacrum
//     (anchors.go). Without either the levels are numbered.
//
// # Coordinates
//
// Index coordinates are those of the series, counted from 0. Places in mm are in
// the axes of the patient: x to the left, y to the back, z to the head.
//
// # Refusals
//
// A series that does not allow reliable measurements gives a *Refusal and no
// numbers. Its Reason is one of the Reason constants.
//
// # Limits
//
//   - The scan needs three complete vertebral bodies of an adult's thoracic or
//     lumbar column. The cervical column is not measured: its bodies are lower
//     than the smallest distance the discs are searched at.
//   - Slices may be at most 3 mm apart and thick along the column. In drawn columns
//     heights are within 1 mm of the truth with slices of about 1 mm, and within
//     1.5 mm with slices of 3 mm.
//   - Vertebrae that have grown together have no disc to part them. A boundary
//     without clear endplates between clear ones is listed for review.
//   - Counting from one landmark is off by one in a person with 11 or 13 pairs of
//     ribs or 4 or 6 lumbar vertebrae. When both landmarks show and disagree, the
//     levels are numbered.
//   - Offsets and angles depend on the position of the patient. They are smaller
//     lying down than standing.
//
// # Memory
//
// Analyse holds up to 18 bytes for every cell of the survey, and 2 bytes for every
// voxel of a box around the column, 140 mm wide and 145 mm deep plus what the
// column wanders. For 512×512×600 voxels of 0.8 mm that is about 100 MB and 50 MB.
// Bytes gives an upper bound, and Options.MaxBytes refuses a larger box. The
// masks take a bit per voxel in the slices they reach.
//
// Up to 8 cross-sections are worked on at the same time. The context is checked
// before every slice that is read and every cross-section.
package spine
