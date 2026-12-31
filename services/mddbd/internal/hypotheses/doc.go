// Package hypotheses weighs competing explanations of a finding that is followed
// over several dates, such as a dense focus seen again where a stone was
// treated. It calculates; it does not diagnose, and it recommends nothing.
//
// # The calculation
//
// Every explanation of a scenario has a prior and a likelihood, which is a
// product of named factors. The posterior is prior times likelihood, divided by
// the sum over all explanations (evaluate.go). A factor belongs to one class:
//
//   - published: a rate from cited studies (published.go). The first study gives
//     the value. The range spans the intervals of all studies of the factor,
//     because studies differ from each other by more than their own intervals.
//   - measured: worked out from the measurements of the scans and their errors
//     (measure.go).
//   - assumed: entered by the clinician. It has no default. Until it is entered,
//     the result is a range and a function of it.
//
// A published factor whose studies do not cover the time since the treatment is
// treated as assumed, and so is one the clinician replaces by a value of their
// own.
//
// # Ranges
//
// The range of a posterior holds its lowest and highest value while every factor
// lies anywhere in its own range (spread.go). No distribution is assumed for
// inputs nobody has measured, and nothing is drawn at random, so there is no
// seed. Each explanation is linear in every factor, so a posterior rises or falls
// steadily along each of them and its extremes lie at the ends of the ranges. The
// one exception, stepped, is searched in steps.
//
// # Scenarios
//
// scenarios.json holds them. LoadScenarios refuses a table with a published factor
// that lacks its citation, number of patients, population or rate, and an assumed
// factor without a hint of what to look for.
package hypotheses
