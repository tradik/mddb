package main

import (
	"testing"
	"time"

	"mddb/internal/locate"
	"mddb/internal/phantom"
	"mddb/internal/segmenter"
)

// The calls that check the output schemas of the tools of the segmentation
// model, and what it adds to those of other tools.

const (
	outputModelStudy = "dicom/98"
	outputModelled   = outputModelStudy + "/1"
	outputModelXray  = outputModelStudy + "/2"
	outputModelHeld  = "dicom/99/1" // its job does not end
	outputModelPrior = "dicom/90/1"
)

// outputModel has the keys that are known once the jobs have run.
var outputModel struct {
	done, running, mask string
	config              dicomSegmenterConfig
}

func outputSegmented(t *testing.T, s *Server) func() {
	t.Helper()
	undo, auth, config := outputOrgans(t, s), s.AuthManager, s.Dicom.Segmenter
	s.AuthManager = NewAuthManager(s.DB, AuthConfig{})
	s.AuthManager.users["alice"] = &User{Username: "alice"}
	s.AuthManager.permissions["alice"] = []*Permission{{Username: "alice", Collection: "*", Read: true, Write: true}}
	back := func() { s.AuthManager, s.Dicom.Segmenter = auth, config; undo() }
	if outputModel.mask != "" {
		s.Dicom.Segmenter = outputModel.config
		return back
	}
	m := smtConnect(t, s)
	s.Dicom.Segmenter.MaxJobs = 3
	outputModel.config = s.Dicom.Segmenter
	for key, date := range map[string]string{outputModelled: "2024-02-02", outputModelPrior: "2023-02-02", outputModelHeld: "2024-02-02"} {
		c := phaCT(phantom.Plain(), phantom.Supine)
		c.meta[dicomMetaSubjectID], c.meta[dicomMetaStudyDate], c.meta[metaParent] = "S9", date, key[:8]
		c.store(t, s, "docs", key)
	}
	xray := serXray()
	xray.meta[metaParent] = outputModelStudy
	xray.store(t, s, "docs", outputModelXray)
	addTestDoc(t, s, "docs", outputModelStudy, dicomDocumentLang, "a study", dicomMeta{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S9"}, dicomMetaStudyDate: {"2024-02-02"}})
	smtOrgans(t, s, m, outputModelPrior, locate.Liver)
	smtPlaces(t, s, m, outputModelPrior)
	smtModelMask(t, s, outputModelPrior)
	smtOrgans(t, s, m, outputModelled, locate.Liver, locate.Spleen)
	smtPlaces(t, s, m, outputModelled)
	m.Table[1].Name = "Another part"
	m.Table = append(m.Table, segmenter.Structure{Label: 9, Name: "Nothing"}, segmenter.Structure{Label: 10, Name: "Edge"})
	organs := m.Label
	m.Label = func(slice, row, column int, hu int16) uint8 {
		if slice == 0 && row == 0 {
			return 10
		}
		return organs(slice, row, column, hu)
	}
	job := smtRun(t, s, `"study":"`+outputModelStudy+`"`)
	mask := ""
	for _, series := range job.Series {
		for _, stored := range series.Masks {
			if stored.Organ != "" {
				mask = stored.Key
			}
		}
	}
	smtChoose(t, s, mask)
	smtChoose(t, s, outputModelled+dicomMasksOf+"liver")
	smtChoose(t, s, mask)
	m.Model.Version = "2"
	smtModelMask(t, s, outputModelled)
	// Another service, so that the jobs of this one still end.
	held, hold := smtHeld(t, s, smtConnect(t, s), `"key":"`+outputModelHeld+`"`)
	s.Dicom.Segmenter = outputModel.config
	t.Cleanup(func() {
		close(hold)
		outputModel.mask = ""
	})
	outputModel.done, outputModel.running, outputModel.mask = job.ID, held, mask
	return back
}

func outputSegmenterCases() map[string][]outputCase {
	alice := &JWTClaims{Username: "alice"}
	of := func(name string, args map[string]any) outputCase {
		args["collection"] = "docs"
		return outputCase{name: name, args: args, prepare: outputSegmented, slow: true, claims: alice}
	}
	// What is known only once the jobs have run.
	later := func(name string, args map[string]any, fill func(args map[string]any)) outputCase {
		c := of(name, args)
		c.prepare = func(t *testing.T, s *Server) func() {
			undo := outputSegmented(t, s)
			fill(args)
			return undo
		}
		return c
	}
	id := func(name string, job *string) outputCase {
		return later(name, map[string]any{}, func(args map[string]any) { args["id"] = *job })
	}
	unreachable := of("no service", map[string]any{})
	unreachable.prepare = func(t *testing.T, s *Server) func() {
		undo := outputSegmented(t, s)
		s.Dicom.Segmenter.URL = "http://127.0.0.1:1"
		return undo
	}
	run := of("run", map[string]any{"key": outputModelPrior})
	run.settle = func(t *testing.T, s *Server) {
		for range 6000 {
			running := 0
			for _, job := range s.segmenterJobs.of("docs") {
				if job.State == dicomJobRunning {
					running++
				}
			}
			if running == 1 { // the one that is held
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("the job did not end")
	}
	return map[string][]outputCase{
		"dicom_segmenter":        {of("connected", map[string]any{}), unreachable},
		"dicom_segmenter_run":    {run},
		"dicom_segmenter_job":    {id("done", &outputModel.done), id("running", &outputModel.running)},
		"dicom_segmenter_cancel": {id("done", &outputModel.done)},
		"dicom_segment": {
			of("of the model", map[string]any{"key": outputModelled, "organ": string(locate.Liver), "prefer": dicomSourceSegmenter}),
			of("in its place", map[string]any{"key": outputModelled, "organ": string(locate.Gallbladder), "prefer": dicomSourceSegmenter}),
		},
		"dicom_review": {later("vectors of a model", map[string]any{"key": outputModelled, "novelty": map[string]any{"space": dicomSourceSegmenter}},
			func(args map[string]any) { args["mask"] = outputModel.mask })},
		"dicom_report":   {of("outline of a model", map[string]any{"study": outputModelStudy, "deidentify": false})},
		"dicom_timeline": {of("masks of a model", map[string]any{"subjectId": "S9"})},
	}
}
