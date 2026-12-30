package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

type selFixture struct {
	f           cvBHTTPFixture
	owner       domain.User
	viewer      domain.User
	member      domain.User
	otherOwner  domain.User
	nonMember   domain.User
	msbA        domain.SandboxProfile
	msbB        domain.SandboxProfile
	docker      domain.SandboxProfile
	native      domain.SandboxProfile
	sharedMSB   domain.SandboxProfile
	foreignPriv domain.SandboxProfile
}

const (
	selProj1          = "sel-p1"
	selProj2          = "sel-p2"
	foreignPrivSBName = "FOREIGN_SECRET_MS_B_NAME"
	shareDeniedExact  = "你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。"
	unshareConflictZh = "该沙箱正在被共享 LOOP 引用，请先解除引用或取消相关 LOOP 的共享。"
)

func newSelFixture(t *testing.T) selFixture {
	t.Helper()
	f := cvBNewHTTPFixture(t)
	owner := f.user
	mustUser := func(u domain.User) domain.User {
		t.Helper()
		if err := f.s.PutUser(u); err != nil {
			t.Fatal(err)
		}
		got, ok := f.s.User(u.ID)
		if !ok {
			t.Fatalf("user %d missing", u.ID)
		}
		return got
	}
	otherOwner := mustUser(domain.User{ID: 2101, StaffID: 2101, LoginName: "sel-other-owner", ChineseName: "他项目Owner"})
	viewer := mustUser(domain.User{ID: 2102, StaffID: 2102, LoginName: "sel-viewer", ChineseName: "只读成员"})
	member := mustUser(domain.User{ID: 2103, StaffID: 2103, LoginName: "sel-member", ChineseName: "普通成员"})
	nonMember := mustUser(domain.User{ID: 2104, StaffID: 2104, LoginName: "sel-outsider", ChineseName: "非成员"})

	putProj := func(p domain.Project) {
		if err := f.s.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	putProj(domain.Project{ID: selProj1, Name: "选择项目1", OwnerID: owner.ID, Members: []domain.ProjectMember{
		{UserID: member.ID, Role: domain.ProjectRoleMember},
		{UserID: viewer.ID, Role: domain.ProjectRoleViewer},
	}})
	putProj(domain.Project{ID: selProj2, Name: "选择项目2", OwnerID: otherOwner.ID})

	putSB := func(p domain.SandboxProfile) domain.SandboxProfile {
		if err := f.s.PutSandbox(p); err != nil {
			t.Fatalf("seed sandbox %s: %v", p.ID, err)
		}
		got, ok := f.s.Sandbox(p.ID)
		if !ok {
			t.Fatalf("sandbox %s missing", p.ID)
		}
		return got
	}
	recipe := &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}
	sb := func(id, proj, drv string, shared bool) domain.SandboxProfile {
		p := domain.SandboxProfile{ID: id, Name: id, ProjectID: proj, Driver: drv, Shared: shared}
		if drv == domain.SandboxDriverMicrosandbox || drv == domain.SandboxDriverDocker {
			p.Dockerfile = recipe
		}
		return putSB(p)
	}

	return selFixture{
		f: f, owner: owner, viewer: viewer, member: member, otherOwner: otherOwner, nonMember: nonMember,
		msbA:        sb("sel-msb-a", selProj1, domain.SandboxDriverMicrosandbox, false),
		msbB:        sb("sel-msb-b", selProj1, domain.SandboxDriverMicrosandbox, false),
		docker:      sb("sel-docker", selProj1, domain.SandboxDriverDocker, false),
		native:      sb("sel-native", selProj1, domain.SandboxDriverNative, false),
		sharedMSB:   sb("sel-shared-msb", selProj2, domain.SandboxDriverMicrosandbox, true),
		foreignPriv: sb("sel-foreign-secret", selProj2, domain.SandboxDriverMicrosandbox, false),
	}
}

