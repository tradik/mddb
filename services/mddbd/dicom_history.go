package main

import (
	"slices"

	"mddb/internal/binlog"

	bolt "go.etcd.io/bbolt"
)

// Every version of a document stays in its history. An import on a server
// that keeps no identifiers, demographics or descriptions, replaces a document that has
// them; this removes the earlier versions, which would still have them.

// withheldMeta are the metadata keys the settings of the server leave out.
func (im *dicomImport) withheldMeta() []string {
	var keys []string
	if !im.s.Dicom.KeepIdentifiers {
		keys = append(keys, dicomMetaPatientName, dicomMetaPatientID, dicomMetaPatientBirthDate)
	}
	if !im.s.Dicom.KeepDemographics {
		keys = append(keys, dicomDemographicKeys...)
	}
	if !im.s.Dicom.KeepDescriptions {
		keys = append(keys, dicomMetaDescription)
	}
	return keys
}

// dropWithheldHistory deletes the history of a document this import has just
// written when any version in it holds withheld metadata. The new version
// stays, if it is part of the history. The whole history is looked at every
// time, so what a failed import left is removed by the next.
func (im *dicomImport) dropWithheldHistory(docID string, saved bool) error {
	withheld, found := im.withheldMeta(), false
	if err := im.s.DBViewC(im.req.collection, func(tx *bolt.Tx) error {
		history := tx.Bucket([]byte("rev"))
		found = slices.ContainsFunc(revisionKeys(history, im.req.collection, docID), func(key []byte) bool {
			// One that cannot be read tells nobody anything.
			doc, err := loadDoc(history.Get(key))
			return err == nil && slices.ContainsFunc(withheld, func(k string) bool { return len(doc.Meta[k]) > 0 })
		})
		return nil
	}); err != nil || !found {
		return err
	}
	keep := 0
	if saved {
		keep = 1
	}
	return im.s.updateLogged(im.req.collection, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		return dropOldestRevisions(tx.Bucket([]byte("rev")), bo, im.req.collection, docID, keep)
	})
}
