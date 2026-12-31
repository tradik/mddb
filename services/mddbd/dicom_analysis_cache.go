package main

import (
	"slices"
	"strings"
	"sync"
)

// Results of the analyses, kept in memory: an analysis takes seconds, and a
// viewer asks for the same one again, for a comparison and for the report of the
// study. A result is numbers and outlines, a few hundred kilobytes, and no part
// of an image. It is found by the digests of the slices, so one of replaced
// slices is never used, and it goes when the series is deleted
// (dicomVolumeCache.forget), when others were used after it, or with the
// server. dicom_analysis_saved.go stores the results for longer.

// dicomMaxAnalyses is how many results are kept.
const dicomMaxAnalyses = 64

// dicomAnalysisName names a result: the start of the keys of the series in the
// store, the digest of its slices, and what else went into the analysis.
type dicomAnalysisName struct{ kind, stored, digest, options string }

type dicomKeptAnalysis struct {
	name   dicomAnalysisName
	result any
}

type dicomAnalysisCache struct {
	mu sync.Mutex
	// kept has the result that was used last at its end.
	kept []dicomKeptAnalysis
}

// dicomAnalyses holds the results of the server.
var dicomAnalyses dicomAnalysisCache

// find returns a result, nil when it is not there. Nobody may change it.
func (c *dicomAnalysisCache) find(name dicomAnalysisName) any {
	c.mu.Lock()
	defer c.mu.Unlock()
	at := slices.IndexFunc(c.kept, func(k dicomKeptAnalysis) bool { return k.name == name })
	if at < 0 {
		return nil
	}
	found := c.kept[at]
	c.kept = append(slices.Delete(c.kept, at, at+1), found)
	return found.result
}

// latest returns the result of an analysis of the same slices that was used
// last, whatever its options were.
func (c *dicomAnalysisCache) latest(name dicomAnalysisName) (any, dicomAnalysisName) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range slices.Backward(c.kept) {
		if k.name.kind == name.kind && k.name.stored == name.stored && k.name.digest == name.digest {
			return k.result, k.name
		}
	}
	return nil, dicomAnalysisName{}
}

func (c *dicomAnalysisCache) keep(name dicomAnalysisName, result any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kept = slices.DeleteFunc(c.kept, func(k dicomKeptAnalysis) bool { return k.name == name })
	if len(c.kept) >= dicomMaxAnalyses {
		c.kept = slices.Delete(c.kept, 0, 1)
	}
	c.kept = append(c.kept, dicomKeptAnalysis{name, result})
}

// forget drops the results of the series whose keys start with prefix.
func (c *dicomAnalysisCache) forget(prefix string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kept = slices.DeleteFunc(c.kept, func(k dicomKeptAnalysis) bool { return strings.HasPrefix(k.name.stored, prefix) })
}
