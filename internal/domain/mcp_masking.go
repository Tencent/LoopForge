package domain

import "regexp"

// MaskedSecretValue replaces stored MCP credentials in API responses. Clients
// send it back unchanged to keep the stored value.
const MaskedSecretValue = "******"

var mcpSecretReference = regexp.MustCompile(`^(?:Bearer )?\$\{secret:[A-Za-z0-9_]+\}$`)

// PublicMCPServer masks literal header and environment values regardless of
// their key names. Standalone secret references and Bearer references are safe
// to show because they contain no literal credential material.
func PublicMCPServer(server MCPServerDefinition) MCPServerDefinition {
	server.URL = StripURLCredentials(server.URL)
	server.Headers = maskMCPValues(server.Headers)
	server.Environment = maskMCPValues(server.Environment)
	return server
}

func PublicMCPServers(servers []MCPServerDefinition) []MCPServerDefinition {
	out := make([]MCPServerDefinition, len(servers))
	for i, server := range servers {
		out[i] = PublicMCPServer(server)
	}
	return out
}

// RestoreMaskedMCPSecrets puts stored values back where an edit echoed the
// mask. A masked value with no stored counterpart is dropped rather than saved.
func RestoreMaskedMCPSecrets(incoming *MCPServerDefinition, existing MCPServerDefinition) {
	incoming.Headers = restoreMaskedValues(incoming.Headers, existing.Headers)
	incoming.Environment = restoreMaskedValues(incoming.Environment, existing.Environment)
}

func maskMCPValues(values map[string]string) map[string]string {
	if len(values) == 0 {
		return values
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		if value != "" && !mcpSecretReference.MatchString(value) {
			value = MaskedSecretValue
		}
		out[key] = value
	}
	return out
}

func restoreMaskedValues(incoming, stored map[string]string) map[string]string {
	for key, value := range incoming {
		if value != MaskedSecretValue {
			continue
		}
		if original, ok := stored[key]; ok {
			incoming[key] = original
		} else {
			delete(incoming, key)
		}
	}
	return incoming
}
