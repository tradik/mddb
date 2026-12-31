package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"mddb/internal/reference"
	"mddb/internal/stonefacts"
)

// The settings of the dicom module. They are read once at start and checked
// even while the module is off, because an administrator can switch it on
// without a restart.
const (
	dicomPseudonymKeyEnv       = "MDDB_DICOM_PSEUDONYM_KEY" // #nosec G101 -- the variable's name, not a key
	dicomKeepIdentifiersEnv    = "MDDB_DICOM_KEEP_IDENTIFIERS"
	dicomKeepDemographicsEnv   = "MDDB_DICOM_KEEP_DEMOGRAPHICS"
	dicomMcpIdentifiersEnv     = "MDDB_DICOM_MCP_IDENTIFIERS"
	dicomMcpSegmenterEnv       = "MDDB_DICOM_MCP_SEGMENTER"
	dicomKeepDescriptionsEnv   = "MDDB_DICOM_KEEP_DESCRIPTIONS"
	dicomBurnedInEnv           = "MDDB_DICOM_BURNED_IN"
	dicomAllowNoAuthEnv        = "MDDB_DICOM_ALLOW_NO_AUTH"
	dicomMaxUploadBytesEnv     = "MDDB_DICOM_MAX_UPLOAD_BYTES"
	dicomMaxSeriesBytesEnv     = "MDDB_DICOM_MAX_SERIES_BYTES"
	dicomMaxAnalysisBytesEnv   = "MDDB_DICOM_MAX_ANALYSIS_BYTES"
	dicomMaxAttachmentBytesEnv = "MDDB_DICOM_MAX_ATTACHMENT_BYTES"
	dicomEmbedEnv              = "MDDB_DICOM_EMBED"
	dicomDescribeEnv           = "MDDB_DICOM_DESCRIBE"
)

const (
	// dicomMinPseudonymKeyBytes is the shortest key accepted: patient numbers
	// are guessable, so a short key could be found by trying.
	dicomMinPseudonymKeyBytes = 32
	dicomDefaultMaxBytes      = 1 << 30
	dicomDefaultMaxAttachment = 20 << 20
)

// dicomConfig is the parsed configuration of the dicom module.
type dicomConfig struct {
	// PseudonymKey turns a patient ID into a subject ID; nil when not set, and
	// an import then needs the subject ID from its caller.
	PseudonymKey []byte
	// KeepIdentifiers stores name, ID and birth date in the study metadata,
	// KeepDescriptions the free-text descriptions.
	KeepIdentifiers  bool
	KeepDescriptions bool
	// KeepDemographics stores the sex and a five-year age band
	// (dicom_demographics.go).
	KeepDemographics bool
	// McpIdentifiers shows the stored identifiers and demographics to MCP clients too
	// (mcp_identifiers.go).
	McpIdentifiers bool
	// McpSegmenter lets MCP clients send series to the segmentation model and ask for
	// its outlines (mcp_dicom_segmenter_gate.go).
	McpSegmenter bool
	// BurnedIn decides which images an MCP client gets (dicom_burnedin.go).
	BurnedIn dicomBurnedInPolicy
	// AllowNoAuth serves the module on a server without authentication.
	AllowNoAuth bool
	// MaxUploadBytes caps one uploaded file, MaxSeriesBytes the decoded pixels
	// of one series.
	MaxUploadBytes int64
	MaxSeriesBytes int64
	// MaxAnalysisBytes caps the memory of one analysis (dicom_analysis_memory.go).
	MaxAnalysisBytes int64
	// MaxAttachmentBytes caps a file added to a clinical event.
	MaxAttachmentBytes int64
	// Embed lets DICOM documents go to the embedding provider.
	Embed bool
	// Describe lets a signed-in user send images of a series to the describing
	// model (dicom_describe.go).
	Describe bool
	// Segmenter is the segmentation model series can be sent to.
	Segmenter dicomSegmenterConfig
	// StoneModels and ReferenceEntries replace the published tables; nil for those
	// that come with the server (dicom_tables.go).
	StoneModels      []stonefacts.Model
	ReferenceEntries []reference.Entry
}

