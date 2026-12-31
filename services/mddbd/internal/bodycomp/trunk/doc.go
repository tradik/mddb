// Package trunk finds the outline of a person's trunk in a CT series, on planes
// across the patient. It serves the packages bodycomp and stonefacts.
//
// # Method
//
//  1. The series is averaged into cells of about 1.5 mm across and 5 mm along the
//     patient (planes.go), so the result does not depend on how the patient lay
//     or which way the slices run.
//  2. In every plane, what is denser than halfway between air and tissue belongs
//     to the body, clothing or the table. Sheets thinner than 6 mm, such as the
//     shell of a table, blankets and tubes, are cut off, and holes are filled
//     (outline.go).
//  3. Parts that only touch each other over less than 40 mm are separated. The
//     largest is the trunk. Smaller ones beside it are arms; two of similar size
//     are the legs, which both stay.
//  4. Where the trunk ends at the border of the scanned field, the outline is cut
//     off there.
package trunk
