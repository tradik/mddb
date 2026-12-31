// Package vessels follows the blood vessels of the trunk in a CT series and
// measures them: the branches of the aorta, the vena cava and its branches, and the
// portal system. It names what the anatomy around it makes certain, and marks
// places where a measurement reaches a documented threshold for a clinician to look
// at. It gives no diagnosis. Everything is computed by fixed rules; the same input
// gives the same answer.
//
// # Contrast agent
//
// The phase is measured first, from the density of the aorta, the vena cava, the
// portal region and the layers of the kidneys. It decides which systems can be
// followed. Without contrast agent blood is as dense as the tissue around it: no
// tree is built, and the answer holds the aorta and the iliac arteries of package
// aorta, an approximate vena cava, and calcium beside the known courses. Arteries
// and veins of the same density cannot be told apart at the aorta, so in a venous
// phase the veins are followed and the arteries are not.
//
// # Method
//
// The part of the series around the aorta is resampled to a lattice of cubes along
// the axes of the patient. Cells of the density of blood that are no bone, bowel,
// organ or urinary tract are candidates. From every place where candidates touch
// the trunk, lines that keep to the middle are followed to their ends, longest
// first, and across short parts without contrast agent when a vessel goes on in the
// same direction. Cross-sections at right angles to these lines are then measured in
// the voxels of the series, every 2.5 mm, with the edge of the lumen halfway
// between the blood and what lies around it.
//
// A cross-section is compared with the same vessel from 5 to 30 mm before and
// behind, on a straight line between both, so that a vessel that tapers is not
// narrowed. Stations at branches, beside other vessels, near metal and near the
// heart are measured and not compared. A diameter below three voxels never marks a
// narrowing: it is listed as unresolved.
//
// # Coordinates and results
//
// Places are given as voxels of the series and in mm along the axes of the patient:
// to the left, to the back and to the head. Every measurement has its error as a
// measured.Value. Confidence is the part of the listed checks that passed and not a
// probability. Masks are left out of the JSON.
//
// # Errors
//
// A series that allows no reliable measurement gives a *Refusal: no CT, slices that
// are too thick or uneven, an aorta that does not show, metal, or too little memory.
// A series without contrast agent, or one that is too coarse for branches, is no
// error; TreeReason and the Reason of every System say why there is no tree.
// Compare gives ErrPhase for two phases and ErrNoMatch when no named vessel shows
// in both. Options out of range wrap ErrOptions.
//
// # Limits
//
// The branches were tried out on drawn vessels only, not on scans of patients with
// contrast agent. An empty list of places does not mean that the vessels are
// healthy; the coverage of each system says what was looked at.
//
// # Memory
//
// The part that is looked at reaches 135 mm to each side of the aorta, 130 mm to
// the front, 75 mm to the back, 320 mm above and 330 mm below the place where the
// aorta divides. It needs about 26 bytes per cell of 1.2 mm, 2 bytes per voxel and
// 96 MiB, which Bytes computes. Options.MaxBytes bounds it.
package vessels
