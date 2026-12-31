// Package reference compares measurements of a CT series with published reference
// values, by the sex, the age and the size of the patient where a study gives
// them. It says where a value lies in the group of a study. It gives no verdict
// about the patient, and Statement goes with every answer.
//
// # The table
//
// entries.json holds studies with their citation and entries with their numbers,
// in the form the study gives them: mean and standard deviation, percentiles, a
// regression or a cut-off (types.go). LoadEntries refuses the whole table when a
// row lacks its citation, its number of persons, its population or its numbers
// (check.go), because a reference nobody can look up is worse than none. The
// operator can load a table of their own under the same rules.
//
// # Which entries apply
//
// An entry applies when the definition of the measurement matches, the scan was
// made as the study needs it, and the patient is within the sex, the ages and the
// size the study covers (applicable.go). Otherwise the answer says why not, and
// which fact is missing. Where a study does not state the range of its ages, the
// table has the mean and two standard deviations on both sides, and a note says
// so. Nothing is worked out beyond the range of a study.
//
// # Where the value lies
//
// The interval of error of the measurement is carried through, so a z-score and a
// percentile come with their range (standing.go). Between two published
// percentiles the percentile is taken from the straight line between them. Two
// that are more than 50 apart, such as the ends of a reference interval, give no
// percentile; Range then says on which side of them the value lies. Beyond the
// outermost percentile the answer is "below" or "above" it. From a mean and a
// standard deviation a Gaussian distribution is assumed, and a note says so.
//
// Several studies of one measurement are all returned. They are not merged, and
// Agreement tells how far they are apart.
package reference
