package main

import (
	"mddb/internal/reference"
	"mddb/internal/register"
	"mddb/internal/segmenter"
	"mddb/internal/stats"
)

// The report of a study: what is stored and measured about it in one answer.
// Every number is a dicomReportMeasure, so that the text form, the glossary and
// the form for a language model handle them alike. dicomReportCatalog has the
// unit and the definition of each name.

// dicomReportSchema is the version of the structure. It grows when a field is
// removed or changes its meaning; a field that is added does not change it.
const dicomReportSchema = 1

type dicomReport struct {
	SchemaVersion int `json:"schemaVersion"`
	// GeneratedAt, like every date, is absent from a de-identified report.
	GeneratedAt  string              `json:"generatedAt,omitempty"`
	Software     string              `json:"software"`
	Deidentified bool                `json:"deidentified"`
	Study        dicomReportStudy    `json:"study"`
	Series       []dicomReportSeries `json:"series"`
	Organs       []dicomReportOrgan  `json:"organs"`
	// NotReviewed are organs whose mask could not be used.
	NotReviewed []dicomReportSkipped `json:"notReviewed"`
	// KidneyAsymmetry is the left less the right kidney; empty without both.
	KidneyAsymmetry []dicomReportMeasure `json:"kidneyAsymmetry"`
	Findings        dicomReportFindings  `json:"findings"`
	// Patient has the stated facts and what is calculated from them.
	Patient *dicomReportPatient `json:"patient,omitempty"`

	// Spine, Aorta, Body, Wall, Bowel, Vessels, Appendix and Entheses (the
	// attachments of tendons) are there when they were measured at one of the dates. StoneFacts has the dense foci of the kidneys that nobody rejected.
	Spine      *dicomReportSection     `json:"spine,omitempty"`
	Aorta      *dicomReportSection     `json:"aorta,omitempty"`
	Body       *dicomReportSection     `json:"body,omitempty"`
	Wall       *dicomReportSection     `json:"wall,omitempty"`
	Bowel      *dicomReportSection     `json:"bowel,omitempty"`
	Vessels    *dicomReportSection     `json:"vessels,omitempty"`
	Appendix   *dicomReportSection     `json:"appendix,omitempty"`
	Entheses   *dicomReportSection     `json:"entheses,omitempty"`
	StoneFacts []dicomReportStoneFacts `json:"stoneFacts,omitempty"`
	// Hypotheses are calculations a clinician stored.
	Hypotheses []dicomReportCalculation `json:"hypotheses,omitempty"`
	// Entered are notes and results of other examinations a clinician entered.
	Entered    []dicomReportEntry       `json:"entered,omitempty"`
	References []dicomReportReference   `json:"referenceSets"`
	Glossary   []dicomReportExplanation `json:"glossary"`
	Limits     []string                 `json:"limits"`
	Disclaimer string                   `json:"disclaimer"`

	// notIncluded are the keys of confirmed findings nothing was found for.
	notIncluded []string
	// asked is the option references of the request.
	asked dicomReferenceChoice
}

// dicomReportStudy says what was scanned. The facts about the patient are those
// of dicomReport.Patient that hold at the study.
type dicomReportStudy struct {
	Key             string   `json:"key,omitempty"`
	SubjectID       string   `json:"subjectId,omitempty"`
	StudyDate       string   `json:"studyDate,omitempty"`
	Modality        string   `json:"modality,omitempty"`
	BodyPart        string   `json:"bodyPart,omitempty"`
	PatientSex      string   `json:"patientSex,omitempty"`
	PatientAgeBand  string   `json:"patientAgeBand,omitempty"`
	PatientWeightKg *float64 `json:"patientWeightKg,omitempty"`
	PatientHeightM  *float64 `json:"patientHeightM,omitempty"`
}

// dicomReportSeries is how a series the report measures was made.
type dicomReportSeries struct {
	// Ref names the series within the report.
	Ref             string `json:"ref"`
	Key             string `json:"key,omitempty"`
	Kernel          string `json:"kernel,omitempty"`
	PatientPosition string `json:"patientPosition,omitempty"`
	// ContrastStated is yes, no or unknown, as the scan says. ContrastSeen is
	// true when the density of an organ says that there is contrast agent.
	ContrastStated string               `json:"contrastStated"`
	ContrastSeen   bool                 `json:"contrastSeen"`
	Measures       []dicomReportMeasure `json:"measures"`
}