func selReq(t *testing.T, f cvBHTTPFixture, user domain.User, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		raw = b
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if user.ID != 0 {
		req = authedRequest(t, req, user)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func selLoopBody(id, projectID, sbID string, shared bool) map[string]any {
	return map[string]any{
		"id": id, "name": "LOOP " + id, "projectId": projectID, "shared": shared,
		"sandboxProfileId": sbID, "autoSelectSandbox": false, "revision": 0,
	}
}

func selGetLoopBody(t *testing.T, s *repo.Store, id string) map[string]any {
	t.Helper()
	wf, ok := s.Workflow(id)
	if !ok {
		t.Fatalf("workflow %s missing", id)
	}
	raw, err := json.Marshal(wf)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		t.Fatal("unmarshal map")
	}
	return m
}

func selGetRepoBody(t *testing.T, s *repo.Store, id string) map[string]any {
	t.Helper()
	r, ok := s.Repository(id)
	if !ok {
		t.Fatalf("repository %s missing", id)
	}
	raw, _ := json.Marshal(r)
	var m map[string]any
	json.Unmarshal(raw, &m)
	return m
}

func selDecodeError(t *testing.T, rec *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	var body struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return body.Code, body.Error
}

func selUnshareSandboxDirect(t *testing.T, s *repo.Store, id string) {
	t.Helper()
	p, ok := s.Sandbox(id)
	if !ok {
		t.Fatalf("sandbox %s missing for direct unshare", id)
	}
	p.Shared = false
	raw, _ := json.Marshal(p)
	if err := s.DB.Table("sandboxes").Where("id = ?", p.ID).Update("payload", raw).Error; err != nil {
		t.Fatal(err)
	}
}

func TestFR002LoopAndRepoMicrosandboxSelectionHTTP(t *testing.T) {
	fx := newSelFixture(t)
	t.Run("AC-01 create LOOP with Microsandbox and reopen", func(t *testing.T) {
		body := selLoopBody("sel-loop-ac01", selProj1, fx.msbA.ID, false)
		rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT workflow: %d %s", rec.Code, rec.Body.String())
		}
		stored, ok := fx.f.s.Workflow("sel-loop-ac01")
		if !ok || stored.SandboxProfileID != fx.msbA.ID {
			t.Fatalf("stored sandbox = %+v", stored)
		}
		got := selReq(t, fx.f, domain.User{}, http.MethodGet, "/api/workflows/sel-loop-ac01", nil)
		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), fx.msbA.ID) {
			t.Fatalf("GET workflow echo failed: %d %s", got.Code, got.Body.String())
		}
	})

	t.Run("AC-02 switch LOOP sandbox keeps other config", func(t *testing.T) {
		body := selLoopBody("sel-loop-ac02", selProj1, fx.docker.ID, false)
		body["description"] = "keep my description"
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", body); rec.Code != http.StatusOK {
			t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
		}
		edit := selGetLoopBody(t, fx.f.s, "sel-loop-ac02")
		edit["sandboxProfileId"] = fx.msbA.ID
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", edit); rec.Code != http.StatusOK {
			t.Fatalf("switch: %d %s", rec.Code, rec.Body.String())
		}
		stored, _ := fx.f.s.Workflow("sel-loop-ac02")
		if stored.SandboxProfileID != fx.msbA.ID || stored.Description != "keep my description" || stored.Shared {
			t.Fatalf("unexpected stored after switch: %+v", stored)
		}
	})

	t.Run("AC-03 repository preferred save change clear and reopen", func(t *testing.T) {
		create := map[string]any{"id": "sel-repo-ac03", "projectId": selProj1, "name": "Repo A", "repoUrl": "https://git.example.com/a/ac03", "preferredSandboxId": fx.msbA.ID}
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPost, "/api/repositories", create); rec.Code != http.StatusOK {
			t.Fatalf("create repo: %d %s", rec.Code, rec.Body.String())
		}
		for _, step := range []string{fx.msbB.ID, fx.docker.ID, ""} {
			m := selGetRepoBody(t, fx.f.s, "sel-repo-ac03")
			m["preferredSandboxId"] = step
			if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", m); rec.Code != http.StatusOK {
				t.Fatalf("update preferred %q: %d %s", step, rec.Code, rec.Body.String())
			}
			got := selReq(t, fx.f, domain.User{}, http.MethodGet, "/api/repositories/sel-repo-ac03", nil)
			var stored domain.Repository
			if got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &stored) != nil || stored.PreferredSandboxID != step {
				t.Fatalf("repo echo for %q: %d %s", step, got.Code, got.Body.String())
			}
		}
	})

	t.Run("AC-04 shared foreign microsandbox selectable in both entries", func(t *testing.T) {
		body := selLoopBody("sel-loop-shared-msb", selProj1, fx.sharedMSB.ID, true)
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", body); rec.Code != http.StatusOK {
			t.Fatalf("loop with shared foreign msb: %d %s", rec.Code, rec.Body.String())
		}
		repoBody := map[string]any{"id": "sel-repo-shared-msb", "projectId": selProj1, "name": "Repo Shared", "repoUrl": "https://git.example.com/a/shared-msb", "preferredSandboxId": fx.sharedMSB.ID}
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", repoBody); rec.Code != http.StatusOK {
			t.Fatalf("repo with shared foreign msb: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("AC-05 foreign private ID rejected in both entries without leaking or mutating", func(t *testing.T) {
		loopBody := selLoopBody("sel-loop-ac05", selProj1, fx.msbA.ID, false)
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", loopBody); rec.Code != http.StatusOK {
			t.Fatal("seed loop failed")
		}
		loopBody["sandboxProfileId"] = fx.foreignPriv.ID
		rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", loopBody)
		code, msg := selDecodeError(t, rec)
		if rec.Code == http.StatusOK || code != domain.SandboxReferenceUnavailableCode || strings.Contains(msg, foreignPrivSBName) || strings.Contains(rec.Body.String(), foreignPrivSBName) {
			t.Fatalf("LOOP foreign private rejection wrong: %d %s", rec.Code, rec.Body.String())
		}
		if got, _ := fx.f.s.Workflow("sel-loop-ac05"); got.SandboxProfileID != fx.msbA.ID {
			t.Fatalf("LOOP binding changed after rejected foreign private: %q", got.SandboxProfileID)
		}

		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", map[string]any{"id": "sel-repo-ac05", "projectId": selProj1, "name": "R", "repoUrl": "https://git.example.com/a/ac05", "preferredSandboxId": fx.msbA.ID}); rec.Code != http.StatusOK {
			t.Fatal("seed repo failed")
		}
		rec = selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", map[string]any{"id": "sel-repo-ac05", "projectId": selProj1, "name": "R2", "repoUrl": "https://git.example.com/a/ac05", "preferredSandboxId": fx.foreignPriv.ID})
		code, msg = selDecodeError(t, rec)
		if rec.Code == http.StatusOK || code != domain.SandboxReferenceUnavailableCode || strings.Contains(rec.Body.String(), foreignPrivSBName) {
			t.Fatalf("repo foreign private rejection wrong: %d %s", rec.Code, rec.Body.String())
		}
		if got, _ := fx.f.s.Repository("sel-repo-ac05"); got.PreferredSandboxID != fx.msbA.ID || got.Name != "R" {
			t.Fatalf("repo changed after rejected foreign private: %+v", got)
		}
	})

	t.Run("AC-06 no ready runner still saves microsandbox", func(t *testing.T) {
		var readyCount int64
		fx.f.s.DB.Table("runner_microsandbox").Count(&readyCount)
		body := selLoopBody("sel-loop-ac06", selProj1, fx.msbB.ID, false)
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", body); rec.Code != http.StatusOK {
			t.Fatalf("loop save without ready machine: %d %s", rec.Code, rec.Body.String())
		}
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", map[string]any{"id": "sel-repo-ac06", "projectId": selProj1, "name": "R6", "repoUrl": "https://git.example.com/a/ac06", "preferredSandboxId": fx.msbB.ID}); rec.Code != http.StatusOK {
			t.Fatalf("repo save without ready machine: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("AC-15 LOOP and repo keep distinct sandboxes independently", func(t *testing.T) {
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", selLoopBody("sel-loop-indep", selProj1, fx.msbA.ID, false)); rec.Code != http.StatusOK {
			t.Fatal("seed loop failed")
		}
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", map[string]any{"id": "sel-repo-indep", "projectId": selProj1, "name": "RI", "repoUrl": "https://git.example.com/a/indep", "preferredSandboxId": fx.msbB.ID}); rec.Code != http.StatusOK {
			t.Fatal("seed repo failed")
		}
		lb := selGetLoopBody(t, fx.f.s, "sel-loop-indep")
		lb["description"] = "loop-only"
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", lb); rec.Code != http.StatusOK {
			t.Fatalf("update loop: %s", rec.Body.String())
		}
		rb := selGetRepoBody(t, fx.f.s, "sel-repo-indep")
		rb["name"] = "RI2"
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", rb); rec.Code != http.StatusOK {
			t.Fatalf("update repo: %s", rec.Body.String())
		}
		wf, _ := fx.f.s.Workflow("sel-loop-indep")
		rp, _ := fx.f.s.Repository("sel-repo-indep")
		if wf.SandboxProfileID != fx.msbA.ID || rp.PreferredSandboxID != fx.msbB.ID {
			t.Fatalf("independent bindings clobbered: wf=%s repo=%s", wf.SandboxProfileID, rp.PreferredSandboxID)
		}
	})
}

