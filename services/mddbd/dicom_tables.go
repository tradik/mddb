package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"mddb/internal/reference"
	"mddb/internal/stonefacts"
)

// The published tables of the module: the models of outcome for a stone and the
// reference values for measurements. An operator can replace each with a file of
// the same form. It is read once at start, and a file that cannot be used stops the
// start: a server that fell back to another table would answer with other numbers
// than the operator chose.

const (
	dicomStoneModelsEnv    = "MDDB_DICOM_STONE_MODELS"
	dicomReferenceTableEnv = "MDDB_DICOM_REFERENCE_TABLE"
)

var (
	shippedStoneModels      = sync.OnceValue(stonefacts.Models)
	shippedReferenceEntries = sync.OnceValue(reference.Entries)
)

func (c *dicomConfig) stoneModels() []stonefacts.Model {
	if c.StoneModels != nil {
		return c.StoneModels
	}
	return shippedStoneModels()
}

func (c *dicomConfig) referenceEntries() []reference.Entry {
	if c.ReferenceEntries != nil {
		return c.ReferenceEntries
	}
	return shippedReferenceEntries()
}

// dicomTableSetting reads the file a setting names; without one target stays as it
// is.
func dicomTableSetting[T any](name, path string, load func(io.Reader) ([]T, error), target *[]T) error {
	if path == "" {
		return nil
	}
	f, err := os.Open(filepath.Clean(path)) // #nosec G304 G703 -- the operator names the file in the configuration
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	table, err := load(f)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	*target = table
	return nil
}