// dicomReportMeasure is one number.
type dicomReportMeasure struct {
	Name string `json:"name"`
	// At names the part of the spine or the aorta that was measured.
	At    string  `json:"at,omitempty"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"`
	// Signed is true for a measure that can be below 0, as the catalogue says.
	Signed      bool               `json:"signed,omitempty"`
	Uncertainty *stats.Uncertainty `json:"uncertainty,omitempty"`
	CI95        *stats.Interval    `json:"ci95,omitempty"`
	// ComparedWith is the limit or the reference the value was set against.
	ComparedWith *dicomReportLimit `json:"comparedWith,omitempty"`
}

type dicomReportLimit struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

type dicomReportOrgan struct {
	Organ     string `json:"organ"`
	SeriesRef string `json:"seriesRef"`
	MaskKey   string `json:"maskKey,omitempty"`
	// Method is how the outline was made; Located that the server found it, with
	// Confidence.
	Method  string `json:"method"`
	Located bool   `json:"located"`
	// Source is builtin, segmenter, seeds or imported; Model names the model of the
	// segmenter. OtherOutlines are those of the same organ and series that were not
	// used.
	Source        string           `json:"source"`
	Model         *segmenter.Model `json:"model,omitempty"`
	OtherOutlines []dicomOutline   `json:"otherOutlines,omitempty"`

	Confidence *float64 `json:"confidence,omitempty"`
	// Incomplete: the scan ends inside the organ.
	Incomplete bool                 `json:"incomplete"`
	Measures   []dicomReportMeasure `json:"measures"`
	// References set measures beside published values, absent where there are none.
	References []reference.Assessment `json:"references,omitempty"`
	OverTime   dicomReportTime        `json:"overTime"`
	Notes      []string               `json:"notes"`
}

type dicomReportSkipped struct {
	Organ  string `json:"organ"`
	Reason string `json:"reason"`
}

type dicomReportFindings struct {
	Confirmed   []dicomReportFinding `json:"confirmed"`
	Unconfirmed []dicomReportFinding `json:"unconfirmed"`
	Rejected    []dicomReportFinding `json:"rejected"`
	// SeenBefore were found at an earlier date and are not in this scan.
	SeenBefore []dicomReportFinding `json:"seenBeforeOnly"`
}

type dicomReportFinding struct {
	ID    string `json:"id"`
	Organ string `json:"organ"`
	// Kind is denseFocus, densityArea, unusualRegion or liverDensity.
	Kind string `json:"kind"`
	// Suggestion is the code of what it may be, Meaning the same in words.
	Suggestion string   `json:"suggestion,omitempty"`
	Meaning    string   `json:"meaning"`
	Reasons    []string `json:"reasons,omitempty"`
	// Confidence says how clearly the rules are met; it is no probability.
	Confidence *float64 `json:"confidence,omitempty"`
	// DecidedAt is when the clinician decided, DecidedBy the user name.
	DecidedAt   string               `json:"decidedAt,omitempty"`
	DecidedBy   string               `json:"decidedBy,omitempty"`
	DecisionKey string               `json:"decisionKey,omitempty"`
	Place       *dicomReportPlace    `json:"place,omitempty"`
	Measures    []dicomReportMeasure `json:"measures"`
	// UnlikeSets, Percentiles and FalseMarks are for an unusual region.
	UnlikeSets  []string                 `json:"unlikeSets,omitempty"`
	Percentiles []dicomNoveltyPercentile `json:"percentiles,omitempty"`
	OverTime    *dicomReportTime         `json:"overTime,omitempty"`

	kind, at string // the decision it belongs to, see dicomDecisions.about
	// seen are the scans that show a dense focus (dicom_report_entered.go).
	seen []dicomFocusSeen
}

type dicomReportPlace struct {
	Words    string       `json:"words,omitempty"`
	Centre   dicomSeed    `json:"centre"`
	CentreMm register.Vec `json:"centreMm"`
}

// dicomReportTime is something over the dates up to that of the study. Days are
// counted back from the study.
type dicomReportTime struct {
	Dates   []dicomReportDate   `json:"dates"`
	Changes []dicomReportChange `json:"changes"`
	Trends  []dicomReportTrend  `json:"trends"`
	// TrendNote says why there is no trend.
	TrendNote string `json:"trendNote,omitempty"`
}

