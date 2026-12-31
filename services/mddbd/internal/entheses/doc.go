// Package entheses looks for calcium at the places where tendons are attached to
// the pelvis and the thigh, and along the iliopsoas tendon, in a CT series. It also
// measures a cross-section of both iliopsoas muscles. The package makes no
// diagnosis. CT does not show whether a tendon is torn or inflamed.
//
// # Method
//
// No trained model is used, and the same series always gives the same result.
//
//  1. The femoral heads, the pubic bones and the iliac spines come from package
//     wall. Without them nothing can be said.
//  2. Each side is read in cells of 1 mm. What is clearly denser than the soft
//     tissue of the scan falls into connected parts; the large ones are bone
//     (scene.go).
//  3. The attachment sites are places on the bone, found by their position against
//     the femoral head (sites.go).
//  4. A small dense part near a site is a focus. Its size, density and distance to
//     the bone are measured, and rules say whether it may be a vessel, a vein stone
//     or an outgrowth of the bone (foci.go, kinds.go, spurs.go).
//  5. The iliopsoas is the muscle inside the iliac bone between the iliac spine and
//     the hip joint (muscle.go).
//
// # Coordinates
//
// Index coordinates are those of the series, counted from 0. Places in mm are in
// the axes of the patient: x to the left, y to the back, z to the head.
package entheses
