package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	json "mddb/internal/jsonx"
	"mddb/internal/locate"
	"mddb/internal/segmenter"
)

// The settings of the connection to a segmentation model (dicom_segmenter.go).
// The model is a service of the operator; nothing is sent while
// MDDB_DICOM_SEGMENTER_URL is empty.
const (
	dicomSegmenterURLEnv       = "MDDB_DICOM_SEGMENTER_URL"
	dicomSegmenterTokenEnv     = "MDDB_DICOM_SEGMENTER_TOKEN" // #nosec G101 -- the variable's name, not a token
	dicomSegmenterAllowHTTPEnv = "MDDB_DICOM_SEGMENTER_ALLOW_HTTP"
	dicomSegmenterTimeoutEnv   = "MDDB_DICOM_SEGMENTER_TIMEOUT_MS"
	dicomSegmenterMaxJobsEnv   = "MDDB_DICOM_SEGMENTER_MAX_JOBS"
	dicomSegmenterNamesEnv     = "MDDB_DICOM_SEGMENTER_NAMES"
)

const (
	// dicomSegmenterMostJobs is the most an operator can allow at a time.
	dicomSegmenterMostJobs = 8
	// dicomMaxNamesBytes bounds the file with names of structures.
	dicomMaxNamesBytes = 1 << 20
)

// dicomSegmenterConfig says where the model is and what its names mean.
type dicomSegmenterConfig struct {
	segmenter.Config

	// MaxJobs is how many jobs run at the same time.
	MaxJobs int
	// Names maps a name of the model, as structureWords writes it, to an organ of
	// package locate; an empty one stores no mask.
	Names map[string]string
}

// readDicomSegmenter reads the settings of the connection.
func readDicomSegmenter(getenv func(string) string) (dicomSegmenterConfig, error) {
	c := dicomSegmenterConfig{MaxJobs: 1}
	c.URL, c.Token, c.Timeout = getenv(dicomSegmenterURLEnv), getenv(dicomSegmenterTokenEnv), segmenter.DefaultTimeout
	errs := []error{dicomBoolSetting(dicomSegmenterAllowHTTPEnv, getenv(dicomSegmenterAllowHTTPEnv), &c.AllowHTTP)}
	if c.URL != "" {
		if err := segmenter.CheckURL(c.URL, c.AllowHTTP); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dicomSegmenterURLEnv, err))
		}
	}
	ms := segmenter.DefaultTimeout.Milliseconds()
	jobs := int64(c.MaxJobs)
	errs = append(errs,
		dicomNumberSetting(getenv, dicomSegmenterTimeoutEnv, 1000, segmenter.MaxTimeout.Milliseconds(), &ms),
		dicomNumberSetting(getenv, dicomSegmenterMaxJobsEnv, 1, dicomSegmenterMostJobs, &jobs))
	c.Timeout, c.MaxJobs = time.Duration(ms)*time.Millisecond, int(jobs)
	if path := getenv(dicomSegmenterNamesEnv); path != "" {
		names, err := readStructureNames(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dicomSegmenterNamesEnv, err))
		}
		c.Names = names
	}
	return c, errors.Join(errs...)
}

func dicomNumberSetting(getenv func(string) string, name string, least, most int64, target *int64) error {
	value := getenv(name)
	if value == "" {
		return nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < least || n > most {
		return fmt.Errorf("%s must be a number from %d to %d", name, least, most)
	}
	*target = n
	return nil
}

// readStructureNames reads a JSON object from names of the model to organs.
func readStructureNames(path string) (map[string]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, errors.New("the file cannot be read")
	}
	if info.Size() > dicomMaxNamesBytes {
		return nil, fmt.Errorf("the file is larger than %d bytes", dicomMaxNamesBytes)
	}
	data, err := os.ReadFile(path) // #nosec G304 -- a path of the operator's configuration
	if err != nil {
		return nil, errors.New("the file cannot be read")
	}
	var given map[string]string
	if json.Unmarshal(data, &given) != nil {
		return nil, errors.New(`it must be a JSON object such as {"liver":"liver"}`)
	}
	names := make(map[string]string, len(given))
	for name, organ := range given {
		if organ != "" && !slices.Contains(locate.Organs(), locate.Organ(organ)) {
			return nil, fmt.Errorf("an organ must be one of %v, or empty", locate.Organs())
		}
		names[structureWords(name)] = organ
	}
	return names, nil
}

// structureWords is a name without its way of writing: the words in lower case
// and in order of the alphabet, so that kidney_left, Left Kidney and leftKidney
// are the same.
func structureWords(name string) string {
	var b strings.Builder
	lower := false
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) || lower && unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		lower = unicode.IsLower(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	words := strings.Fields(b.String())
	slices.Sort(words)
	return strings.Join(words, " ")
}

// organ is the organ of package locate a name of the model means, empty for
// none. store is false for a structure the operator does not want. The pancreas of
// the server is its body and tail only, so the operator has to say that the model
// means the same.
func (c *dicomSegmenterConfig) organ(name string) (organ string, store bool) {
	words := structureWords(name)
	if organ, named := c.Names[words]; named {
		return organ, organ != ""
	}
	for _, organ := range locate.Organs() {
		if organ != locate.Pancreas && structureWords(string(organ)) == words {
			return string(organ), true
		}
	}
	return "", true
}
