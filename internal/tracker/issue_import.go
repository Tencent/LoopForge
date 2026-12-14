package tracker

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"

	"agentflow/internal/domain"
)

var (
	trackerNumber          = regexp.MustCompile("^[1-9][0-9]{0,18}$")
	ErrTrackerUnconfigured = errors.New("tracker connection is not configured for this project")
	ErrTrackerConfig       = errors.New("tracker invalid connection configuration")
	ErrTrackerQuery        = errors.New("tracker invalid key, selection or page")
	ErrTrackerAuth         = errors.New("tracker access denied")
	ErrTrackerThrottle     = errors.New("tracker rate limit exceeded")
	ErrTrackerAccess       = errors.New("tracker request failed")
	ErrTrackerChanged      = errors.New("tracker issue changed or no longer available")
	// Backward-compatible error identities for existing Jira integrations.
	ErrJiraUnconfigured = ErrTrackerUnconfigured
	ErrJiraConfig       = ErrTrackerConfig
	ErrJiraQuery        = ErrTrackerQuery
	ErrJiraAuth         = ErrTrackerAuth
	ErrJiraThrottle     = ErrTrackerThrottle
	ErrJiraAccess       = ErrTrackerAccess
	ErrJiraChanged      = ErrTrackerChanged
)

// Read server-managed bindings for each preview and submission. Removing a
// mapping or revoking write permission does not require restarting the API.
func trackerBinding[T any](env, projectID string) (T, error) {
	var empty T
	path := os.Getenv(env)
	if path == "" {
		return empty, ErrTrackerUnconfigured
	}
	file, err := os.Open(path)
	if err != nil {
		return empty, ErrTrackerConfig
	}
	defer file.Close()
	var bindings map[string]T
	b, err := io.ReadAll(io.LimitReader(file, 1<<20+1))
	if err != nil || len(b) > 1<<20 || json.Unmarshal(b, &bindings) != nil {
		return empty, ErrTrackerConfig
	}
	binding, ok := bindings[projectID]
	if !ok || projectID == "" {
		return empty, ErrTrackerUnconfigured
	}
	return binding, nil
}

func validTrackerURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" &&
		(u.Scheme == "https" || u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())
}

// Existing callers may continue to use the Jira-specific names.
type JiraSelection = TrackerSelection
type JiraItem = TrackerItem
type JiraPage = TrackerPage

type TrackerSelection struct {
	Key      string `json:"key"`
	Revision string `json:"revision"`
}
type TrackerItem struct {
	JiraSelection
	Title   string       `json:"title"`
	Status  string       `json:"status"`
	Updated string       `json:"updated"`
	URL     string       `json:"url"`
	Issue   domain.Issue `json:"-"`
}
type TrackerPage struct {
	Items      []TrackerItem `json:"items"`
	Next       string        `json:"next,omitempty"`
	ProjectKey string        `json:"projectKey"`
}

func trackerDigest(parts ...string) string {
	data, _ := json.Marshal(parts)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// ResolveSelection refetches items by key and compares remote versions.
// Import never trusts a title, URL or body from the browser.
func ResolveSelection(ctx context.Context, conn ImportConnector, selected []TrackerSelection) ([]domain.Issue, error) {
	if len(selected) == 0 || len(selected) > 25 {
		return nil, ErrTrackerQuery
	}
	keys := make([]string, 0, len(selected))
	want := map[string]string{}
	for _, s := range selected {
		if s.Revision == "" || want[s.Key] != "" {
			return nil, ErrTrackerQuery
		}
		want[s.Key] = s.Revision
		keys = append(keys, s.Key)
	}
	page, err := conn.Search(ctx, keys, "")
	if err != nil {
		return nil, err
	}
	var issues []domain.Issue
	for _, item := range page.Items {
		if expected, ok := want[item.Key]; !ok || expected != item.Revision {
			return nil, ErrTrackerChanged
		}
		delete(want, item.Key)
		issues = append(issues, item.Issue)
	}
	if len(want) != 0 {
		return nil, ErrTrackerChanged
	}
	return issues, nil
}
