package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"agentflow/internal/domain"
)

func msbHTTPFixture(t *testing.T) cvBHTTPFixture {
	t.Helper()
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(domain.Project{ID: "msb-proj", Name: "MSB project", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	return f
}

func msbProfile(id string) domain.SandboxProfile {
	return domain.SandboxProfile{
		ID: id, Name: "MSB box", ProjectID: "msb-proj", Driver: domain.SandboxDriverMicrosandbox,
		Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\nRUN true\n"},
	}
}

func msbStored(t *testing.T, f cvBHTTPFixture, id string) domain.SandboxProfile {
	t.Helper()
	listed := cvBRequest(t, f, http.MethodGet, "/api/sandboxes?projectId=msb-proj", nil, true)
	var profiles []domain.SandboxProfile
	if listed.Code != http.StatusOK || json.Unmarshal(listed.Body.Bytes(), &profiles) != nil {
		t.Fatalf("list sandboxes: HTTP %d %s", listed.Code, listed.Body.String())
	}
	for _, profile := range profiles {
		if profile.ID == id {
			return profile
		}
	}
	t.Fatalf("sandbox %q missing from the list", id)
	return domain.SandboxProfile{}
}

// AC-03：受限开关——省略与 false 通过，true 拒绝且资产保持原值（Q2/Q12/Q13）。
func TestSandboxMicrosandboxRestrictedSwitchesHTTP(t *testing.T) {
	f := msbHTTPFixture(t)
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", msbProfile("msb-switch"), true); saved.Code != http.StatusOK {
		t.Fatalf("create microsandbox: %d %s", saved.Code, saved.Body.String())
	}
	cases := []struct {
		name string
		body map[string]any
		want int
	}{
		{"switches omitted", map[string]any{"id": "msb-switch", "name": "MSB box", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}}, http.StatusOK},
		{"privileged false", map[string]any{"id": "msb-switch", "name": "MSB box", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}, "privileged": false}, http.StatusOK},
		{"readOnlyRootFS false", map[string]any{"id": "msb-switch", "name": "MSB box", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}, "readOnlyRootFS": false}, http.StatusOK},
		{"privileged true", map[string]any{"id": "msb-switch", "name": "MSB box", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}, "privileged": true}, http.StatusBadRequest},
		{"readOnlyRootFS true", map[string]any{"id": "msb-switch", "name": "MSB box", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}, "readOnlyRootFS": true}, http.StatusBadRequest},
	}
	for _, tc := range cases {
		saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", tc.body, true)
		if saved.Code != tc.want {
			t.Fatalf("%s: HTTP %d %s", tc.name, saved.Code, saved.Body.String())
		}
	}
	stored := msbStored(t, f, "msb-switch")
	if stored.Privileged || stored.ReadOnlyRootFS {
		t.Fatalf("rejected saves must keep the asset unchanged: %+v", stored)
	}
}

// AC-03 / Q12 / Q13 on the creation path: a brand-new Microsandbox asset sent
// with privileged:true or readOnlyRootFS:true is rejected by the API and no
// record is created (the transition rules must not silently clear the value
// before validation runs).
func TestSandboxMicrosandboxNewAssetRejectsRestrictedTrue(t *testing.T) {
	f := msbHTTPFixture(t)
	for _, tc := range []struct {
		name  string
		id    string
		field string
	}{
		{"privileged true", "msb-new-priv", "privileged"},
		{"readOnlyRootFS true", "msb-new-ro", "readOnlyRootFS"},
	} {
		id, extra := tc.id, map[string]any{tc.field: true}
		body := map[string]any{"id": id, "name": "New MSB", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}}
		for key, value := range extra {
			body[key] = value
		}
		saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", body, true)
		if saved.Code != http.StatusBadRequest {
			t.Errorf("%s: new microsandbox asset with true = HTTP %d %s, want 400", tc.name, saved.Code, saved.Body.String())
		}
		listed := cvBRequest(t, f, http.MethodGet, "/api/sandboxes?projectId=msb-proj", nil, true)
		var profiles []domain.SandboxProfile
		if json.Unmarshal(listed.Body.Bytes(), &profiles) != nil {
			t.Fatalf("%s: list: %d %s", tc.name, listed.Code, listed.Body.String())
		}
		for _, profile := range profiles {
			if profile.ID == id {
				t.Errorf("%s: rejected creation must not leave a record behind", tc.name)
			}
		}
	}
}

