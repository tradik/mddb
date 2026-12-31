// Package bowel looks at the bowel in a CT series of the abdomen: it measures
// gas, fluid and dense content, follows the lumen where that can be seen, measures
// its calibre and wall, and lists places for a clinician to look at. The places
// are suggestions. The package makes no diagnosis.
//
// # Method
//
// No trained model is used, and the same series always gives the same result.
//
//  1. Package trunk averages the series into cross-sections of the patient. In
//     every one the layer of muscle and bone around the abdomen is found (ring.go),
//     or taken from the result of package wall. What lies inside is read again and
//     averaged into cells of about 1.5 mm along the axes of the patient (scene.go).
//  2. Bones, lungs and the organs whose masks are given are left out (tissue.go).
//     Gas inside is lumen; bubbles close together mark stool (contents.go); dense
//     regions beside gas or away from vessels are contrast agent (dense.go).
//  3. Horizontal borders between gas and fluid are gas-fluid levels (levels.go).
//     Horizontal is seen from the position the patient was scanned in.
//  4. Flat pockets of gas without a visible wall, at places where free gas
//     collects, are gas outside bowel (outside.go).
//  5. The middle line of every lumen that is wide enough is the shortest way
//     through its middle (path.go). Every 5 mm the lumen is cut at right angles to
//     it and measured (section.go).
//  6. Place, calibre, folds and content give a coarse class (classify.go), with
//     the basis stated.
//  7. The values from the edge of gas outwards show the wall and the fat behind it
//     (profile.go), and the density of the fat around is held against that of the
//     same person elsewhere (fat.go). Small round bulges on segments like large
//     bowel are outpouchings (pouches.go).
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
// Bowel.Limits lists them in every result. The most important one: collapsed and
// fluid-filled bowel is neither followed nor measured, so an empty list says
// nothing about it. Bowel.Coverage says how much was followed.
//
// # Memory
//
// Bytes gives an upper bound, and Options.MaxBytes refuses a series that needs
// more. The context is checked before every slice that is read and between the
// steps and segments.
package bowel