// String keeps the key out of anything that formats a dicomConfig, or a
// Server that holds one.
func (c dicomConfig) String() string {
	return fmt.Sprintf("dicomConfig{pseudonymKeySet:%t burnedIn:%s allowNoAuth:%t}",
		len(c.PseudonymKey) > 0, c.BurnedIn, c.AllowNoAuth)
}

// GoString does the same for %#v.
func (c dicomConfig) GoString() string { return c.String() }

// defaultDicomConfig is the configuration of a server with no setting.
func defaultDicomConfig() dicomConfig {
	return dicomConfig{
		BurnedIn:           dicomBurnedInFlagged,
		MaxUploadBytes:     dicomDefaultMaxBytes,
		MaxSeriesBytes:     dicomDefaultMaxBytes,
		MaxAnalysisBytes:   dicomDefaultMaxBytes,
		MaxAttachmentBytes: dicomDefaultMaxAttachment,
	}
}

// parseDicomConfig reads the settings through getenv. Every invalid one is
// reported, so an operator fixes them in one go; the key itself is never in
// the message.
func parseDicomConfig(getenv func(string) string) (dicomConfig, error) {
	c := defaultDicomConfig()
	var errs []error
	if key := getenv(dicomPseudonymKeyEnv); key != "" {
		if len(key) < dicomMinPseudonymKeyBytes {
			errs = append(errs, fmt.Errorf("%s must be at least %d bytes long", dicomPseudonymKeyEnv, dicomMinPseudonymKeyBytes))
		}
		c.PseudonymKey = []byte(key)
	}
	if v := getenv(dicomBurnedInEnv); v != "" {
		policy, err := parseDicomBurnedInPolicy(v)
		if err != nil {
			errs = append(errs, err)
		}
		c.BurnedIn = policy
	}
	for name, target := range map[string]*bool{
		dicomKeepIdentifiersEnv: &c.KeepIdentifiers, dicomKeepDescriptionsEnv: &c.KeepDescriptions,
		dicomAllowNoAuthEnv: &c.AllowNoAuth, dicomEmbedEnv: &c.Embed, dicomMcpIdentifiersEnv: &c.McpIdentifiers, dicomMcpSegmenterEnv: &c.McpSegmenter,
		dicomDescribeEnv: &c.Describe, dicomKeepDemographicsEnv: &c.KeepDemographics,
	} {
		errs = append(errs, dicomBoolSetting(name, getenv(name), target))
	}
	for name, target := range map[string]*int64{
		dicomMaxUploadBytesEnv: &c.MaxUploadBytes, dicomMaxSeriesBytesEnv: &c.MaxSeriesBytes,
		dicomMaxAnalysisBytesEnv: &c.MaxAnalysisBytes, dicomMaxAttachmentBytesEnv: &c.MaxAttachmentBytes,
	} {
		errs = append(errs, dicomBytesSetting(name, getenv(name), target))
	}
	errs = append(errs, dicomTableSetting(dicomStoneModelsEnv, getenv(dicomStoneModelsEnv), stonefacts.LoadModels, &c.StoneModels),
		dicomTableSetting(dicomReferenceTableEnv, getenv(dicomReferenceTableEnv), reference.LoadEntries, &c.ReferenceEntries))
	segmenter, err := readDicomSegmenter(getenv)
	c.Segmenter, errs = segmenter, append(errs, err)
	if err := errors.Join(errs...); err != nil {
		return defaultDicomConfig(), err
	}
	return c, nil
}

// dicomBoolSetting refuses anything but true and false: a privacy switch that
// is misspelt must not fall back in silence.
func dicomBoolSetting(name, value string, target *bool) error {
	switch strings.ToLower(value) {
	case "":
	case "true":
		*target = true
	case "false":
		*target = false
	default:
		return fmt.Errorf("%s must be true or false", name)
	}
	return nil
}

func dicomBytesSetting(name, value string, target *int64) error {
	if value == "" {
		return nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 1 {
		return fmt.Errorf("%s must be a positive number of bytes", name)
	}
	*target = n
	return nil
}