// AC-03 / Q12 / Q13 on the driver-switch path (AC-11): switching an existing
// Docker asset to Microsandbox rejects privileged:true / readOnlyRootFS:true
// with HTTP 400 without touching the stored asset, while omitted/false values
// succeed and clear the previously stored Docker states.
func TestSandboxMicrosandboxSwitchFromDockerRejectsRestrictedTrue(t *testing.T) {
	f := msbHTTPFixture(t)
	create := map[string]any{
		"id": "msb-switch-docker", "name": "Docker box", "projectId": "msb-proj",
		"driver": "docker", "privileged": true, "readOnlyRootFS": true,
		"dockerfile": map[string]any{"content": "FROM alpine:3.20"},
	}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", create, true); saved.Code != http.StatusOK {
		t.Fatalf("create docker asset: %d %s", saved.Code, saved.Body.String())
	}
	find := func() *domain.SandboxProfile {
		listed := cvBRequest(t, f, http.MethodGet, "/api/sandboxes?projectId=msb-proj", nil, true)
		var profiles []domain.SandboxProfile
		if listed.Code != http.StatusOK || json.Unmarshal(listed.Body.Bytes(), &profiles) != nil {
			t.Fatalf("list sandboxes: %d %s", listed.Code, listed.Body.String())
		}
		for i := range profiles {
			if profiles[i].ID == "msb-switch-docker" {
				return &profiles[i]
			}
		}
		return nil
	}
	for _, field := range []string{"privileged", "readOnlyRootFS"} {
		body := map[string]any{
			"id": "msb-switch-docker", "name": "Docker box", "projectId": "msb-proj",
			"driver": "microsandbox", field: true,
			"dockerfile": map[string]any{"content": "FROM alpine:3.20"},
		}
		saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", body, true)
		if saved.Code != http.StatusBadRequest {
			t.Errorf("switch with %s:true: HTTP %d %s, want 400", field, saved.Code, saved.Body.String())
		}
		stored := find()
		if stored == nil || stored.Driver != domain.SandboxDriverDocker || !stored.Privileged || !stored.ReadOnlyRootFS {
			t.Errorf("switch with %s:true must leave the original Docker asset unchanged: %+v", field, stored)
		}
	}
	// Omitted switches (what the Microsandbox form submits) clear stored state.
	body := map[string]any{
		"id": "msb-switch-docker", "name": "MSB switched", "projectId": "msb-proj",
		"driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"},
	}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", body, true); saved.Code != http.StatusOK {
		t.Fatalf("switch with omitted switches must succeed: %d %s", saved.Code, saved.Body.String())
	}
	if stored := find(); stored == nil || stored.Driver != domain.SandboxDriverMicrosandbox || stored.Privileged || stored.ReadOnlyRootFS || stored.Name != "MSB switched" {
		t.Fatalf("successful switch must store microsandbox with cleared restricted states: %+v", stored)
	}
}