func TestFR002InvalidSandboxReferenceHTTP(t *testing.T) {
	fx := newSelFixture(t)
	seedShared := fx.sharedMSB

	t.Run("R3.3 LOOP only-other-fields and omitted field blocked until fixed", func(t *testing.T) {
		body := selLoopBody("sel-loop-invalid", selProj1, seedShared.ID, false)
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", body); rec.Code != http.StatusOK {
			t.Fatalf("seed: %s", rec.Body.String())
		}
		selUnshareSandboxDirect(t, fx.f.s, seedShared.ID)

		onlyName := selGetLoopBody(t, fx.f.s, "sel-loop-invalid")
		onlyName["name"] = "尝试改名"
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", onlyName); rec.Code != http.StatusBadRequest {
			t.Fatalf("only-name save must fail: %d %s", rec.Code, rec.Body.String())
		}
		omitted := selGetLoopBody(t, fx.f.s, "sel-loop-invalid")
		delete(omitted, "sandboxProfileId")
		rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", omitted)
		code, _ := selDecodeError(t, rec)
		if rec.Code != http.StatusBadRequest || code != domain.SandboxReferenceUnavailableCode {
			t.Fatalf("omitted sandboxProfileId must fail 400 with code: %d %s", rec.Code, rec.Body.String())
		}
		if got, _ := fx.f.s.Workflow("sel-loop-invalid"); got.Name != "LOOP sel-loop-invalid" || got.SandboxProfileID != seedShared.ID {
			t.Fatalf("original config changed: %+v", got)
		}
		// Explicit repair to AutoSelectSandbox succeeds.
		repair := selGetLoopBody(t, fx.f.s, "sel-loop-invalid")
		repair["autoSelectSandbox"] = true
		delete(repair, "sandboxProfileId")
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", repair); rec.Code != http.StatusOK {
			t.Fatalf("auto repair failed: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("R3.3 repository omitted preferredSandboxId cannot bypass invalid reference", func(t *testing.T) {
		sharedOther := domain.SandboxProfile{ID: "sel-repo-invalid-box", Name: "Repo Invalid Box", ProjectID: selProj2, Driver: domain.SandboxDriverDocker, Shared: true, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}}
		if err := fx.f.s.PutSandbox(sharedOther); err != nil {
			t.Fatal(err)
		}
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", map[string]any{"id": "sel-repo-invalid", "projectId": selProj1, "name": "Orig", "repoUrl": "https://git.example.com/a/invalid", "preferredSandboxId": sharedOther.ID}); rec.Code != http.StatusOK {
			t.Fatal("seed repo failed")
		}
		if err := fx.f.s.DeleteSandbox(sharedOther.ID); err != nil {
			t.Fatal(err)
		}
		omit := selGetRepoBody(t, fx.f.s, "sel-repo-invalid")
		omit["name"] = "改名"
		rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", omit)
		code, _ := selDecodeError(t, rec)
		if rec.Code != http.StatusBadRequest || code != domain.SandboxReferenceUnavailableCode {
			t.Fatalf("repo omitted invalid preferred must fail: %d %s", rec.Code, rec.Body.String())
		}
		if got, _ := fx.f.s.Repository("sel-repo-invalid"); got.Name != "Orig" || got.PreferredSandboxID != sharedOther.ID {
			t.Fatalf("repo changed on failed save: %+v", got)
		}
		clear := selGetRepoBody(t, fx.f.s, "sel-repo-invalid")
		clear["preferredSandboxId"] = ""
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/repositories", clear); rec.Code != http.StatusOK {
			t.Fatalf("clear to follow LOOP failed: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("R3.5 concurrent unshare or delete between read and save rejects whole save", func(t *testing.T) {
		concMSB := domain.SandboxProfile{ID: "sel-conc-msb", Name: "Conc", ProjectID: selProj2, Driver: domain.SandboxDriverMicrosandbox, Shared: true, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}}
		if err := fx.f.s.PutSandbox(concMSB); err != nil {
			t.Fatal(err)
		}
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", selLoopBody("sel-loop-conc", selProj1, concMSB.ID, false)); rec.Code != http.StatusOK {
			t.Fatal("seed loop failed")
		}
		editingSnapshot := selGetLoopBody(t, fx.f.s, "sel-loop-conc")
		editingSnapshot["description"] = "编辑期间的修改"
		// Meanwhile sandbox is unshared (loses cross-project visibility).
		selUnshareSandboxDirect(t, fx.f.s, concMSB.ID)
		rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", editingSnapshot)
		code, _ := selDecodeError(t, rec)
		if rec.Code != http.StatusBadRequest || code != domain.SandboxReferenceUnavailableCode {
			t.Fatalf("concurrent unshare must reject: %d %s", rec.Code, rec.Body.String())
		}
		if got, _ := fx.f.s.Workflow("sel-loop-conc"); got.Description == "编辑期间的修改" {
			t.Fatal("partial edit was written")
		}
	})
}

