package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"agentflow/internal/domain"
)

const codeBuddyEnterpriseModelLimit = 100

type codeBuddyEnterpriseCatalogUnavailable struct{ error }

var errCodeBuddyEnterpriseCatalogNotFound = errors.New("CodeBuddy 企业配置接口返回 HTTP 404")

// CodeBuddy loads the enterprise catalog from its product configuration.
// The CLI's --help output also includes fallback models on a failed fetch,
// so it cannot tell us which models the enterprise actually published.
func discoverEnterpriseCodeBuddyModels(ctx context.Context, apiKey, baseURL string) ([]assistantDiscoveredModel, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return nil, domain.ErrCodeBuddyEnterpriseEndpointRequired
	}
	if !domain.ValidCLIBaseURL(baseURL) {
		return nil, errors.New(errInvalidCLIBaseURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/v3/config", nil)
	if err != nil {
		return nil, errors.New(errInvalidCLIBaseURL)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("X-Api-Key", apiKey)
	client := *http.DefaultClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return nil, codeBuddyEnterpriseCatalogUnavailable{errors.New("无法连接 CodeBuddy 企业服务")}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound {
			return nil, errCodeBuddyEnterpriseCatalogNotFound
		}
		err := fmt.Errorf("CodeBuddy 企业配置接口返回 HTTP %d", resp.StatusCode)
		if resp.StatusCode >= 500 && resp.StatusCode < 600 {
			return nil, codeBuddyEnterpriseCatalogUnavailable{err}
		}
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, codeBuddyEnterpriseCatalogUnavailable{errors.New("无法读取 CodeBuddy 企业模型目录")}
	}
	var payload struct {
		Data struct {
			Models []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"models"`
			Agents []struct {
				Name   string   `json:"name"`
				Models []string `json:"models"`
			} `json:"agents"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, errors.New("CodeBuddy 企业服务返回了无效的模型配置")
	}
	names := make(map[string]string, len(payload.Data.Models))
	ids := make([]string, 0, len(payload.Data.Models))
	for _, model := range payload.Data.Models {
		id := strings.TrimSpace(model.ID)
		ids = append(ids, id)
		names[id] = strings.TrimSpace(model.Name)
	}
	// When the service publishes a CLI Agent list, it controls which
	// product models are available to CodeBuddy Code and their order.
	for _, agent := range payload.Data.Agents {
		if agent.Name == "cli" && len(agent.Models) > 0 {
			ids = agent.Models
			break
		}
	}
	var models []assistantDiscoveredModel
	seen := make(map[string]bool)
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if codeBuddyIsDefaultModel(id) || !assistantValidEngineModel(id) || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, assistantDiscoveredModel{ID: id, Name: names[id]})
		if len(models) == codeBuddyEnterpriseModelLimit {
			break
		}
	}
	return models, nil
}
