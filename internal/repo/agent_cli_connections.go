package repo

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"agentflow/internal/domain"
)

// MaxAgentCLIConnections bounds one CLI's connection list.
const MaxAgentCLIConnections = 10

// user_configs.agent_cli_credentials keeps one entry per agent CLI. An entry
// now also carries a connections list: one connection is a service address with
// its own key, protocol and model catalog, which the UI calls a provider.
//
// The top-level credential fields mirror the default connection so a build that
// only knows domain.AgentCLICredential still reads a working credential. That
// keeps a rollback to the previous image safe: it sees the key it expected and
// ignores the unknown list next to it.
type storedAgentCLICredentials struct {
	domain.AgentCLICredential
	Connections []domain.AgentCLIConnection `json:"connections,omitempty"`
}

// decodeAgentCLIConnections reads every storage shape this column has used: the
// current one (credential fields plus a connections list), a bare per-kind
// list, and the original single credential object.
func decodeAgentCLIConnections(raw string) map[string][]domain.AgentCLIConnection {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var byKind map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &byKind) != nil {
		return nil
	}
	out := make(map[string][]domain.AgentCLIConnection, len(byKind))
	for kind, body := range byKind {
		var list []domain.AgentCLIConnection
		if strings.HasPrefix(strings.TrimSpace(string(body)), "[") {
			if json.Unmarshal(body, &list) != nil {
				continue
			}
		} else {
			var stored storedAgentCLICredentials
			if json.Unmarshal(body, &stored) != nil {
				continue
			}
			list = stored.Connections
			if len(list) == 0 {
				list = []domain.AgentCLIConnection{{Default: true}}
				list[0].SetCredential(stored.AgentCLICredential)
			}
		}
		if list = normalizeAgentCLIConnections(kind, list); len(list) == 0 {
			continue
		}
		out[kind] = list
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// normalizeAgentCLIConnections drops entries a CLI could not run, makes the
// name the identity, repairs duplicate names and leaves exactly one default,
// the first entry when none claims it.
func normalizeAgentCLIConnections(kind string, list []domain.AgentCLIConnection) []domain.AgentCLIConnection {
	kept := make([]domain.AgentCLIConnection, 0, len(list))
	taken := make(map[string]bool, len(list))
	defaultIndex := -1
	for _, conn := range list {
		if conn.IsEmpty() {
			continue
		}
		// The name is the identity new connections are saved under. Rows written
		// before that rule keep their stored id, so the machines pointing at
		// them keep resolving until the editor saves them again.
		name := strings.TrimSpace(conn.Name)
		if name == "" {
			name = strings.TrimSpace(conn.ID)
		}
		if name == "" {
			name = defaultConnectionName(conn, len(kept)+1)
		}
		name = uniqueConnectionName(name, taken)
		conn.Name = name
		if strings.TrimSpace(conn.ID) == "" {
			conn.ID = name
		}
		taken[name] = true
		if conn.Default && defaultIndex < 0 {
			defaultIndex = len(kept)
		}
		kept = append(kept, conn)
	}
	for i := range kept {
		kept[i].Default = i == defaultIndex || (defaultIndex < 0 && i == 0)
	}
	return kept
}

// uniqueConnectionName keeps a name free by suffixing a counter. It only runs
// when reading a stored list, where duplicates can predate the name-as-identity
// rule; a save rejects duplicates instead.
func uniqueConnectionName(name string, taken map[string]bool) string {
	if !taken[name] {
		return name
	}
	for n := 2; ; n++ {
		candidate := name + " (" + strconv.Itoa(n) + ")"
		if !taken[candidate] {
			return candidate
		}
	}
}

// defaultAgentCLIConnection returns the connection a CLI runs when the caller
// did not pick one.
func defaultAgentCLIConnection(list []domain.AgentCLIConnection) (domain.AgentCLIConnection, bool) {
	for _, conn := range list {
		if conn.Default {
			return conn, true
		}
	}
	if len(list) > 0 {
		return list[0], true
	}
	return domain.AgentCLIConnection{}, false
}

// connectionRename records an identity change. The name is the identity, so a
// rename has to move every stored reference with it; the caller rewrites the
// machines that pointed at the old name.
type connectionRename struct{ kind, from, to string }

// applyAgentCLIConnectionSets replaces the connection list of every kind the
// editor submitted. Entries are matched by the stored name: an existing entry
// keeps its stored key unless the editor sends a new one, an entry with no
// stored match is appended, and a stored connection left out of the list is
// deleted. Renaming an entry changes its identity, so the rename is returned
// for the caller to follow.
func applyAgentCLIConnectionSets(user *domain.User, sets map[string][]AgentCLIConnectionUpdate) ([]connectionRename, error) {
	if len(sets) == 0 {
		return nil, nil
	}
	conns := user.AgentCLIConnections
	if conns == nil {
		conns = connectionsFromCredentials(user.AgentCLICredentials)
		if conns == nil {
			conns = map[string][]domain.AgentCLIConnection{}
		}
	} else {
		copied := make(map[string][]domain.AgentCLIConnection, len(conns))
		for kind, list := range conns {
			copied[kind] = append([]domain.AgentCLIConnection(nil), list...)
		}
		conns = copied
	}
	var renames []connectionRename
	for kind, entries := range sets {
		kind = strings.TrimSpace(kind)
		if !domain.IsAgentCLIKind(kind) {
			return nil, fmt.Errorf("不支持的 CLI：%s", kind)
		}
		if len(entries) > MaxAgentCLIConnections {
			return nil, fmt.Errorf("%s 最多 %d 条连接", kind, MaxAgentCLIConnections)
		}
		stored := make(map[string]domain.AgentCLIConnection, len(conns[kind]))
		for _, conn := range conns[kind] {
			stored[conn.ID] = conn
		}
		listed := make([]domain.AgentCLIConnection, 0, len(entries))
		taken := make(map[string]bool, len(entries))
		for _, entry := range entries {
			oldName := strings.TrimSpace(entry.ID)
			old, known := stored[oldName]
			name := strings.TrimSpace(entry.Name)
			if name == "" && known {
				name = old.Name
			}
			conn := domain.AgentCLIConnection{Name: name, Default: entry.Default}
			if known {
				conn.APIKey = old.APIKey
				conn.BaseURL = old.BaseURL
				conn.Protocol = old.Protocol
				conn.Models = old.Models
				conn.ModelsCustomized = old.ModelsCustomized
			}
			if entry.BaseURL != nil {
				conn.BaseURL = strings.TrimSpace(*entry.BaseURL)
			}
			if entry.Protocol != nil {
				conn.Protocol = strings.TrimSpace(*entry.Protocol)
			}
			if entry.APIKeyClear {
				conn.APIKey = ""
			} else if value := strings.TrimSpace(entry.APIKey); value != "" {
				conn.APIKey = value
			}
			if conn.Protocol != "" && domain.NormalizeAgentCLIProtocol(kind, conn.Protocol) != conn.Protocol {
				return nil, fmt.Errorf("%s 不支持协议 %s", kind, conn.Protocol)
			}
			// Cursor's catalog belongs to the key's plan: a new key starts with
			// its own list unless the editor also sends a catalog.
			if kind == "cursor" && known && conn.APIKey != old.APIKey && entry.Models == nil {
				conn.Models = nil
				conn.ModelsCustomized = false
			}
			if entry.Models != nil {
				models, err := normalizeCLIModels(*entry.Models)
				if err != nil {
					return nil, err
				}
				conn.Models = models
				conn.ModelsCustomized = kind == "cursor" && len(models) != 0
			}
			if conn.IsEmpty() {
				continue
			}
			if name == "" {
				name = defaultConnectionName(conn, len(listed)+1)
			}
			if taken[name] {
				return nil, fmt.Errorf("%s 内已有名为「%s」的连接，请换一个名字", kind, name)
			}
			// Saving under a name makes the name the identity, so a machine that
			// still holds the old id has to follow.
			if known && old.ID != name {
				renames = append(renames, connectionRename{kind: kind, from: old.ID, to: name})
			}
			conn.Name = name
			conn.ID = name
			taken[name] = true
			listed = append(listed, conn)
		}
		if listed = normalizeAgentCLIConnections(kind, listed); len(listed) == 0 {
			delete(conns, kind)
			continue
		}
		conns[kind] = listed
	}
	if len(conns) == 0 {
		conns = nil
	}
	user.AgentCLIConnections = conns
	user.AgentCLICredentials = DefaultAgentCLICredentials(conns)
	return renames, nil
}

// droppedConnection is a connection an editor submission leaves out, i.e. one
// the save turns into a delete.
type droppedConnection struct{ kind, id, name string }

// droppedConnections lists what a submission deletes, so the caller can refuse
// a delete a machine still depends on.
func droppedConnections(before, after map[string][]domain.AgentCLIConnection) []droppedConnection {
	var out []droppedConnection
	for kind, list := range before {
		kept := make(map[string]bool, len(after[kind]))
		for _, conn := range after[kind] {
			kept[conn.ID] = true
		}
		for _, conn := range list {
			if conn.ID == "" || kept[conn.ID] {
				continue
			}
			name := conn.Name
			if name == "" {
				name = conn.ID
			}
			out = append(out, droppedConnection{kind: kind, id: conn.ID, name: name})
		}
	}
	return out
}

// defaultConnectionName names a connection the editor left unnamed: the address
// host when there is one, otherwise the CLI plus its position.
func defaultConnectionName(conn domain.AgentCLIConnection, position int) string {
	if parsed, err := url.Parse(strings.TrimSpace(conn.BaseURL)); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return "连接 " + strconv.Itoa(position)
}

// defaultConnectionIndex returns the position of the connection a CLI runs
// when the caller did not pick one, or -1 for an empty list.
func defaultConnectionIndex(list []domain.AgentCLIConnection) int {
	for i, conn := range list {
		if conn.Default {
			return i
		}
	}
	if len(list) > 0 {
		return 0
	}
	return -1
}

// DefaultAgentCLICredentials mirrors each kind's default connection into the
// single-credential map that existing callers read.
func DefaultAgentCLICredentials(conns map[string][]domain.AgentCLIConnection) map[string]domain.AgentCLICredential {
	if len(conns) == 0 {
		return nil
	}
	out := make(map[string]domain.AgentCLICredential, len(conns))
	for kind, list := range conns {
		if conn, ok := defaultAgentCLIConnection(list); ok {
			out[kind] = conn.Credential()
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// connectionsFromCredentials turns the legacy per-kind credential map into one
// connection per kind, which is what a User built outside the repo carries.
func connectionsFromCredentials(creds map[string]domain.AgentCLICredential) map[string][]domain.AgentCLIConnection {
	if len(creds) == 0 {
		return nil
	}
	out := make(map[string][]domain.AgentCLIConnection, len(creds))
	for kind, cred := range creds {
		conn := domain.AgentCLIConnection{Default: true}
		conn.SetCredential(cred)
		out[kind] = []domain.AgentCLIConnection{conn}
	}
	return out
}

// encodeAgentCLIConnections writes the column in the current shape, falling
// back to the legacy map when the caller never loaded connections.
func encodeAgentCLIConnections(conns map[string][]domain.AgentCLIConnection, legacy map[string]domain.AgentCLICredential) any {
	if len(conns) == 0 {
		conns = connectionsFromCredentials(legacy)
	}
	stored := make(map[string]storedAgentCLICredentials, len(conns))
	for kind, list := range conns {
		list = normalizeAgentCLIConnections(kind, list)
		if len(list) == 0 {
			continue
		}
		def, ok := defaultAgentCLIConnection(list)
		if !ok {
			continue
		}
		stored[kind] = storedAgentCLICredentials{
			AgentCLICredential: def.Credential(),
			Connections:        list,
		}
	}
	if len(stored) == 0 {
		return nil
	}
	raw, err := json.Marshal(stored)
	if err != nil || string(raw) == "{}" || string(raw) == "null" {
		return nil
	}
	return string(raw)
}
