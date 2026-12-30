package engine

import (
	"path/filepath"
	"reflect"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestSandboxSnapshotsDeepCopyAndThawAcrossDrivers(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces")))

	projectID := "snap-project"
	if err := s.PutProject(domain.Project{ID: projectID, Name: "Snapshot Project"}); err != nil {
		t.Fatal(err)
	}

	profiles := []domain.SandboxProfile{
		{
			ID: "snap-msb", Name: "Micro Original", ProjectID: projectID, Driver: domain.SandboxDriverMicrosandbox,
			Dockerfile:    &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n", Files: map[string]string{"ctx/a.txt": "alpha", "ctx/b.txt": "beta"}},
			Environment:   map[string]string{"ENV_A": "orig", "ENV_B": "keep"},
			CPUMillicores: 500, MemoryMiB: 512, StorageMiB: 2048, DependencyCache: true,
		},
		{
			ID: "snap-docker", Name: "Docker Original", ProjectID: projectID, Driver: domain.SandboxDriverDocker,
			Dockerfile:    &domain.SandboxDockerfile{Content: "FROM debian:12\n", Files: map[string]string{"d.txt": "docker-ctx"}},
			Environment:   map[string]string{"DENV": "dval"},
			CPUMillicores: 1000, MemoryMiB: 1024, StorageMiB: 4096,
		},
		{
			ID: "snap-native", Name: "Native Original", ProjectID: projectID, Driver: domain.SandboxDriverNative,
			Environment: map[string]string{"NENV": "nval", "NKEEP": "yes"},
		},
	}

	for _, p := range profiles {
		p := p
		t.Run(p.Driver, func(t *testing.T) {
			src := domain.CloneSandboxProfile(p)
			if err := s.PutSandbox(src); err != nil {
				t.Fatal(err)
			}
			// Conversation workspace freeze.
			ws, err := e.StartConversationWorkspace("freeze", domain.TelemetryContext{ProjectID: projectID}, src.ID)
			if err != nil {
				t.Fatalf("StartConversationWorkspace: %v", err)
			}
			// LOOP run freeze (approval node parks in waiting without external execution).
			wf := domain.WorkflowDefinition{
				ID: "wf-snap-" + src.Driver, Name: "Snap Loop", ProjectID: projectID, SandboxProfileID: src.ID,
				Nodes: []domain.WorkflowNode{{ID: "gate", Name: "Gate", Type: "approval", MaxAttempts: 1}},
			}
			if err := s.PutWorkflow(wf); err != nil {
				t.Fatal(err)
			}
			loopRun, err := e.StartWithExecutionContext(wf.ID, "run", domain.RepositoryContext{}, domain.TelemetryContext{ProjectID: projectID})
			if err != nil {
				t.Fatalf("LOOP start: %v", err)
			}
			defer func() { _ = e.Cancel(loopRun.ID) }()

			wantEnv := domain.CloneSandboxProfile(p).Environment
			var wantFiles map[string]string
			if p.Dockerfile != nil {
				wantFiles = domain.CloneSandboxProfile(p).Dockerfile.Files
			}

			// Mutate the in-memory source maps and stored sandbox asset, plus preferences/session choice.
			src.Environment["ENV_A"] = "memory-mutated"
			src.Environment["NEW_ENV"] = "added"
			if src.Driver == domain.SandboxDriverNative {
				delete(src.Environment, "NKEEP")
			}
			if src.Dockerfile != nil {
				src.Dockerfile.Files["ctx/a.txt"] = "mutated"
				src.Dockerfile.Files["new.txt"] = "new"
				src.Dockerfile.Content = "FROM scratch\n"
			}
			changed, _ := s.Sandbox(src.ID)
			changed.Name = "Renamed After Freeze"
			changed.CPUMillicores, changed.MemoryMiB, changed.StorageMiB = 0, 0, 0
			changed.Environment = map[string]string{"REPLACED": "1"}
			if changed.Driver != domain.SandboxDriverNative {
				changed.Dockerfile = &domain.SandboxDockerfile{Content: "FROM busybox:latest\n", Files: map[string]string{"only": "new"}}
			}
			if err := s.PutSandbox(changed); err != nil {
				t.Fatal(err)
			}
			if _, err := s.SaveAssistantPreferences(1, domain.AssistantPreferences{WorkspaceDriver: "docker"}, repo.AssistantPreferencesKeep{}); err != nil {
				t.Fatal(err)
			}
			if err := s.PutAssistantSession(1, domain.AssistantSession{ID: "snap-sess", ProjectID: projectID, SandboxProfileID: "other"}); err != nil {
				t.Fatal(err)
			}

			for kind, id := range map[string]string{"workspace": ws.ID, "loop": loopRun.ID} {
				reloaded, ok := s.RunState(id)
				if !ok {
					t.Fatalf("%s run missing after reload", kind)
				}
				snap := reloaded.WorkflowSnapshot.SandboxSnapshot
				if snap == nil {
					t.Fatalf("%s snapshot is nil", kind)
				}
				if snap.Profile.Driver != p.Driver || snap.Profile.Name != p.Name ||
					snap.Profile.CPUMillicores != p.CPUMillicores || snap.Profile.MemoryMiB != p.MemoryMiB || snap.Profile.StorageMiB != p.StorageMiB ||
					snap.Profile.DependencyCache != p.DependencyCache || !reflect.DeepEqual(snap.Profile.Environment, wantEnv) {
					t.Fatalf("%s profile snapshot changed: got %+v, wantEnv=%v", kind, snap.Profile, wantEnv)
				}
				// Mutate snapshot maps in place and confirm source asset is untouched.
				snap.Profile.Environment["SNAP_ONLY"] = "1"
				if p.Dockerfile != nil {
					if snap.Dockerfile == nil || snap.Dockerfile.Content != p.Dockerfile.Content || !reflect.DeepEqual(snap.Dockerfile.Files, wantFiles) {
						t.Fatalf("%s dockerfile snapshot changed: %+v", kind, snap.Dockerfile)
					}
					snap.Dockerfile.Files["snap-only.txt"] = "snap"
					snap.Dockerfile.Files["ctx/a.txt"] = "snap-mutate"
				}
				sourceNow, _ := s.Sandbox(src.ID)
				if !reflect.DeepEqual(sourceNow.Environment, map[string]string{"REPLACED": "1"}) {
					t.Fatalf("%s mutating snapshot env leaked into source: %v", kind, sourceNow.Environment)
				}
				if p.Dockerfile != nil {
					wantSourceFiles := map[string]string{"only": "new"}
					if sourceNow.Dockerfile == nil || !reflect.DeepEqual(sourceNow.Dockerfile.Files, wantSourceFiles) {
						t.Fatalf("%s mutating snapshot files leaked into source: %+v", kind, sourceNow.Dockerfile)
					}
				}
			}

			// Thaw workspace profile + resources and runnerSandboxSpec without folding to native.
			reloadedWS, _ := s.RunState(ws.ID)
			thawedProfile, resources, err := e.workspaceSandboxProfile(reloadedWS)
			if err != nil {
				t.Fatalf("workspaceSandboxProfile thaw failed: %v", err)
			}
			if thawedProfile.Driver != p.Driver || !reflect.DeepEqual(thawedProfile.Environment, wantEnv) {
				t.Fatalf("thawed profile mismatch: %+v", thawedProfile)
			}
			if e.RunUsesNativeSandbox(reloadedWS) != (p.Driver == domain.SandboxDriverNative) {
				t.Fatalf("RunUsesNativeSandbox wrong for driver %s", p.Driver)
			}
			if p.Dockerfile != nil {
				if resources.Dockerfile.Content != p.Dockerfile.Content || !reflect.DeepEqual(resources.Dockerfile.Files, wantFiles) {
					t.Fatalf("thawed resources dockerfile mismatch: %+v", resources.Dockerfile)
				}
				// Mutating returned resources.Files must not mutate stored snapshot Files.
				resources.Dockerfile.Files["res-only"] = "1"
				again, _ := s.RunState(ws.ID)
				if _, ok := again.WorkflowSnapshot.SandboxSnapshot.Dockerfile.Files["res-only"]; ok {
					t.Fatal("resources Dockerfile.Files shared with stored snapshot")
				}
				spec, err := e.runnerSandboxSpec(reloadedWS)
				if err != nil || spec == nil || spec.Profile.Driver != p.Driver || spec.Dockerfile == nil || spec.Dockerfile.Content != p.Dockerfile.Content {
					t.Fatalf("runnerSandboxSpec on microsandbox/docker failed: %+v %v", spec, err)
				}
				spec.Dockerfile.Files["spec-only"] = "1"
				againSpec, err := e.runnerSandboxSpec(reloadedWS)
				if err != nil || againSpec.Dockerfile.Files["spec-only"] != "" {
					t.Fatal("runnerSandboxSpec dockerfile Files shared with previous spec")
				}
			}
		})
	}
}

func TestMicrosandboxSnapshotValidationBoundaries(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(filepath.Join(t.TempDir(), "ws")))

	// resolveSandbox refuses microsandbox without a Dockerfile (no recipe-less snapshot).
	if _, err := resolveSandbox(domain.SandboxProfile{ID: "no-recipe", Driver: domain.SandboxDriverMicrosandbox}); err == nil {
		t.Fatal("resolveSandbox accepted microsandbox without Dockerfile")
	}

	// Frozen snapshot without spec.Dockerfile content is rejected by workspaceSandboxProfile.
	base := domain.SandboxProfile{ID: "m1", Driver: domain.SandboxDriverMicrosandbox}
	run := domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{SandboxSnapshot: &domain.RunnerSandboxSpec{Profile: base}}}
	if _, _, err := e.workspaceSandboxProfile(run); err == nil {
		t.Fatal("workspaceSandboxProfile accepted microsandbox snapshot missing Dockerfile")
	}
	// Fallback embedded profile.Dockerfile shape is tolerated if non-empty (early snapshots).
	early := run
	earlySpec := *run.WorkflowSnapshot.SandboxSnapshot
	earlySpec.Profile.Dockerfile = &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}
	early.WorkflowSnapshot.SandboxSnapshot = &earlySpec
	if _, _, err := e.workspaceSandboxProfile(early); err != nil {
		t.Fatalf("early embedded microsandbox recipe rejected: %v", err)
	}

	// Privileged microsandbox frozen snapshot is refused.
	priv := domain.SandboxProfile{ID: "mp", Driver: domain.SandboxDriverMicrosandbox, Privileged: true}
	run.WorkflowSnapshot.SandboxSnapshot = &domain.RunnerSandboxSpec{Profile: priv, Dockerfile: &domain.DockerfileDefinition{Content: "FROM alpine\n"}}
	if _, _, err := e.workspaceSandboxProfile(run); err == nil {
		t.Fatal("privileged microsandbox frozen snapshot accepted")
	}
}

