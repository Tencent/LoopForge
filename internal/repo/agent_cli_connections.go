package repo

import (
	"encoding/json"
	"strconv"
	"strings"

	"agentflow/internal/domain"
)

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

// normalizeAgentCLIConnections drops entries a CLI could not run, fills missing
// ids and leaves exactly one default, the first entry when none claims it.
func normalizeAgentCLIConnections(kind string, list []domain.AgentCLIConnection) []domain.AgentCLIConnection {
	kept := make([]domain.AgentCLIConnection, 0, len(list))
	seen := make(map[string]bool, len(list))
	defaultIndex := -1
	for _, conn := range list {
		if conn.IsEmpty() {
			continue
		}
		conn.ID = strings.TrimSpace(conn.ID)
		if conn.ID == "" || seen[conn.ID] {
			conn.ID = nextConnectionID(kind, seen)
		}
		seen[conn.ID] = true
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

// nextConnectionID returns kind-1, kind-2 ... skipping ids already taken.
func nextConnectionID(kind string, taken map[string]bool) string {
	for n := len(taken) + 1; ; n++ {
		id := kind + "-" + strconv.Itoa(n)
		if !taken[id] {
			return id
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
