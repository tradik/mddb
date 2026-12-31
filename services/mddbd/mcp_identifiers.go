package main

import (
	"context"
	"errors"
	"slices"
	"strings"

	json "mddb/internal/jsonx"

	bolt "go.etcd.io/bbolt"
)

// Who a patient is, kept from MCP clients. MDDB_DICOM_KEEP_IDENTIFIERS stores
// the name, the ID and the birth date in a study's metadata, for the people
// who may read the collection. An MCP client is usually a model outside the
// server, so what it gets has none of them unless MDDB_DICOM_MCP_IDENTIFIERS
// says so.
//
// Every tool answers through mcpCallTool and every resource through
// readResource, so the rules sit there: a call may not ask by one of the
// keys (mcp_identifiers_query.go), no answer shows one, no write changes one
// (mcp_identifiers_write.go), and what is sent to an address a client chose has
// none (mcp_identifiers_outbound.go). The rules hold for documents of a dicom
// kind, which no write can take from them (dicom_owned.go).

// dicomIdentifierKeys are the metadata keys that say who a patient is.
var dicomIdentifierKeys = []string{dicomMetaPatientName, dicomMetaPatientID, dicomMetaPatientBirthDate}

var (
	errMCPIdentifierQuery = errors.New("this call names patientName, patientId or patientBirthDate, which are withheld " +
		"from MCP clients in a collection with DICOM documents; set " + dicomMcpIdentifiersEnv + "=true to allow it")
	errMCPIdentifierAnswer = errors.New("the answer is withheld: it holds patient identifiers that could not be taken out; set " +
		dicomMcpIdentifiersEnv + "=true to show them to MCP clients")
)

// identifierGuard applies the rules to one call. A nil guard, for a server
// that allows the identifiers or a client without one, changes nothing.
type identifierGuard struct {
	server *Server
	// collections the call names, aliases resolved; none means any.
	collections []string
}

// identifierGuard returns the guard of a tool call. A custom tool has none: it
// runs a built-in tool through the same door, with its own arguments added.
func (s *MCPToolServer) identifierGuard(name string, args map[string]any) *identifierGuard {
	_, builtin := mcpToolGroup[name]
	if !builtin && slices.ContainsFunc(s.customTools, func(ct MCPCustomToolConfig) bool { return ct.Name == name }) {
		return nil
	}
	return s.collectionsGuard(collectionsFromArgs(args))
}

// collectionsGuard returns the guard of a call on the collections it names.
func (s *MCPToolServer) collectionsGuard(names []string) *identifierGuard {
	dc, ok := s.client.(*DirectClient)
	if !ok || dc.server == nil || dc.server.Dicom.McpIdentifiers {
		return nil
	}
	return &identifierGuard{server: dc.server, collections: names}
}

// holdsDicom reports whether a collection of the call has a DICOM document. A
// store that cannot be read counts as one that does.
func (g *identifierGuard) holdsDicom() bool {
	names := g.server.expandTargets(g.collections)
	if len(g.collections) == 0 {
		live, err := g.server.liveCollectionNames()
		if err != nil {
			return true
		}
		for name := range live {
			names = append(names, name)
		}
	}
	return slices.ContainsFunc(names, func(name string) bool { return g.server.hasDicomDocs(g.server.Aliases.Resolve(name)) })
}

// hasDicomDocs looks for a document of a dicom kind in the metadata index.
func (s *Server) hasDicomDocs(collection string) bool {
	found := false
	err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		found = indexHoldsDicom(tx.Bucket(s.BucketNames.IdxMeta), collection)
		return nil
	})
	return found || err != nil
}

// answer is a tool's answer without the identifiers. One that names none is
// passed on as it is, byte for byte.
func (g *identifierGuard) answer(text string, err error) (string, error) {
	if g == nil {
		return text, err
	}
	if err != nil {
		// A refusal by a collection's schema quotes the stored value.
		if namesIdentifier(err.Error()) && g.holdsDicom() {
			return "", errMCPIdentifierAnswer
		}
		return text, err
	}
	if !slices.ContainsFunc(dicomIdentifierKeys, func(key string) bool { return strings.Contains(text, `"`+key+`"`) }) {
		return text, nil
	}
	said, value, ok := splitToolAnswer(text)
	if !ok {
		if g.holdsDicom() {
			return "", errMCPIdentifierAnswer
		}
		return text, nil
	}
	if !g.strip(value) {
		return text, nil
	}
	encode := json.Marshal
	if strings.Contains(text[len(said):], "\n ") {
		encode = func(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }
	}
	clean, err := encode(value) // decoded from JSON: it encodes
	return said + string(clean), err
}

// strip takes the identifiers out of every object of a decoded answer and
// reports whether there were any.
func (g *identifierGuard) strip(value any) bool {
	changed := false
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			changed = g.strip(item) || changed
		}
	case map[string]any:
		if hasIdentifier(v) && g.ofDicom(v) {
			changed = stripIdentifiers(v)
		}
		for _, item := range v {
			changed = g.strip(item) || changed
		}
	}
	return changed
}

// hasIdentifier reports whether a decoded object has one of the keys.
func hasIdentifier(object map[string]any) bool {
	return slices.ContainsFunc(dicomIdentifierKeys, func(key string) bool { _, held := object[key]; return held })
}

// ofDicom reports whether an object that holds an identifier is the metadata
// of a DICOM document: its kind says so. Without a kind, as in a selection of
// fields, the collection decides.
func (g *identifierGuard) ofDicom(meta map[string]any) bool {
	kind, stated := meta[metaKind]
	if !stated {
		return g.holdsDicom()
	}
	return slices.ContainsFunc(namesIn(kind), func(k string) bool { return slices.Contains(dicomKinds, k) })
}

// splitToolAnswer separates the sentence some tools put before their JSON
// ("Document updated:") from the JSON, decoded with its numbers as written.
func splitToolAnswer(text string) (said string, value any, ok bool) {
	start := 0
	if !strings.HasPrefix(text, "{") && !strings.HasPrefix(text, "[") {
		start = strings.IndexByte(text, '\n') + 1
	}
	decoder := json.NewDecoder(strings.NewReader(text[start:]))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil || decoder.More() {
		return "", nil, false
	}
	return text[:start], value, true
}

// withoutIdentifiers runs a tool under the rules.
func (s *MCPToolServer) withoutIdentifiers(ctx context.Context, name string, args map[string]any) (string, error) {
	guard := s.identifierGuard(name, args)
	if err := guard.checkQuery(args); err != nil {
		return "", err
	}
	return guard.answer(s.dispatchTool(guard.lockIdentity(ctx), name, args))
}