func TestResolvedSandboxSnapshotCopiesDockerfileFiles(t *testing.T) {
	profile := domain.SandboxProfile{ID: "r", Driver: domain.SandboxDriverDocker}
	resources := runtime.SandboxResources{Dockerfile: domain.DockerfileDefinition{ID: "r", Content: "FROM alpine\n", Files: map[string]string{"a": "1"}}}
	snap := resolvedSandboxSnapshot(profile, resources)
	snap.Dockerfile.Files["a"] = "changed"
	snap.Dockerfile.Files["b"] = "2"
	if resources.Dockerfile.Files["a"] != "1" || resources.Dockerfile.Files["b"] != "" {
		t.Fatal("resolvedSandboxSnapshot shared Dockerfile.Files with resources")
	}
}

// R6.1: Microsandbox 不按 native 可用性判定（绑定执行机器时也不走 SupportsNativeSandbox 过滤）。
func TestMicrosandboxWorkspaceOnRunnerNotFilteredByNativeSupport(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(filepath.Join(t.TempDir(), "ws")))
	projectID := "pin-msb-p"
	if err := s.PutProject(domain.Project{ID: projectID, Name: "Pin MSB"}); err != nil {
		t.Fatal(err)
	}
	profile := domain.SandboxProfile{
		ID: "pin-msb", Name: "Pin MSB", ProjectID: projectID, Driver: domain.SandboxDriverMicrosandbox,
		Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"},
	}
	if err := s.PutSandbox(profile); err != nil {
		t.Fatal(err)
	}
	runner := domain.Runner{
		ID: "pin-runner", OS: "linux", RunnerVersion: domain.RunnerVersionConversationWorkspace,
		NativeSandboxAvailable: false,
	}
	if err := s.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	_, err = e.StartConversationWorkspace("open microsandbox", domain.TelemetryContext{
		ProjectID: projectID, ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: runner.ID,
		ExecutionPinned: true, WorkflowRunnerPinned: true,
	}, profile.ID)
	if err != nil {
		t.Fatalf("microsandbox workspace on runner without native support rejected: %v", err)
	}
}
