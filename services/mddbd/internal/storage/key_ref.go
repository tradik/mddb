package storage

import (
	"crypto/sha256"
	"encoding/hex"
)

// keyRefBytes is how much of the digest KeyRef keeps: 12 hex characters.
const keyRefBytes = 6

// KeyRef names a key in a log line or a status message without repeating it:
// the first 12 hex characters of the SHA-256 of the key. A key can identify a
// person (a DICOM UID, an e-mail address), and logs and status answers reach
// more readers than the collection does. The reference is stable, so messages
// about one key can be matched, and whoever knows a key can compute it.
func KeyRef(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:keyRefBytes])
}