// AC-04 / AC-05 / AC-06：配额接口校验（含显式 0、负数、小数与回读）。
func TestSandboxMicrosandboxQuotasHTTP(t *testing.T) {
	f := msbHTTPFixture(t)
	base := func() map[string]any {
		return map[string]any{"id": "msb-quota", "name": "MSB quota", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}}
	}
	cases := []struct {
		name string
		body map[string]any
		want int
	}{
		{"memory blank", base(), http.StatusOK},
		{"memory 256", withQuota(base(), map[string]any{"memoryMiB": 256}), http.StatusOK},
		{"memory 255", withQuota(base(), map[string]any{"memoryMiB": 255}), http.StatusBadRequest},
		{"memory fractional", withQuota(base(), map[string]any{"memoryMiB": 256.5}), http.StatusBadRequest},
		{"memory negative", withQuota(base(), map[string]any{"memoryMiB": -256}), http.StatusBadRequest},
		{"memory explicit zero", withQuota(base(), map[string]any{"memoryMiB": 0}), http.StatusBadRequest},
		{"cpu explicit zero", withQuota(base(), map[string]any{"cpuMillicores": 0}), http.StatusBadRequest},
		{"cpu 9 millicores", withQuota(base(), map[string]any{"cpuMillicores": 9}), http.StatusBadRequest},
		{"cpu fractional", withQuota(base(), map[string]any{"cpuMillicores": 500.5}), http.StatusBadRequest},
		{"storage 1", withQuota(base(), map[string]any{"storageMiB": 1}), http.StatusOK},
		{"storage 0", withQuota(base(), map[string]any{"storageMiB": 0}), http.StatusBadRequest},
		{"storage fractional", withQuota(base(), map[string]any{"storageMiB": 1.5}), http.StatusBadRequest},
		{"storage negative", withQuota(base(), map[string]any{"storageMiB": -1}), http.StatusBadRequest},
	}
	for _, tc := range cases {
		saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", tc.body, true)
		if saved.Code != tc.want {
			t.Fatalf("%s: HTTP %d %s", tc.name, saved.Code, saved.Body.String())
		}
	}
	// AC-05：0.01 / 0.5 / 1.5 核 = 10 / 500 / 1500 毫核，准确回读。
	for _, millicores := range []int64{10, 500, 1500} {
		saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", withQuota(base(), map[string]any{"cpuMillicores": millicores}), true)
		if saved.Code != http.StatusOK {
			t.Fatalf("cpu %d: HTTP %d %s", millicores, saved.Code, saved.Body.String())
		}
		if stored := msbStored(t, f, "msb-quota"); stored.CPUMillicores != millicores {
			t.Fatalf("cpu stored = %d, want %d", stored.CPUMillicores, millicores)
		}
	}
	// AC-06：全部留空保存成功（使用运行时默认）。
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", base(), true); saved.Code != http.StatusOK {
		t.Fatalf("all blank: %d %s", saved.Code, saved.Body.String())
	}
	if stored := msbStored(t, f, "msb-quota"); stored.CPUMillicores != 0 || stored.MemoryMiB != 0 || stored.StorageMiB != 0 {
		t.Fatalf("blank quotas must stay blank: %+v", stored)
	}
}

func withQuota(body map[string]any, quota map[string]any) map[string]any {
	for key, value := range quota {
		body[key] = value
	}
	return body
}

// AC-07 / AC-08 / AC-09：Dockerfile 保存期静态校验。
func TestSandboxMicrosandboxDockerfileCheckHTTP(t *testing.T) {
	f := msbHTTPFixture(t)
	base := func(content string) domain.SandboxProfile {
		profile := msbProfile("msb-df")
		profile.Dockerfile = &domain.SandboxDockerfile{Content: content}
		return profile
	}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", base("   \n\t\n"), true); saved.Code != http.StatusBadRequest {
		t.Fatalf("blank dockerfile: HTTP %d %s", saved.Code, saved.Body.String())
	}
	for _, content := range []string{
		"# build\nFROM alpine:3.20\nRUNN echo hi\n",
		"RUN echo hi\n",
		"FROM golang AS build\nFROM alpine\nCOPY --from=2 /x /y\n",
	} {
		saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", base(content), true)
		if saved.Code != http.StatusBadRequest {
			t.Fatalf("invalid dockerfile %q: HTTP %d %s", content, saved.Code, saved.Body.String())
		}
		var body struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(saved.Body.Bytes(), &body) != nil || body.Error == "" {
			t.Fatalf("invalid dockerfile must explain the reason: %s", saved.Body.String())
		}
	}
	valid := "# syntax note\nARG NODE_VERSION=22\nFROM node:${NODE_VERSION}-bookworm-slim\nUSER root\nRUN make\nFROM alpine\nCOPY --from=0 /bin/app /app\nCOPY --from=nginx:latest /etc/nginx/nginx.conf /nginx.conf\n"
	saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", base(valid), true)
	if saved.Code != http.StatusOK {
		t.Fatalf("valid multi-stage dockerfile: HTTP %d %s", saved.Code, saved.Body.String())
	}
}