type dicomReportDate struct {
	StudyDate string `json:"studyDate,omitempty"`
	// DaysBefore is absent when a date is not known.
	DaysBefore *int                 `json:"daysBefore,omitempty"`
	When       string               `json:"when"`
	Measures   []dicomReportMeasure `json:"measures"`
	// The next four are for the analyses of a whole series. NotMeasured says
	// why there are no measures, SeriesKey which series was or can be measured, Limits what is
	// uncertain, ToReview what reached a limit.
	NotMeasured string   `json:"notMeasured,omitempty"`
	SeriesKey   string   `json:"seriesKey,omitempty"`
	Limits      []string `json:"limits,omitempty"`
	ToReview    []string `json:"toReview,omitempty"`
	// Notes say where something was measured.
	Notes []string `json:"notes,omitempty"`
	// The rest is for a dense focus: whether the scan shows it, and what lies at
	// its place there.
	Classification        string           `json:"classification,omitempty"`
	Reason                string           `json:"reason,omitempty"`
	Place                 *dicomSeed       `json:"place,omitempty"`
	ExpectedFalseMarkRate *dicomFalseMarks `json:"expectedFalseMarkRate,omitempty"`
}

type dicomReportChange struct {
	FromDate string `json:"fromDate,omitempty"`
	ToDate   string `json:"toDate,omitempty"`
	From     string `json:"from"`
	To       string `json:"to"`
	// Days lie between the two; absent when a date is not known.
	Days *int `json:"days,omitempty"`
	// Overall: from the first to the last date, over the ones between.
	Overall     bool                    `json:"overall,omitempty"`
	Differences []dicomReportDifference `json:"differences"`
	// Flagged names what reached its threshold and lies beyond the error; Limits
	// says why the scans compare badly.
	Flagged []string `json:"flagged"`
	Limits  []string `json:"limits"`
}

type dicomReportDifference struct {
	Name string `json:"name"`
	At   string `json:"at,omitempty"`
	Unit string `json:"unit,omitempty"`
	// Before, After and Flagged are for the analyses of a whole series.
	Before     *float64          `json:"before,omitempty"`
	After      *float64          `json:"after,omitempty"`
	Flagged    bool              `json:"flagged,omitempty"`
	Difference dicomReportValue  `json:"difference"`
	Beyond     *bool             `json:"beyondMeasurementError,omitempty"`
	Percent    *dicomReportValue `json:"percent,omitempty"`
	PerYear    *dicomReportValue `json:"perYear,omitempty"`
}

type dicomReportValue struct {
	Value       float64            `json:"value"`
	Uncertainty *stats.Uncertainty `json:"uncertainty,omitempty"`
}

type dicomReportTrend struct {
	Name string `json:"name"`
	At   string `json:"at,omitempty"`
	Unit string `json:"unit"`
	stats.Trend
}

// dicomReportReference is a set an organ was compared with by vectors.
type dicomReportReference struct {
	Organ string `json:"organ"`
	Set   string `json:"set"`
	// ReferenceSize is the number of cubes in it.
	ReferenceSize         int                       `json:"referenceSize"`
	Insufficient          bool                      `json:"insufficientReference"`
	Reason                string                    `json:"reason,omitempty"`
	Demographics          *dicomNoveltyDemographics `json:"demographics,omitempty"`
	ExpectedFalseMarkRate *dicomFalseMarks          `json:"expectedFalseMarkRate,omitempty"`
}

type dicomReportExplanation struct {
	Term    string `json:"term"`
	Meaning string `json:"meaning"`
}

// dicomReportSection is a place for the measurements of another part of the
// body.
type dicomReportSection struct {
	Measures []dicomReportMeasure `json:"measures"`
	// OverTime has the dates up to that of the study.
	OverTime *dicomReportTime `json:"overTime,omitempty"`
	Notes    []string         `json:"notes,omitempty"`
	// References set measures beside published values.
	References []reference.Assessment `json:"references,omitempty"`
	// Decisions are those of a clinician about the places to review in the notes.
	Decisions []dicomMarkDecision `json:"decisions,omitempty"`

	bounds []string // names of the measures that are lower bounds
}
