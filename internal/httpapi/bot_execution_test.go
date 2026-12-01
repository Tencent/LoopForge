package httpapi

import (
	"agentflow/internal/domain"
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func botLoginFixture(t *testing.T) (*assistantHandlers, domain.User, domain.Runner) {
	t.Helper()
	h, user := workbenchFixture(t)
	user.CodeBuddyAPIKey = ""
	if err := h.repo.PutUser(user); err != nil {
		t.Fatal(err)
	}
	machine := domain.Runner{ID: "bot-personal", OwnerUserID: user.ID, Status: domain.RunnerStatusOnline,
		RunnerVersion: domain.RunnerVersionCLISettings,
		Runtimes:      []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthLocal}},
		LoginModels:   map[string][]domain.CLIModel{"codex": {{ID: "fixture-model", Name: "Fixture model"}}},
	}
	if err := h.repo.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	if err := h.repo.SetRunnerLoginModels(machine.ID, user.ID, "codex", machine.LoginModels["codex"]); err != nil {
		t.Fatal(err)
	}
	if err := h.repo.SetDefaultRunner(user.ID, machine.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	return h, user, machine
}

func TestBotModelCatalogRunnerLogin(t *testing.T) {
	h, user, _ := botLoginFixture(t)
	for _, tc := range []struct {
		url   string
		want  int
		login bool
	}{
		{"/api/assistant/models?feature=bot&projectId=workbench", http.StatusOK, true},
		{"/api/assistant/models", http.StatusOK, false},
		{"/api/assistant/models?feature=bot&projectId=missing", http.StatusForbidden, false},
	} {
		c, rec := workbenchContext(user, http.MethodGet, tc.url, &bytes.Buffer{})
		h.models(c)
		if rec.Code != tc.want {
			t.Errorf("%s: status %d want %d", tc.url, rec.Code, tc.want)
			continue
		}
		if rec.Code != http.StatusOK {
			continue
		}
		var got struct {
			Engines []struct {
				ID                    string
				Personal, RunnerLogin bool
			}
			Models []assistantModel
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, e := range got.Engines {
			if e.ID == "codex" {
				found = e.RunnerLogin
				if e.Personal {
					t.Error("runner login advertised as personal key")
				}
			}
		}
		if found != tc.login {
			t.Errorf("%s: runnerLogin=%v want %v", tc.url, found, tc.login)
		}
		if tc.login {
			ok := false
			for _, m := range got.Models {
				if m.ID == "codex:fixture-model" {
					ok = true
				}
			}
			if !ok {
				t.Error("owner's runner model missing")
			}
		}
	}
}

func TestBotExecutionPlanCredentials(t *testing.T) {
	for _, name := range []string{"own-unshared", "key-first", "foreign", "offline", "old", "disabled", "personal-auth", "no-default", "viewer", "non-codex", "bad-model"} {
		t.Run(name, func(t *testing.T) {
			h, user, machine := botLoginFixture(t)
			requested := "codex:fixture-model"
			switch name {
			case "key-first":
				user.CodexAPIKey = "fixture-key"
			case "foreign":
				machine.OwnerUserID = user.ID + 1
				machine.SharedProjectIDs = []string{"workbench"}
			case "offline":
				machine.Status = domain.RunnerStatusOffline
			case "old":
				machine.RunnerVersion = domain.RunnerVersionConversationCLI
			case "disabled":
				machine.Runtimes[0].Status = domain.RuntimeStatusDisabled
			case "personal-auth":
				machine.Runtimes[0].AuthMode = domain.RuntimeAuthPersonal
			case "no-default":
				if err := h.repo.SetDefaultRunner(user.ID, "", time.Now()); err != nil {
					t.Fatal(err)
				}
			case "viewer":
				project, _ := h.repo.Project("workbench")
				project.OwnerID = user.ID + 1
				project.Members = []domain.ProjectMember{{UserID: user.ID, Role: "viewer"}}
				if err := h.repo.PutProject(project); err != nil {
					t.Fatal(err)
				}
			case "non-codex":
				requested = "claude-code:fixture-model"
			case "bad-model":
				requested = "codex:-bad"
			}
			if err := h.repo.PutRunner(machine); err != nil {
				t.Fatal(err)
			}
			plan, err := resolveBotExecutionPlan(h.repo, user, "workbench", requested)
			if name == "own-unshared" {
				if err != nil || plan.Model != "codex:fixture-model" || plan.RunnerID != "bot-personal" || !plan.RunnerLogin {
					t.Fatalf("own login: %+v %v", plan, err)
				}
			} else if name == "key-first" {
				if err != nil || plan.RunnerID != "" || plan.RunnerLogin {
					t.Fatalf("personal key priority: %+v %v", plan, err)
				}
			} else if err == nil {
				t.Fatalf("accepted %s: %+v", name, plan)
			}
		})
	}
}

func TestBotModelCatalogRunnerUnavailableReason(t *testing.T) {
	h, user, machine := botLoginFixture(t)
	machine.Status = domain.RunnerStatusOffline
	if err := h.repo.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	c, rec := workbenchContext(user, http.MethodGet, "/api/assistant/models?feature=bot&projectId=workbench", &bytes.Buffer{})
	h.models(c)
	var catalog struct {
		Engines []struct {
			ID, RunnerLoginError string
			RunnerLogin          bool
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	for _, engine := range catalog.Engines {
		if engine.ID == "codex" {
			if engine.RunnerLogin || !strings.Contains(engine.RunnerLoginError, "离线") {
				t.Fatalf("engine=%+v", engine)
			}
			return
		}
	}
	t.Fatal("Codex option missing")
}