// AC-10：构建上下文路径校验与原子写入。
func TestSandboxMicrosandboxBuildContextHTTP(t *testing.T) {
	f := msbHTTPFixture(t)
	original := msbProfile("msb-ctx")
	original.Dockerfile.Files = map[string]string{"packages.txt": "git\n"}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", original, true); saved.Code != http.StatusOK {
		t.Fatalf("seed: %d %s", saved.Code, saved.Body.String())
	}
	install := msbProfile("msb-ctx")
	install.Dockerfile.Files = map[string]string{"scripts/install.sh": "#!/bin/sh\nset -e\n"}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", install, true); saved.Code != http.StatusOK {
		t.Fatalf("scripts/install.sh must save: %d %s", saved.Code, saved.Body.String())
	}
	for _, files := range []map[string]string{
		{"scripts/install.sh": "#!/bin/sh", "../secret": "x"},
		{"/etc/passwd": "x"},
		{"Dockerfile": "FROM alpine"},
		{"a/b": "x", "a/./b": "y"},
	} {
		saved := msbProfile("msb-ctx")
		saved.Dockerfile.Files = files
		if rec := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", saved, true); rec.Code != http.StatusBadRequest {
			t.Fatalf("context %v: HTTP %d %s", files, rec.Code, rec.Body.String())
		}
	}
	if stored := msbStored(t, f, "msb-ctx"); !reflect.DeepEqual(stored.Dockerfile.Files, map[string]string{"scripts/install.sh": "#!/bin/sh\nset -e\n"}) {
		t.Fatalf("rejected saves must keep the original context: %+v", stored.Dockerfile.Files)
	}
}

// AC-12：LOOP 显式绑定与启用定时任务阻塞切换，二次确认不能绕过（Q15/Q19）。
func TestSandboxDriverSwitchBlockersHTTP(t *testing.T) {
	f := msbHTTPFixture(t)
	box := domain.SandboxProfile{ID: "msb-blk", Name: "Blocked box", ProjectID: "msb-proj", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", box, true); saved.Code != http.StatusOK {
		t.Fatalf("seed: %d %s", saved.Code, saved.Body.String())
	}
	if err := f.s.PutProject(domain.Project{ID: "msb-other", Name: "Other project", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	switchBody := map[string]any{"id": "msb-blk", "name": "Blocked box", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}}
	assertBlocked := func(label string) {
		t.Helper()
		saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", switchBody, true)
		if saved.Code != http.StatusConflict {
			t.Fatalf("%s: driver switch = %d %s, want 409", label, saved.Code, saved.Body.String())
		}
		var body struct {
			Code     string `json:"code"`
			Blockers []struct {
				Kind string `json:"kind"`
				ID   string `json:"id"`
			} `json:"blockers"`
		}
		if err := json.Unmarshal(saved.Body.Bytes(), &body); err != nil || body.Code != "sandbox-driver-blocked" || len(body.Blockers) == 0 {
			t.Fatalf("%s: 409 body = %s", label, saved.Body.String())
		}
	}
	// ① LOOP 显式绑定。
	loop := domain.WorkflowDefinition{ID: "msb-blk-loop", Name: "绑定 LOOP", ProjectID: "msb-proj", SandboxProfileID: "msb-blk", Status: "draft"}
	if err := f.s.PutWorkflow(loop); err != nil {
		t.Fatal(err)
	}
	assertBlocked("loop binding")
	// ② 启用的触发型定时任务。
	job := domain.ScheduleJob{ID: "msb-blk-job", Name: "触发任务", ProjectID: "msb-proj", Enabled: true, WorkflowID: "msb-blk-loop", IntervalSec: 60}
	if err := f.s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	assertBlocked("loop + trigger job")
	// 二次确认标志不能绕过阻塞（Q15）。
	if rec := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", withQuota(switchBody, map[string]any{"acknowledgeReferences": true}), true); rec.Code != http.StatusConflict {
		t.Fatalf("ack must not bypass the blocker: %d %s", rec.Code, rec.Body.String())
	}
	// 解除依赖后允许切换。
	job.Enabled = false
	if err := f.s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	if err := f.s.DeleteWorkflow(loop.ID); err != nil {
		t.Fatal(err)
	}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", switchBody, true); saved.Code != http.StatusOK {
		t.Fatalf("after releasing blockers: %d %s", saved.Code, saved.Body.String())
	}
}

