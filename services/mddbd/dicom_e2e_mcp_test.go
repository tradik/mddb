package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"mddb/internal/imgcompare"
)

// The end-to-end steps of an AI client: the imaging tools over MCP, and a
// finding written back with the ordinary add.

// e2eToolResult is a tool's answer over MCP.
type e2eToolResult struct {
	Content []struct{ Type, Text, Data, MimeType string }
	IsError bool
}

// tool calls an MCP tool as a user through POST /mcp.
func (e *e2eEnv) tool(user, name string, args map[string]any) e2eToolResult {
	e.t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args}})
	if err != nil {
		e.t.Fatal(err)
	}
	reply := e.send(user, http.MethodPost, e.mcp.URL+"/mcp", "application/json", bytes.NewReader(body))
	var rpc struct{ Result e2eToolResult }
	if err := json.Unmarshal(reply.body, &rpc); err != nil || reply.status != http.StatusOK || len(rpc.Result.Content) == 0 {
		e.t.Fatalf("%s: %d %v %.400s", name, reply.status, err, reply.body)
	}
	return rpc.Result
}

// e2eToolJSON calls a tool that answers with one JSON text.
func e2eToolJSON(e *e2eEnv, name string, args map[string]any, out any) {
	e.t.Helper()
	args["collection"] = "scans"
	res := e.tool("clinician", name, args)
	if res.IsError || len(res.Content) != 1 {
		e.t.Fatalf("%s: %+v", name, res)
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), out); err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
}

func e2eMCP(t *testing.T, e *e2eEnv, subject string) {
	c := e2eHistory[2]
	var line dicomTimelineResponse
	e2eToolJSON(e, "dicom_timeline", map[string]any{"subjectId": subject, "modality": "CT"}, &line)
	if len(line.Studies) != len(e2eHistory)+1 || line.Studies[2].Series[0].Key != c.key() {
		t.Errorf("timeline: %+v", line)
	}
	var measured dicomMeasureResponse
	e2eToolJSON(e, "dicom_measure", map[string]any{"key": c.key(), "intervals": []any{map[string]any{"min": 100, "max": 300}}}, &measured)
	if len(measured.Intervals) != 1 || measured.Intervals[0].Voxels != e2ePlanted {
		t.Errorf("measure: %+v", measured.Intervals)
	}
	var compared imgcompare.Result
	e2eToolJSON(e, "dicom_compare", map[string]any{"subjectId": subject, "bodyPart": "CHEST", "modality": "CT"}, &compared)
	e2eCandidates(t, compared, "history")

	image := map[string]any{"collection": "scans", "key": c.key(), "index": 7}
	res := e.tool("clinician", "dicom_image", image)
	if res.IsError || len(res.Content) != 2 || res.Content[0].Type != "text" || res.Content[1].Type != "image" || res.Content[1].MimeType != "image/png" {
		t.Fatalf("image: %+v", res)
	}
	allOf(t, "the text", res.Content[0].Text, `"index":7`, `"studyDate":"`+c.date+`"`, `"unit":"HU"`)
	data, err := base64.StdEncoding.DecodeString(res.Content[1].Data)
	if err != nil {
		t.Fatal(err)
	}
	if got := e2ePNG(t, data).GrayAt(12, 14).Y; got != 255 {
		t.Errorf("the cuboid is drawn as %d", got)
	}

	// The source marks the X-ray as holding text: refused by default.
	res = e.tool("clinician", "dicom_image", map[string]any{"collection": "scans", "key": e2eXray.key()})
	if !res.IsError || len(res.Content) != 1 {
		t.Errorf("a marked image: %+v", res)
	}
	allOf(t, "the refusal", res.Content[0].Text, "burned-in text", dicomBurnedInEnv)
	if res = e.tool("stranger", "dicom_image", image); !res.IsError || len(res.Content) != 1 {
		t.Errorf("without permission: %+v", res)
	}
}

// e2eFinding writes a finding the way the documentation says and finds it in
// the timeline, under its series only.
func e2eFinding(t *testing.T, e *e2eEnv, subject string) {
	c := e2eHistory[2]
	key := c.key() + "/findings/larger-body"
	e.want(http.StatusOK, http.MethodPost, "/v1/add", fmt.Sprintf(`{"collection":"scans","key":%q,"lang":"en_US","contentMd":"Larger than before.",`+
		`"meta":{"kind":["dicomFinding"],"parent":[%q],"subjectId":[%q],"studyDate":[%q],"sliceIndex":["7"],"source":["e2e"],"reviewStatus":["candidate"]}}`,
		key, c.key(), subject, c.date), nil)
	for i, study := range e2eTimelineOf(e, subject).Studies {
		findings := study.Series[0].Findings
		if i != 2 {
			if len(findings) != 0 {
				t.Errorf("study %d has findings: %+v", i, findings)
			}
			continue
		}
		if len(findings) != 1 || findings[0].Key != key || findings[0].SliceIndex == nil || *findings[0].SliceIndex != 7 ||
			findings[0].Source != "e2e" || findings[0].ReviewStatus != "candidate" || findings[0].Text != "Larger than before." {
			t.Errorf("findings %+v", findings)
		}
	}
}
