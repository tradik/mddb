package main

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// #468: docs/AUTHENTICATION.md has a table of the permission every HTTP route
// needs. It is written from httpAccessRules, and this test keeps it so: every
// route the gate knows must sit in exactly one row, with the permission and
// the collection-scope answer its rule gives, and no row may name a route the
// gate does not know. TestEveryHTTPRouteIsClassified already ties
// httpAccessRules to the registered routes, so a new route fails one of the
// two until it has a rule and a row.

// authDocPath is the page that holds the table.
const authDocPath = "../../docs/AUTHENTICATION.md"

// permissionTableHeading starts the section the table rows are read from; the
// section ends at the next heading of the same level.
const permissionTableHeading = "### Permissions per endpoint"

// permissionLabel is what the table's "Permission" column says for a rule.
func permissionLabel(r accessRule) string {
	label := basePermissionLabel(r)
	if get, ok := r.methods["GET"]; ok {
		label += " (GET: " + basePermissionLabel(get) + ")"
	}
	return label
}

func basePermissionLabel(r accessRule) string {
	switch r.class {
	case accessPublic:
		return "none"
	case accessAuthenticated:
		return "authenticated"
	case accessAdmin:
		return "admin"
	case accessHandler:
		return "handler"
	case accessCollection:
	default:
		return "unclassified"
	}
	label := map[PermissionType]string{PermRead: "read", PermWrite: "write", PermAdmin: "admin"}[r.op]
	switch {
	case len(r.fixed) > 0:
		label += " memory"
	case r.all:
		label += " *"
	}
	if r.tenantFiltered {
		label += " (listing)"
	}
	return label
}

// scopeLabel is what the table's "Collection-scoped user" column says: whether
// a user granted the permission on some collections only can call the route.
func scopeLabel(r accessRule) string {
	label := baseScopeLabel(r)
	if get, ok := r.methods["GET"]; ok && baseScopeLabel(get) != label {
		label += " (GET: " + baseScopeLabel(get) + ")"
	}
	return label
}

func baseScopeLabel(r accessRule) string {
	switch r.class {
	case accessPublic, accessAuthenticated:
		return "yes"
	case accessHandler:
		return "per handler"
	case accessCollection:
	default:
		return "no"
	}
	switch {
	case len(r.fixed) > 0:
		return "memory grants"
	case r.all:
		return "no"
	}
	return "its collections"
}

// docPermissionRow is what one table row says about a route.
type docPermissionRow struct{ permission, scope string }

// backtickRoute is a route in a table cell: a backticked path.
var backtickRoute = regexp.MustCompile("`(/[^`\\s]*)`")

// permissionTableRows reads the routes out of the section's tables. A row's
// first cell lists routes in backticks; its second and third cells are the
// permission and scope labels, in backticks.
func permissionTableRows(t *testing.T, doc string) map[string][]docPermissionRow {
	t.Helper()
	start := strings.Index(doc, "\n"+permissionTableHeading+"\n")
	if start < 0 {
		t.Fatalf("%s has no %q section", authDocPath, permissionTableHeading)
	}
	section := doc[start+1+len(permissionTableHeading):]
	if end := strings.Index(section, "\n### "); end >= 0 {
		section = section[:end]
	}
	rows := map[string][]docPermissionRow{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if !strings.HasPrefix(line, "|") || len(cells) < 3 {
			continue
		}
		routes := backtickRoute.FindAllStringSubmatch(cells[0], -1)
		row := docPermissionRow{strings.Trim(strings.TrimSpace(cells[1]), "`"), strings.Trim(strings.TrimSpace(cells[2]), "`")}
		for _, m := range routes {
			rows[m[1]] = append(rows[m[1]], row)
		}
	}
	return rows
}

func TestPermissionTableMatchesAccessRules(t *testing.T) {
	data, err := os.ReadFile(authDocPath)
	if err != nil {
		t.Fatalf("read %s: %v", authDocPath, err)
	}
	rows := permissionTableRows(t, string(data))
	patterns := make([]string, 0, len(httpAccessRules))
	for p := range httpAccessRules {
		patterns = append(patterns, p)
	}
	sort.Strings(patterns)
	for _, p := range patterns {
		got := rows[p]
		want := docPermissionRow{permissionLabel(httpAccessRules[p]), scopeLabel(httpAccessRules[p])}
		switch {
		case len(got) == 0:
			t.Errorf("%s: no row for `%s`; add it with permission `%s`, scope `%s`", authDocPath, p, want.permission, want.scope)
		case len(got) > 1:
			t.Errorf("%s: `%s` is in %d rows; keep one", authDocPath, p, len(got))
		case got[0] != want:
			t.Errorf("%s: `%s` says %+v, its rule gives %+v", authDocPath, p, got[0], want)
		}
	}
	for p := range rows {
		if _, ok := httpAccessRules[p]; !ok {
			t.Errorf("%s: the permission table names `%s`, which httpAccessRules does not have", authDocPath, p)
		}
	}
}

// The labels cover every shape of rule the tables use, so a new shape shows
// up as an unexpected label here rather than as a confusing doc failure.
func TestPermissionLabels(t *testing.T) {
	cases := []struct {
		rule              accessRule
		permission, scope string
	}{
		{rulePublic, "none", "yes"},
		{ruleAuthenticated, "authenticated", "yes"},
		{ruleAdmin, "admin", "no"},
		{ruleHandler, "handler", "per handler"},
		{ruleRead, "read", "its collections"},
		{ruleWrite, "write", "its collections"},
		{ruleListing, "read (listing)", "its collections"},
		{ruleAllRead, "read *", "no"},
		{ruleAllWrite, "write *", "no"},
		{ruleAllListing, "read * (listing)", "no"},
		{ruleReadWrite, "write (GET: read)", "its collections"},
		{memoryRule(PermRead), "read memory", "memory grants"},
		{httpAccessRules["/v1/webhooks"], "write (GET: admin)", "its collections (GET: no)"},
		{accessRule{}, "unclassified", "no"},
	}
	for _, tc := range cases {
		if got := permissionLabel(tc.rule); got != tc.permission {
			t.Errorf("permissionLabel(%+v) = %q, want %q", tc.rule, got, tc.permission)
		}
		if got := scopeLabel(tc.rule); got != tc.scope {
			t.Errorf("scopeLabel(%+v) = %q, want %q", tc.rule, got, tc.scope)
		}
	}
}
