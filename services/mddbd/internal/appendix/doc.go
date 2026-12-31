// Package appendix looks for the vermiform appendix in a CT series of the abdomen:
// a thin tube that leaves the caecum and ends blind. It measures what it finds and
// lists places for a clinician to look at. The package makes no diagnosis, and it
// says when the scan does not allow an answer.
//
// # Method
//
// No trained model is used, and the same series always gives the same result.
//
//  1. The caecum comes from the result of package bowel: the lowest place of the
//     part like large bowel that reaches into the lower right (caecum.go). Without
//     it nothing can be said.
//  2. The surroundings are read in full resolution in cells of 1 mm. Soft tissue
//     and gas stand out against fat; what is wider than Options.MaxDiameterMm is
//     left out, so that thin tubes and sheets remain (tube.go).
//  3. A wave runs through them from the caecum. Its front falls into parts; a chain
//     of small round parts is a tube (wave.go). A tube that ends without touching
//     anything else is blind (candidates.go).
//  4. Every 2 mm the tube is cut at right angles to its middle line. The outer edge
//     is where the value is halfway between the wall and the fat, the inner one
//     where it is halfway between the wall and the content (section.go).
//  5. The content is named by its density, dense objects in it are measured
//     (contents.go), the fat around is held against the fat of the same scan
//     elsewhere (fat.go), and fluid without a wall is looked for nearby (fluid.go).
//
// # Answers
//
// Status is one of four. StatusNotFound is given only when the scan allows a
// structure of a few millimetres to be seen and none was; otherwise the status is
// StatusNotAssessable and Reasons says why. Neither means that the appendix is
// normal or missing.
//
// # Coordinates
//
// Index coordinates are those of the series, counted from 0. Places in mm are in
// the axes of the patient: x to the left, y to the back, z to the head.
package appendix
