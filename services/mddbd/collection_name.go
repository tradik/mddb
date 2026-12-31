package main

import (
	"errors"
	"fmt"
	"strings"
)

// Names no collection may have, because a request that uses them means
// something else: "*" is every collection, "role:<role>" the collections that
// hold a code role. A collection with such a name would be checked as one thing
// and used as another (R-08).

var errCollectionName = errors.New("reserved collection name")

// isRoleTarget reports a "role:<role>" selector.
func isRoleTarget(name string) bool { return strings.HasPrefix(name, rolePrefix) }

// checkNewCollection refuses a reserved name. Every path that can bring a
// collection into being calls it: writes of documents (single and batch, which
// every surface, import and restored revision goes through), collection
// settings, bulk jobs and alias targets; pack names have a pattern of their
// own. A collection that has such a name already, from an earlier version or a
// restored backup, is open to administrators only (AuthManager.CheckPermission)
// and can be read and deleted, not added to.
func checkNewCollection(name string) error {
	if name == "*" || isRoleTarget(name) {
		return fmt.Errorf("%w: %q: a collection cannot be named \"*\" or start with %q", errCollectionName, name, rolePrefix)
	}
	return nil
}
