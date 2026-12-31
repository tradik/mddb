// Package stonefacts measures a dense focus in a kidney in a CT series, such as a
// possible stone, and follows it over several dates. It gives numbers with their
// measurement errors. It does not say what the focus is, and it does not
// recommend a treatment.
//
// # What is measured
//
//   - Size (size.go): the largest diameter, the diameters along the axes of the
//     focus and of the patient, the volume and the sphericity.
//   - Density (density.go): mean, median, largest value and spread, the core
//     without the outermost voxels, and whether the focus is large enough for
//     its mean to be that of the material.
//   - Distance to the skin (rays.go): along rays to the side, obliquely and to the
//     back of the patient, with what each passes. Package trunk leaves out arms
//     and the table.
//   - Position (position.go): the third of the kidney, and collecting system or
//     parenchyma from package review.
//   - The way out (collecting.go, neck.go): neck, angle and distance to the
//     ureter, only with an outline of the collecting system.
//
// A measurement that is not possible is nil with a reason beside it.
//
// # Errors of the values
//
// Package measured combines the sources of error of every value: the size of the
// voxels and the thickness of the slices, a threshold moved up and down, the
// noise, voxels at the edge that hold tissue as well, and the direction of a ray.
// Small foci read less dense than they are. Their interval reaches up to the
// density that would give the same sum over the focus and its surroundings
// (material in density.go).
//
// # Reference points and published models
//
// options.go holds the reference points the measurements are compared with
// (factors.go). models.json holds rules published with their rates of success,
// each with its citation; outcome.go applies them. A model is not applied to a
// focus or a patient outside its study group. When a limit lies within the error
// of a measurement, all groups the focus can belong to are listed. To add a model
// or take one out, load another table with LoadModels and pass it in
// Options.Table. Statement goes with every answer.
//
// # Several dates
//
// Follow (history.go) lists the changes between dates, each with its error and
// whether it exceeds it. The caller has matched the foci.
//
// # Memory
//
// Only the slices around the focus and the kidney are read. Bytes tells the
// memory a request needs, and Options.MaxBytes bounds it.
package stonefacts