// 仓库首选是非阻塞引用：单独存在时允许切换（Q19）。
func TestSandboxDriverSwitchRepositoryPreferenceDoesNotBlock(t *testing.T) {
	f := msbHTTPFixture(t)
	box := domain.SandboxProfile{ID: "msb-pref", Name: "Preferred box", ProjectID: "msb-proj", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", box, true); saved.Code != http.StatusOK {
		t.Fatalf("seed: %d %s", saved.Code, saved.Body.String())
	}
	if err := f.s.PutRepository(domain.Repository{ID: "msb-pref-repo", ProjectID: "msb-proj", Name: "Repo", Provider: "github", CloneURL: "https://github.com/o/r.git", PreferredSandboxID: "msb-pref", DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	switchBody := map[string]any{"id": "msb-pref", "name": "Preferred box", "projectId": "msb-proj", "driver": "microsandbox", "dockerfile": map[string]any{"content": "FROM alpine:3.20"}}
	// 仓库首选是影响字段确认的引用来源之一（Q21），但不触发驱动切换阻塞。
	saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", switchBody, true)
	if saved.Code != http.StatusConflict {
		t.Fatalf("repository preference alone must not raise the blocker: %d %s", saved.Code, saved.Body.String())
	}
	var conflict struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(saved.Body.Bytes(), &conflict) != nil || conflict.Code != "sandbox-references-impact" {
		t.Fatalf("expected the impact confirm, got %s", saved.Body.String())
	}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", withQuota(switchBody, map[string]any{"acknowledgeReferences": true}), true); saved.Code != http.StatusOK {
		t.Fatalf("acknowledged switch: %d %s", saved.Code, saved.Body.String())
	}
}

// AC-13：已引用资产修改的影响范围确认（Q21）与 GET references。
func TestSandboxReferencesImpactHTTP(t *testing.T) {
	f := msbHTTPFixture(t)
	box := domain.SandboxProfile{ID: "msb-impact", Name: "Impact box", ProjectID: "msb-proj", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", box, true); saved.Code != http.StatusOK {
		t.Fatalf("seed: %d %s", saved.Code, saved.Body.String())
	}
	loop := domain.WorkflowDefinition{ID: "msb-impact-loop", Name: "Impact LOOP", ProjectID: "msb-proj", SandboxProfileID: "msb-impact", Status: "draft"}
	if err := f.s.PutWorkflow(loop); err != nil {
		t.Fatal(err)
	}
	job := domain.ScheduleJob{ID: "msb-impact-job", Name: "Impact job", ProjectID: "msb-proj", Enabled: true, WorkflowID: "msb-impact-loop", IntervalSec: 60}
	if err := f.s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRepository(domain.Repository{ID: "msb-impact-repo", ProjectID: "msb-proj", Name: "Impact repo", Provider: "github", CloneURL: "https://github.com/o/r.git", PreferredSandboxID: "msb-impact", DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	refs := cvBRequest(t, f, http.MethodGet, "/api/sandboxes/references?id=msb-impact", nil, true)
	var payload struct {
		Loops         int `json:"-"`
		ScheduleJobs  []domain.SandboxScheduleJobReference
		Repositories  []domain.SandboxRepositoryReference
		LoopsList     []domain.SandboxLoopReference        `json:"loops"`
		Total         int                                  `json:"total"`
		ScheduleJobs2 []domain.SandboxScheduleJobReference `json:"scheduleJobs"`
	}
	if refs.Code != http.StatusOK || json.Unmarshal(refs.Body.Bytes(), &payload) != nil {
		t.Fatalf("GET references: %d %s", refs.Code, refs.Body.String())
	}
	if len(payload.LoopsList) != 1 || len(payload.ScheduleJobs2) != 1 || len(payload.Repositories) != 1 || payload.Total != 3 {
		t.Fatalf("references = %s", refs.Body.String())
	}
	// 修改 Dockerfile：未确认 → 409 impact，资产保持原值（取消路径）。
	changed := domain.SandboxProfile{ID: "msb-impact", Name: "Impact box", ProjectID: "msb-proj", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM debian:bookworm-slim"}}
	saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", changed, true)
	if saved.Code != http.StatusConflict {
		t.Fatalf("impact confirm: %d %s", saved.Code, saved.Body.String())
	}
	var impact struct {
		Code   string `json:"code"`
		Impact struct {
			Total int `json:"total"`
		} `json:"impact"`
	}
	if json.Unmarshal(saved.Body.Bytes(), &impact) != nil || impact.Code != "sandbox-references-impact" || impact.Impact.Total != 3 {
		t.Fatalf("impact body = %s", saved.Body.String())
	}
	if stored := msbStored(t, f, "msb-impact"); stored.Dockerfile.Content != "FROM alpine:3.20" {
		t.Fatalf("cancel path must keep the original value: %+v", stored.Dockerfile)
	}
	// 确认路径：携带标志重新保存。
	saved = cvBRequest(t, f, http.MethodPut, "/api/sandboxes", withQuota(map[string]any{
		"id": "msb-impact", "name": "Impact box", "projectId": "msb-proj", "driver": "docker",
		"dockerfile": map[string]any{"content": "FROM debian:bookworm-slim"},
	}, map[string]any{"acknowledgeReferences": true}), true)
	if saved.Code != http.StatusOK {
		t.Fatalf("acknowledged save: %d %s", saved.Code, saved.Body.String())
	}
	if stored := msbStored(t, f, "msb-impact"); stored.Dockerfile.Content != "FROM debian:bookworm-slim" {
		t.Fatalf("acknowledged save must persist: %+v", stored.Dockerfile)
	}
	// 名称与描述不是影响字段：无需确认即可保存。
	meta := domain.SandboxProfile{ID: "msb-impact", Name: "Impact box renamed", Description: "更新说明", ProjectID: "msb-proj", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM debian:bookworm-slim"}}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", meta, true); saved.Code != http.StatusOK {
		t.Fatalf("metadata-only save: %d %s", saved.Code, saved.Body.String())
	}
	if missing := cvBRequest(t, f, http.MethodGet, "/api/sandboxes/references?id=missing", nil, true); missing.Code != http.StatusNotFound {
		t.Fatalf("references of a missing sandbox = %d", missing.Code)
	}
}

// AC-15：删除与取消共享保护（Q6）。
func TestSandboxDeleteAndUnshareProtectionHTTP(t *testing.T) {
	f := msbHTTPFixture(t)
	newBox := func(id string) domain.SandboxProfile {
		box := domain.SandboxProfile{ID: id, Name: "Delete " + id, ProjectID: "msb-proj", Shared: true, Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}}
		if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", box, true); saved.Code != http.StatusOK {
			t.Fatalf("seed %s: %d %s", id, saved.Code, saved.Body.String())
		}
		return box
	}
	// 无引用私有资产可删（先取消共享）。
	free := newBox("msb-free")
	free.Shared = false
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", free, true); saved.Code != http.StatusOK {
		t.Fatalf("unshare: %d %s", saved.Code, saved.Body.String())
	}
	if deleted := cvBRequest(t, f, http.MethodDelete, "/api/sandboxes?id=msb-free", nil, true); deleted.Code != http.StatusNoContent {
		t.Fatalf("unreferenced delete: %d %s", deleted.Code, deleted.Body.String())
	}
	// LOOP 显式绑定阻止删除（私有资产，避免命中共享状态保护）。
	bound := newBox("msb-del-loop")
	bound.Shared = false
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", bound, true); saved.Code != http.StatusOK {
		t.Fatalf("unshare: %d %s", saved.Code, saved.Body.String())
	}
	if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "msb-del-loop-wf", Name: "Del LOOP", ProjectID: "msb-proj", SandboxProfileID: "msb-del-loop", Status: "draft"}); err != nil {
		t.Fatal(err)
	}
	if deleted := cvBRequest(t, f, http.MethodDelete, "/api/sandboxes?id=msb-del-loop", nil, true); deleted.Code != http.StatusConflict {
		t.Fatalf("loop-bound delete: %d %s", deleted.Code, deleted.Body.String())
	}
	// 共享任务引用的 LOOP 绑定在共享沙箱上（发布要求共享沙箱）。
	sharedBox := newBox("msb-del-shared")
	if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "msb-del-shared-wf", Name: "Shared LOOP", ProjectID: "msb-proj", SandboxProfileID: "msb-del-shared", Status: "draft"}); err != nil {
		t.Fatal(err)
	}
	// 已发布共享定时任务依赖：删除与取消共享都被阻止。
	if err := f.s.PutScheduleJob(domain.ScheduleJob{ID: "msb-del-pub", Name: "发布源", ProjectID: "msb-proj", SkipDispatch: true, AssistantPrompt: "start", IntervalSec: 60, References: []domain.AssistantReference{{Type: "sop", ID: "msb-del-shared-wf"}}}); err != nil {
		t.Fatal(err)
	}
	published, err := f.s.PublishSharedSchedule("msb-del-pub", "msb-proj", domain.SharedScheduleVersion{Name: "共享任务", Prompt: "start"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutScheduleJob(domain.ScheduleJob{ID: "msb-del-sub", Name: "共享实例", ProjectID: "msb-proj", Enabled: true, SharedTaskID: published.ID, SharedTaskVersion: published.Version, AssistantPrompt: "start", IntervalSec: 60}); err != nil {
		t.Fatal(err)
	}
	if deleted := cvBRequest(t, f, http.MethodDelete, "/api/sandboxes?id=msb-del-shared", nil, true); deleted.Code != http.StatusConflict {
		t.Fatalf("shared-job delete: %d %s", deleted.Code, deleted.Body.String())
	}
	sharedBox.Shared = false
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", sharedBox, true); saved.Code != http.StatusConflict {
		t.Fatalf("shared-job unshare: %d %s", saved.Code, saved.Body.String())
	}
	// 仅 LOOP 绑定的私有资产：删除被 Loops 阻塞（Q6）。
	if deleted := cvBRequest(t, f, http.MethodDelete, "/api/sandboxes?id=msb-del-loop", nil, true); deleted.Code != http.StatusConflict {
		t.Fatalf("loop-bound delete: %d %s", deleted.Code, deleted.Body.String())
	}
	// 仅仓库首选引用：允许删除且首选处保留失效标识。
	preferred := domain.SandboxProfile{ID: "msb-del-pref", Name: "Pref box", ProjectID: "msb-proj", Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", preferred, true); saved.Code != http.StatusOK {
		t.Fatalf("seed preferred: %d %s", saved.Code, saved.Body.String())
	}
	if err := f.s.PutRepository(domain.Repository{ID: "msb-del-repo", ProjectID: "msb-proj", Name: "Del repo", Provider: "github", CloneURL: "https://github.com/o/r.git", PreferredSandboxID: "msb-del-pref", DefaultBranch: "main"}); err != nil {
		t.Fatal(err)
	}
	if deleted := cvBRequest(t, f, http.MethodDelete, "/api/sandboxes?id=msb-del-pref", nil, true); deleted.Code != http.StatusNoContent {
		t.Fatalf("preferred-only delete: %d %s", deleted.Code, deleted.Body.String())
	}
	repo, _ := f.s.Repository("msb-del-repo")
	if repo.PreferredSandboxID != "msb-del-pref" {
		t.Fatalf("the stale preference must be preserved: %+v", repo)
	}
}

