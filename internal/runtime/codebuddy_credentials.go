package runtime

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"agentflow/internal/domain"
)

// BindCodeBuddyCredential applies the selected API key and its issuing site.
// Enterprise deployments need the product endpoint in CLI settings so that
// configuration, model discovery and completions all use the same service.
func BindCodeBuddyCredential(argv []string, env map[string]string, credential CodeBuddyCredential, workspace, configRoot string, docker bool) ([]string, error) {
	environment := strings.TrimSpace(credential.InternetEnvironment)
	baseURL, err := providerBaseURL(credential.BaseURL)
	if err != nil {
		return nil, err
	}
	if domain.CodeBuddyUsesEnterpriseEndpoint(environment) {
		if baseURL == "" {
			return nil, domain.ErrCodeBuddyEnterpriseEndpointRequired
		}
		environment = strings.ToLower(environment)
		argv, err = codeBuddyEndpointArgv(argv, strings.TrimRight(baseURL, "/"), environment, workspace, configRoot, docker)
		if err != nil {
			return nil, err
		}
		baseURL = ""
	}
	env["CODEBUDDY_AUTH_TOKEN"] = ""
	env["CODEBUDDY_API_KEY"] = strings.TrimSpace(credential.APIKey)
	env["CODEBUDDY_INTERNET_ENVIRONMENT"] = environment
	env["CODEBUDDY_BASE_URL"] = baseURL
	return argv, nil
}

func codeBuddyEndpointArgv(argv []string, endpoint, environment, workspace, configRoot string, docker bool) ([]string, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("CodeBuddy 命令为空")
	}
	end := slices.Index(argv, "--")
	if end < 0 {
		end = len(argv)
	}
	var source string
	for i := 1; i < end; i++ {
		if argv[i] == "--settings" && i+1 < end {
			i++
			source = argv[i]
		} else if value, ok := strings.CutPrefix(argv[i], "--settings="); ok {
			source = value
		}
	}
	settings := map[string]json.RawMessage{}
	if source != "" {
		data := []byte(source)
		if !strings.HasPrefix(strings.TrimSpace(source), "{") {
			var err error
			data, err = readCodeBuddySettings(source, workspace, configRoot)
			if err != nil {
				return nil, fmt.Errorf("读取 CodeBuddy CLI 配置: %w", err)
			}
		}
		if err := json.Unmarshal(data, &settings); err != nil || settings == nil {
			return nil, fmt.Errorf("CodeBuddy CLI 配置必须是 JSON 对象")
		}
	}
	// CodeBuddy also reads the network environment from --settings. Keep it
	// authoritative there when an existing Agent config contains another site.
	var settingsEnv map[string]json.RawMessage
	if raw := settings["env"]; raw != nil {
		if err := json.Unmarshal(raw, &settingsEnv); err != nil {
			return nil, fmt.Errorf("CodeBuddy CLI 配置的 env 必须是 JSON 对象")
		}
	}
	if settingsEnv == nil {
		settingsEnv = make(map[string]json.RawMessage)
	}
	// Do not let old settings override the selected key or enterprise endpoint.
	delete(settingsEnv, "CODEBUDDY_API_KEY")
	delete(settingsEnv, "CODEBUDDY_AUTH_TOKEN")
	delete(settingsEnv, "CODEBUDDY_BASE_URL")
	settingsEnv["CODEBUDDY_INTERNET_ENVIRONMENT"], _ = json.Marshal(environment)
	settings["env"], _ = json.Marshal(settingsEnv)
	settings["endpoint"], _ = json.Marshal(endpoint)
	data, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	value := string(data)
	if source != "" {
		// A resumed or parallel command can use different hooks in the same
		// workspace. Workspace reclamation removes these files, and checkpoints
		// exclude the .agentflow control directory.
		const dirName = "codebuddy-settings"
		dir, err := EnsureControlDirectory(workspace, dirName)
		if err != nil {
			return nil, err
		}
		name := fmt.Sprintf("%x.json", sha256.Sum256(data))
		value = filepath.Join(dir, name)
		if err := writeManagedFile(workspace, value, data, 0600); err != nil {
			return nil, err
		}
		if docker {
			value = filepath.ToSlash(filepath.Join("/workspace", ".agentflow", dirName, name))
		}
	}
	bound := dropArgWithValue(argv[:end], "--settings")
	// Put --settings before the existing options and positional prompt.
	bound = slices.Insert(bound, 1, "--settings", value)
	return append(bound, argv[end:]...), nil
}

func readCodeBuddySettings(path, workspace, configRoot string) ([]byte, error) {
	rootPath := workspace
	relative := path
	if filepath.IsAbs(path) {
		var err error
		relative, err = filepath.Rel(workspace, path)
		if (err != nil || !filepath.IsLocal(relative)) && configRoot != "" {
			rootPath = configRoot
			relative, err = filepath.Rel(configRoot, path)
		}
		if err != nil {
			return nil, err
		}
	}
	if !filepath.IsLocal(relative) {
		return nil, fmt.Errorf("配置文件位于执行目录之外")
	}
	// Materialized Agent settings can be a relative symlink into the same
	// workspace. os.Root follows that link without opening outside the root.
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Stat(relative)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("无效的 CodeBuddy CLI 配置文件")
	}
	return root.ReadFile(relative)
}
