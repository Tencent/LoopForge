package repo

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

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

// normalizeAgentCLIConnections drops entries a CLI could not run, keeps one
// identity per connection, repairs duplicate names and leaves exactly one
// default, the first entry when none claims it.
func normalizeAgentCLIConnections(kind string, list []domain.AgentCLIConnection) []domain.AgentCLIConnection {
	kept := make([]domain.AgentCLIConnection, 0, len(list))
	taken := make(map[string]bool, len(list))
	defaultIndex := -1
	for _, conn := range list {
		if conn.IsEmpty() {
			continue
		}
		// The name is what the user edits. Rows written before connections had
		// an id of their own carry the name as the id, so the id falls back to
		// the name and their saved references keep resolving.
		name := strings.TrimSpace(conn.Name)
		if name == "" {
			name = strings.TrimSpace(conn.ID)
		}
		if name == "" {
			name = defaultConnectionName(conn, len(kept)+1)
		}
		name = uniqueConnectionName(name, taken)
		conn.Name = name
		conn.Aliases = cleanAliases(conn.Aliases, name)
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

// cleanAliases drops blanks, duplicates and any alias equal to the name the
// connection carries now, which a rename already recorded in Name.
func cleanAliases(aliases []string, name string) []string {
	if len(aliases) == 0 {
		return nil
	}
	out := make([]string, 0, len(aliases))
	seen := map[string]bool{strings.TrimSpace(name): true}
	for _, alias := range aliases {
		alias = strings.TrimSpace(alias)
		if alias == "" || seen[alias] {
			continue
		}
		seen[alias] = true
		out = append(out, alias)
	}
	if len(out) > MaxConnectionAliases {
		out = out[len(out)-MaxConnectionAliases:]
	}
	if len(out) == 0 {
		return nil
	}
	return out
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

// MaxConnectionAliases bounds how many former names one connection keeps. A
// name is only worth keeping while a saved record may still carry it, and the
// count stays small because it grows one rename at a time.
const MaxConnectionAliases = 5

// newConnectionID mints the identity a connection keeps for its whole life. The
// name is what the user edits; the id is what stays put while that name changes.
// Both are stored, so a saved record naming the old name still finds the
// connection through Aliases.
func newConnectionID() string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "conn-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return "conn-" + hex.EncodeToString(raw[:])
}

// rememberAlias returns the alias list a rename leaves behind: the names this
// connection answered to before, oldest first, without the one it carries now.
func rememberAlias(old domain.AgentCLIConnection, name string) []string {
	out := make([]string, 0, len(old.Aliases)+2)
	// The id already answers to itself, so recording it would be noise.
	seen := map[string]bool{strings.TrimSpace(name): true, strings.TrimSpace(old.ID): true}
	for _, previous := range append(append([]string{}, old.Aliases...), old.Name, old.ID) {
		previous = strings.TrimSpace(previous)
		if previous == "" || seen[previous] {
			continue
		}
		seen[previous] = true
		out = append(out, previous)
	}
	if len(out) > MaxConnectionAliases {
		out = out[len(out)-MaxConnectionAliases:]
	}
	return out
}

// applyAgentCLIConnectionSets replaces the connection list of every kind the
// editor submitted. An entry names the id it was saved under: a known id keeps
// that identity, an entry with no match is appended under a new id, and a stored
// connection left out of the list is deleted.
//
// A rename edits the name only. The old name joins Aliases, so every record that
// saved it keeps resolving and the save no longer walks conversations, tasks and
// machines to rewrite them.
func applyAgentCLIConnectionSets(user *domain.User, sets map[string][]AgentCLIConnectionUpdate) error {
	if len(sets) == 0 {
		return nil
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
	for kind, entries := range sets {
		kind = strings.TrimSpace(kind)
		if !domain.IsAgentCLIKind(kind) {
			return fmt.Errorf("不支持的 CLI：%s", kind)
		}
		if len(entries) > MaxAgentCLIConnections {
			return fmt.Errorf("%s 最多 %d 条连接", kind, MaxAgentCLIConnections)
		}
		stored := make(map[string]domain.AgentCLIConnection, len(conns[kind]))
		// Former names stay reserved: a new connection taking one would capture
		// every record still naming it.
		reservedBy := make(map[string]string, len(conns[kind]))
		for _, conn := range conns[kind] {
			stored[conn.ID] = conn
			for _, previous := range conn.Aliases {
				if previous = strings.TrimSpace(previous); previous != "" {
					if _, ok := reservedBy[previous]; !ok {
						reservedBy[previous] = conn.ID
					}
				}
			}
		}
		listed := make([]domain.AgentCLIConnection, 0, len(entries))
		taken := make(map[string]bool, len(entries))
		for _, entry := range entries {
			oldID := strings.TrimSpace(entry.ID)
			old, known := stored[oldID]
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
				conn.Aliases = append([]string(nil), old.Aliases...)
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
				return fmt.Errorf("%s 不支持协议 %s", kind, conn.Protocol)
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
					return err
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
				return fmt.Errorf("%s 内已有名为「%s」的连接，请换一个名字", kind, name)
			}
			if owner, ok := reservedBy[name]; ok && (!known || owner != old.ID) {
				return fmt.Errorf("%s 内已有名为「%s」的连接，请换一个名字", kind, name)
			}
			// The id survives a rename; only a connection the editor just added
			// needs one. Older rows carry their name as the id, and keeping that
			// value keeps their saved references working.
			switch {
			case !known || old.ID == "":
				conn.ID = newConnectionID()
			default:
				conn.ID = old.ID
			}
			if known && old.Name != name {
				conn.Aliases = rememberAlias(old, name)
			}
			conn.Name = name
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
	return nil
}

// droppedConnection is a connection an editor submission leaves out, i.e. one
// the save turns into a delete.
type droppedConnection struct {
	kind, id, name string
	// aliases are the former names this connection still answered to, which a
	// saved record may name instead of the current one.
	aliases []string
}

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
			out = append(out, droppedConnection{kind: kind, id: conn.ID, name: name, aliases: conn.Aliases})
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