// msbRequestAs sends a request authenticated as the given user (cvBRequest
// always authenticates as the fixture owner).
func msbRequestAs(t *testing.T, f cvBHTTPFixture, user domain.User, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, path, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req = authedRequest(t, req, user)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

// AC-16：外项目用户对共享资产只读——页面之外，直调接口同样受限（NFR-002）。
func TestSandboxCrossProjectReadOnlyHTTP(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := msbHTTPFixture(t)
	box := domain.SandboxProfile{ID: "msb-shared", Name: "Shared box", ProjectID: "msb-proj", Shared: true, Driver: domain.SandboxDriverDocker, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20"}}
	if saved := cvBRequest(t, f, http.MethodPut, "/api/sandboxes", box, true); saved.Code != http.StatusOK {
		t.Fatalf("seed: %d %s", saved.Code, saved.Body.String())
	}
	outsider := domain.User{ID: 99001, LoginName: "msb-outsider", ChineseName: "外项目用户"}
	if err := f.s.PutUser(outsider); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutProject(domain.Project{ID: "msb-out-proj", Name: "Out project", OwnerID: outsider.ID}); err != nil {
		t.Fatal(err)
	}
	// 共享资产对其他项目用户可见。
	listed := cvBRequest(t, f, http.MethodGet, "/api/sandboxes?projectId=msb-out-proj", nil, true)
	var profiles []domain.SandboxProfile
	if listed.Code != http.StatusOK || json.Unmarshal(listed.Body.Bytes(), &profiles) != nil {
		t.Fatalf("list: %d %s", listed.Code, listed.Body.String())
	}
	visible := false
	for _, profile := range profiles {
		if profile.ID == "msb-shared" {
			visible = true
		}
	}
	if !visible {
		t.Fatal("the shared sandbox is not visible to the other project")
	}
	// 依赖信息仅向有权用户展示。
	if refs := cvBRequest(t, f, http.MethodGet, "/api/sandboxes/references?id=msb-shared", nil, true); refs.Code != http.StatusOK {
		t.Fatalf("owner GET references: %d %s", refs.Code, refs.Body.String())
	}
	// 编辑、删除与引用查询都被拒绝（403 / 404，非成功）。
	edit := map[string]any{"id": "msb-shared", "name": "Hijacked", "projectId": "msb-out-proj", "driver": "docker", "dockerfile": map[string]any{"content": "FROM alpine"}}
	if saved := msbRequestAs(t, f, outsider, http.MethodPut, "/api/sandboxes", edit); saved.Code == http.StatusOK || saved.Code == http.StatusNotFound {
		t.Fatalf("outsider edit must fail: %d %s", saved.Code, saved.Body.String())
	}
	if deleted := msbRequestAs(t, f, outsider, http.MethodDelete, "/api/sandboxes?id=msb-shared", nil); deleted.Code == http.StatusNoContent {
		t.Fatal("outsider delete must fail")
	}
	if unshare := msbRequestAs(t, f, outsider, http.MethodGet, "/api/sandboxes/references?id=msb-shared", nil); unshare.Code == http.StatusOK {
		t.Fatalf("outsider references must not be exposed: %d %s", unshare.Code, unshare.Body.String())
	}
	if stored := msbStored(t, f, "msb-shared"); stored.Name != "Shared box" {
		t.Fatalf("the asset must stay unchanged: %+v", stored)
	}
}