func TestFR002ShareLinkageHTTP(t *testing.T) {
	fx := newSelFixture(t)
	drivers := []struct {
		name string
		box  domain.SandboxProfile
	}{{"msb", fx.msbA}, {"docker", fx.docker}, {"native", fx.native}}

	// Seed fresh private sandboxes per driver for the 3 scenarios.
	for _, d := range drivers {
		t.Run("R2.1-R2.3 three scenarios confirm share "+d.name, func(t *testing.T) {
			newBox := func(suffix string) domain.SandboxProfile {
				p := d.box
				p.ID, p.Name, p.Shared, p.ProjectID = d.name+"-link-"+suffix, d.name+" box", false, selProj1
				if err := fx.f.s.PutSandbox(p); err != nil {
					t.Fatal(err)
				}
				got, _ := fx.f.s.Sandbox(p.ID)
				return got
			}
			// R2.1 brand-new shared LOOP selecting private sandbox.
			box1 := newBox("r21")
			wf1 := selLoopBody("wf-r21-"+d.name, selProj1, box1.ID, true)
			wf1["confirmShareSandbox"] = true
			if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf1); rec.Code != http.StatusOK {
				t.Fatalf("R2.1: %d %s", rec.Code, rec.Body.String())
			}
			if b, _ := fx.f.s.Sandbox(box1.ID); !b.Shared {
				t.Fatal("R2.1 sandbox not shared")
			}
			rawPayload := ""
			fx.f.s.DB.Table("workflows").Select("payload").Where("id = ?", wf1["id"]).Scan(&rawPayload)
			if strings.Contains(rawPayload, "confirmShareSandbox") {
				t.Fatal("confirmShareSandbox must not be persisted in workflow payload")
			}

			// R2.2 private LOOP becomes shared: unconfirmed 409 then confirmed 200.
			box2 := newBox("r22")
			wf2 := selLoopBody("wf-r22-"+d.name, selProj1, box2.ID, false)
			if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf2); rec.Code != http.StatusOK {
				t.Fatal("R2.2 private create failed")
			}
			wf2 = selGetLoopBody(t, fx.f.s, wf2["id"].(string))
			wf2["shared"] = true
			rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf2)
			code, _ := selDecodeError(t, rec)
			if rec.Code != http.StatusConflict || code != domain.SandboxShareConfirmationRequiredCode {
				t.Fatalf("R2.2 unconfirmed must be 409: %d %s", rec.Code, rec.Body.String())
			}
			wf2["confirmShareSandbox"] = true
			if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf2); rec.Code != http.StatusOK {
				t.Fatalf("R2.2 confirmed: %d %s", rec.Code, rec.Body.String())
			}

			// R2.3 shared LOOP (auto) switches to private sandbox.
			wf3 := selLoopBody("wf-r23-"+d.name, selProj1, "", true)
			wf3["autoSelectSandbox"] = true
			if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf3); rec.Code != http.StatusOK {
				t.Fatal("R2.3 auto create failed")
			}
			box3 := newBox("r23")
			wf3 = selGetLoopBody(t, fx.f.s, wf3["id"].(string))
			wf3["autoSelectSandbox"] = false
			wf3["sandboxProfileId"] = box3.ID
			wf3["confirmShareSandbox"] = true
			if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf3); rec.Code != http.StatusOK {
				t.Fatalf("R2.3 confirmed: %d %s", rec.Code, rec.Body.String())
			}
			if b, _ := fx.f.s.Sandbox(box3.ID); !b.Shared {
				t.Fatal("R2.3 sandbox not shared")
			}
		})
	}

	t.Run("R2.7 already shared or Auto saves without confirm and does not rewrite sandbox", func(t *testing.T) {
		p, _ := fx.f.s.Sandbox(fx.sharedMSB.ID)
		before, _ := json.Marshal(p)
		wf := selLoopBody("wf-already-shared", selProj1, fx.sharedMSB.ID, true)
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf); rec.Code != http.StatusOK {
			t.Fatalf("already-shared LOOP save: %d %s", rec.Code, rec.Body.String())
		}
		afterP, _ := fx.f.s.Sandbox(fx.sharedMSB.ID)
		after, _ := json.Marshal(afterP)
		if string(before) != string(after) {
			t.Fatal("already-shared sandbox rewritten")
		}
		autoWf := selLoopBody("wf-auto-save", selProj1, "", true)
		autoWf["autoSelectSandbox"] = true
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", autoWf); rec.Code != http.StatusOK {
			t.Fatalf("Auto shared LOOP save: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("AC-11 LOOP unshare does not unshare sandbox", func(t *testing.T) {
		wf := selLoopBody("wf-ac11-unshare", selProj1, fx.sharedMSB.ID, true)
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf); rec.Code != http.StatusOK {
			t.Fatal("seed shared loop failed")
		}
		m := selGetLoopBody(t, fx.f.s, "wf-ac11-unshare")
		m["shared"] = false
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", m); rec.Code != http.StatusOK {
			t.Fatalf("LOOP unshare failed: %d %s", rec.Code, rec.Body.String())
		}
		if b, _ := fx.f.s.Sandbox(fx.sharedMSB.ID); !b.Shared {
			t.Fatal("sandbox was unshared when LOOP unshared")
		}
	})

	t.Run("AC-12 unshare referenced sandbox 409 new text and release", func(t *testing.T) {
		box := domain.SandboxProfile{ID: "ac12-box", Name: "AC12 Box", ProjectID: selProj1, Driver: domain.SandboxDriverMicrosandbox, Shared: true, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}}
		if err := fx.f.s.PutSandbox(box); err != nil {
			t.Fatal(err)
		}
		box, _ = fx.f.s.Sandbox(box.ID)
		wf1 := selLoopBody("wf-ac12-ref1", selProj1, box.ID, true)
		wf2 := selLoopBody("wf-ac12-ref2", selProj1, box.ID, true)
		for _, wf := range []map[string]any{wf1, wf2} {
			if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", wf); rec.Code != http.StatusOK {
				t.Fatalf("seed loop failed: %s", rec.Body.String())
			}
		}
		attempt := box
		attempt.Shared = false
		rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/sandboxes", attempt)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409 unsharing referenced sandbox, got %d %s", rec.Code, rec.Body.String())
		}
		_, msg := selDecodeError(t, rec)
		if msg != unshareConflictZh {
			t.Fatalf("unshare message = %q, want %q", msg, unshareConflictZh)
		}
		// Release one LOOP reference; second shared LOOP still blocks (R5.3).
		m1 := selGetLoopBody(t, fx.f.s, "wf-ac12-ref1")
		m1["autoSelectSandbox"] = true
		m1["sandboxProfileId"] = ""
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", m1); rec.Code != http.StatusOK {
			t.Fatalf("release first LOOP reference failed: %s", rec.Body.String())
		}
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/sandboxes", attempt); rec.Code != http.StatusConflict {
			t.Fatalf("still referenced by second shared LOOP, expected 409, got %d", rec.Code)
		}
		// Unshare second LOOP entirely (AC-11), then sandbox unshare succeeds.
		m2 := selGetLoopBody(t, fx.f.s, "wf-ac12-ref2")
		m2["shared"] = false
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/workflows", m2); rec.Code != http.StatusOK {
			t.Fatalf("unshare second LOOP failed: %s", rec.Body.String())
		}
		if rec := selReq(t, fx.f, domain.User{}, http.MethodPut, "/api/sandboxes", attempt); rec.Code != http.StatusOK {
			t.Fatalf("unshare after release failed: %d %s", rec.Code, rec.Body.String())
		}
	})
}

