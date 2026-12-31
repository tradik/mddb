package main

import (
	"fmt"
	"strings"
	"testing"
)

// dicomEnv is a getenv over a map.
func dicomEnv(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestDicomConfigDefaults(t *testing.T) {
	c, err := parseDicomConfig(dicomEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.PseudonymKey != nil || c.KeepIdentifiers || c.McpIdentifiers || c.McpSegmenter || c.KeepDescriptions || c.AllowNoAuth || c.Embed || c.Describe || c.KeepDemographics ||
		c.BurnedIn != dicomBurnedInFlagged || c.MaxUploadBytes != 1<<30 || c.MaxSeriesBytes != 1<<30 || c.MaxAnalysisBytes != 1<<30 {
		t.Errorf("defaults: %#v, %+v", c, c)
	}
}

func TestDicomConfigReadsEverySetting(t *testing.T) {
	key := strings.Repeat("k", 32)
	c, err := parseDicomConfig(dicomEnv(map[string]string{
		dicomPseudonymKeyEnv: key, dicomKeepIdentifiersEnv: "true", dicomMcpIdentifiersEnv: "true", dicomMcpSegmenterEnv: "true", dicomKeepDescriptionsEnv: "TRUE", dicomBurnedInEnv: "Strict",
		dicomAllowNoAuthEnv: "true", dicomMaxUploadBytesEnv: "10", dicomMaxSeriesBytesEnv: "20", dicomMaxAnalysisBytesEnv: "30", dicomMaxAttachmentBytesEnv: "40", dicomEmbedEnv: "true", dicomDescribeEnv: "true", dicomKeepDemographicsEnv: "true",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if string(c.PseudonymKey) != key || !c.KeepIdentifiers || !c.McpIdentifiers || !c.McpSegmenter || !c.KeepDescriptions || !c.AllowNoAuth || !c.Embed || !c.Describe || !c.KeepDemographics ||
		c.BurnedIn != dicomBurnedInStrict || c.MaxUploadBytes != 10 || c.MaxSeriesBytes != 20 || c.MaxAnalysisBytes != 30 || c.MaxAttachmentBytes != 40 {
		t.Error("a setting was not read")
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if text := fmt.Sprintf(format, c); strings.Contains(text, "kkkk") || !strings.Contains(text, "pseudonymKeySet:true") {
			t.Errorf("%s shows %q", format, text)
		}
	}
}

func TestDicomConfigRefusesInvalidSettings(t *testing.T) {
	_, err := parseDicomConfig(dicomEnv(map[string]string{
		dicomPseudonymKeyEnv: "tooShortSecret", dicomBurnedInEnv: "maybe", dicomAllowNoAuthEnv: "1", dicomMcpIdentifiersEnv: "yes", dicomDescribeEnv: "on",
		dicomMaxUploadBytesEnv: "1GB", dicomMaxSeriesBytesEnv: "0", dicomMaxAnalysisBytesEnv: "1G",
	}))
	if err == nil {
		t.Fatal("invalid settings accepted")
	}
	for _, want := range []string{
		"MDDB_DICOM_PSEUDONYM_KEY must be at least 32 bytes long", "MDDB_DICOM_BURNED_IN must be flagged, strict or allow",
		"MDDB_DICOM_MCP_IDENTIFIERS must be true or false", "MDDB_DICOM_DESCRIBE must be true or false", "MDDB_DICOM_ALLOW_NO_AUTH must be true or false", "MDDB_DICOM_MAX_UPLOAD_BYTES must be a positive number of bytes",
		"MDDB_DICOM_MAX_SERIES_BYTES must be a positive number of bytes", "MDDB_DICOM_MAX_ANALYSIS_BYTES must be a positive number of bytes",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q is missing in: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "tooShortSecret") {
		t.Error("the message prints the key")
	}
	if c, err := parseDicomConfig(dicomEnv(map[string]string{dicomEmbedEnv: "false"})); err != nil || c.Embed {
		t.Errorf("false: %v", err)
	}
}

func TestDicomKeyIsASecretSetting(t *testing.T) {
	for _, aud := range []configAudience{audienceEndpoint, audienceBundle} {
		if got := renderConfig(dicomPseudonymKeyEnv, "the-key", true, aud); got != cfgSet {
			t.Errorf("audience %d sees %q", aud, got)
		}
	}
}
