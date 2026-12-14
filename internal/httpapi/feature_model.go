package httpapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"agentflow/internal/domain"
)

// A bare concrete ID is the legacy CodeBuddy format. Only an omitted model
// or unqualified "default" can select another CLI based on credentials.
func normalizeFeatureModel(requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return assistantDefaultModel, nil
	}
	engine, model := assistantModelEngine(requested)
	if !assistantValidEngineModel(model) {
		return "", errFeatureModel
	}
	if engine == assistantEngineCodeBuddy && !assistantModelHasEnginePrefix(requested) {
		return model, nil
	}
	return engine + ":" + model, nil
}

var (
	errFeatureModel       = errors.New("请选择有效的 CLI 模型")
	errFeatureCredentials = errors.New("请先在个人配置中配置至少一个 CLI 的凭据")
)

func assistantModelUnspecified(model string) bool {
	model = strings.TrimSpace(model)
	return model == "" || model == assistantDefaultModel
}

func personalDefaultModel(user domain.User) string {
	engine := user.AssistantDefaults.Executor
	if engine != "" {
		if key, _ := assistantEngineCredential(user, engine); key != "" {
			return featureDefaultModel(user, engine)
		}
	}
	return ""
}

func resolveFeatureModel(user domain.User, requested string) (string, error) {
	model, err := normalizeFeatureModel(requested)
	if err != nil {
		return "", err
	}
	if model == assistantDefaultModel {
		if preferred := personalDefaultModel(user); preferred != "" {
			return preferred, nil
		}
		for _, option := range assistantEngineOptions(user, false) {
			if !option.Configured {
				continue
			}
			if model := featureDefaultModel(user, option.ID); model != "" {
				return model, nil
			}
		}
		return "", errFeatureCredentials
	}
	engine, id := assistantModelEngine(model)
	if key, _ := assistantEngineCredential(user, engine); key == "" {
		return "", errors.New(assistantEngineMissingKey(engine))
	}
	if id == assistantDefaultModel || engine == assistantEngineCodeBuddy && codeBuddyIsDefaultModel(id) {
		if model := featureDefaultModel(user, engine); model != "" {
			return model, nil
		}
		return "", fmt.Errorf("%s 需要先选择一个模型：请在个人配置中填写模型后再使用", assistantEngineLabel(engine))
	}
	return model, nil
}

// personalCLIModel is the first model the user's CLI picker lists when none
// is chosen: the saved models, the built-in catalog of an official endpoint
// (such as Kimi without a Base URL), or the models a custom gateway reports.
// The picker presents it as the default, so features and inherited LOOP roles
// use the same model rather than none.
func personalCLIModel(user domain.User, engine string) string {
	if models := assistantSavedModels(user, engine); len(models) > 0 {
		return models[0].ID
	}
	key, _ := assistantEngineCredential(user, engine)
	if key == "" {
		return ""
	}
	var models []assistantDiscoveredModel
	if assistantUsesBuiltinModels(user, engine) {
		models = assistantEngineBuiltinModels(engine)
	} else {
		models = assistantDiscoveredModelsFor(context.Background(), user, engine).models
	}
	for _, model := range models {
		if model.ID != assistantDefaultModel && assistantValidEngineModel(model.ID) {
			return model.ID
		}
	}
	return ""
}

func featureDefaultModel(user domain.User, engine string) string {
	if defaults := user.AssistantDefaults; defaults.Executor == engine && !assistantModelUnspecified(defaults.Model) {
		return engine + ":" + defaults.Model
	}
	if engine == assistantEngineCodeBuddy {
		// These features previously used the deployment's CodeBuddy default.
		return engine + ":" + assistantFixedCatalog().Default
	}
	if model := personalCLIModel(user, engine); model != "" {
		return engine + ":" + model
	}
	if models := assistantEngineBuiltinModels(engine); len(models) > 0 && models[0].ID != assistantDefaultModel {
		return engine + ":" + models[0].ID
	}
	// Engines that require an explicit model have none to default to yet.
	// Returning "<engine>:default" would send the literal string "default"
	// to the CLI, which these providers reject as an unknown model (HTTP
	// 403/400). Callers fall back to another configured CLI or ask the user
	// to choose a model instead.
	return ""
}