func TestFR002SharePermissionAndAccessControlHTTP(t *testing.T) {
	fx := newSelFixture(t)
	// Global platform-owned private sandbox: visible to all projects via
	// CatalogVisible (ProjectID == ""), so a project writer can select it and
	// attempt to share a LOOP with it, but lacks platform-admin share rights.
	globalPrivate := domain.SandboxProfile{ID: "sel-global-private-sb", Name: "Global Private Box", ProjectID: "", Driver: domain.SandboxDriverDocker, Shared: false, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}}
	if err := fx.f.s.PutSandbox(globalPrivate); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "")

	t.Run("R2.5 no share permission returns exact 403 message and writes nothing", func(t *testing.T) {
		body := selLoopBody("wf-no-share-perm", selProj1, globalPrivate.ID, true)
		body["confirmShareSandbox"] = true
		rec := selReq(t, fx.f, fx.owner, http.MethodPut, "/api/workflows", body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d %s", rec.Code, rec.Body.String())
		}
		_, msg := selDecodeError(t, rec)
		if msg != shareDeniedExact {
			t.Fatalf("message = %q, want %q", msg, shareDeniedExact)
		}
		if b, _ := fx.f.s.Sandbox(globalPrivate.ID); b.Shared {
			t.Fatal("sandbox was shared without permission")
		}
		if _, ok := fx.f.s.Workflow("wf-no-share-perm"); ok {
			t.Fatal("LOOP was saved without share permission")
		}
		// Same-project private sandbox with owner writer permission confirms and saves (auth=true).
		ownBody := selLoopBody("wf-share-perm-ok", selProj1, fx.msbB.ID, true)
		ownBody["confirmShareSandbox"] = true
		if rec := selReq(t, fx.f, fx.owner, http.MethodPut, "/api/workflows", ownBody); rec.Code != http.StatusOK {
			t.Fatalf("owner confirmed share of own project sandbox failed: %d %s", rec.Code, rec.Body.String())
		}
		if b, _ := fx.f.s.Sandbox(fx.msbB.ID); !b.Shared {
			t.Fatal("owner confirmed share did not share own sandbox")
		}
	})

	t.Run("R1.9 viewer, non-member, cross-project and repo permission guards", func(t *testing.T) {
		loop := selLoopBody("wf-perm-target", selProj1, fx.msbA.ID, false)
		if rec := selReq(t, fx.f, fx.owner, http.MethodPut, "/api/workflows", loop); rec.Code != http.StatusOK {
			t.Fatal("owner create failed")
		}
		for _, u := range []domain.User{fx.viewer, fx.nonMember, fx.otherOwner} {
			m := selGetLoopBody(t, fx.f.s, "wf-perm-target")
			m["sandboxProfileId"] = fx.msbB.ID
			if rec := selReq(t, fx.f, u, http.MethodPut, "/api/workflows", m); rec.Code != http.StatusForbidden {
				t.Fatalf("user %d should get 403 editing LOOP, got %d %s", u.ID, rec.Code, rec.Body.String())
			}
		}
		if got, _ := fx.f.s.Workflow("wf-perm-target"); got.SandboxProfileID != fx.msbA.ID {
			t.Fatal("LOOP sandbox modified by unauthorized user")
		}

		// Member (non-viewer) can edit LOOP in project 1, but cannot manage repositories (owner only).
		memberLoop := selGetLoopBody(t, fx.f.s, "wf-perm-target")
		memberLoop["sandboxProfileId"] = fx.msbB.ID
		if rec := selReq(t, fx.f, fx.member, http.MethodPut, "/api/workflows", memberLoop); rec.Code != http.StatusOK {
			t.Fatalf("project member editing LOOP: %d %s", rec.Code, rec.Body.String())
		}
		if rec := selReq(t, fx.f, fx.member, http.MethodPut, "/api/repositories", map[string]any{"id": "repo-perm-deny", "projectId": selProj1, "name": "RP", "repoUrl": "https://git.example.com/a/rp", "preferredSandboxId": fx.msbA.ID}); rec.Code != http.StatusForbidden {
			t.Fatalf("non-owner repo write should be 403, got %d", rec.Code)
		}

		// Cross-project modification of another project's shared LOOP is rejected (even changing projectId).
		sharedLoopBody := selLoopBody("wf-p2-shared-loop", selProj2, fx.sharedMSB.ID, true)
		if rec := selReq(t, fx.f, fx.otherOwner, http.MethodPut, "/api/workflows", sharedLoopBody); rec.Code != http.StatusOK {
			t.Fatal("otherOwner create shared LOOP failed")
		}
		for _, proj := range []string{selProj2, selProj1} {
			hijack := selGetLoopBody(t, fx.f.s, "wf-p2-shared-loop")
			hijack["projectId"] = proj
			hijack["sandboxProfileId"] = fx.msbB.ID
			if rec := selReq(t, fx.f, fx.member, http.MethodPut, "/api/workflows", hijack); rec.Code != http.StatusForbidden {
				t.Fatalf("cross-project LOOP edit (projectId=%s) should be 403, got %d", proj, rec.Code)
			}
		}

		// Repository preferred cannot use privileged sandbox.
		priv := domain.SandboxProfile{ID: "sel-privileged-docker", Name: "Priv Docker", ProjectID: selProj1, Driver: domain.SandboxDriverDocker, Shared: true, Privileged: true, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}}
		if err := fx.f.s.PutSandbox(priv); err != nil {
			t.Fatal(err)
		}
		rec := selReq(t, fx.f, fx.owner, http.MethodPut, "/api/repositories", map[string]any{"id": "repo-priv-sb", "projectId": selProj1, "name": "RP2", "repoUrl": "https://git.example.com/a/rp2", "preferredSandboxId": priv.ID})
		code, _ := selDecodeError(t, rec)
		if rec.Code != http.StatusBadRequest || code != domain.SandboxReferenceUnavailableCode {
			t.Fatalf("privileged repo sandbox should be 400 with code, got %d %s", rec.Code, rec.Body.String())
		}
	})
}
