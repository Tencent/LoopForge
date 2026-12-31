package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func TestSortAssistantReferencesOrdersByNameTypeID(t *testing.T) {
	refs := []domain.AssistantReference{
		{Type: "skill", ID: "b", Name: "deploy"},
		{Type: "agent", ID: "z", Name: "deploy"},
		{Type: "skill", ID: "a", Name: "deploy"},
		{Type: "agent", ID: "x", Name: "build"},
	}
	sortAssistantReferences(refs)
	got := []string{}
	for _, ref := range refs {
		got = append(got, ref.Name+"/"+ref.Type+"/"+ref.ID)
	}
	want := []string{"build/agent/x", "deploy/agent/z", "deploy/skill/a", "deploy/skill/b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestPageAssistantReferencesClampsOffsetAndReportsNext(t *testing.T) {
	refs := make([]domain.AssistantReference, 5)
	for i := range refs {
		refs[i].ID = string(rune('a' + i))
	}
	cases := []struct {
		offset, size int
		ids          string
		next         int
	}{
		{offset: 0, size: 2, ids: "ab", next: 2},
		{offset: 2, size: 2, ids: "cd", next: 4},
		{offset: 4, size: 2, ids: "e", next: 0},
		{offset: -3, size: 2, ids: "ab", next: 2},
		{offset: 9, size: 2, ids: "", next: 0},
		{offset: 0, size: 5, ids: "abcde", next: 0},
	}
	for _, tc := range cases {
		page, next := pageAssistantReferences(refs, tc.offset, tc.size)
		ids := ""
		for _, ref := range page {
			ids += ref.ID
		}
		if page == nil || ids != tc.ids || next != tc.next {
			t.Fatalf("offset=%d size=%d: ids=%q next=%d nil=%v, want ids=%q next=%d", tc.offset, tc.size, ids, next, page == nil, tc.ids, tc.next)
		}
	}
}

// The global picker must return sorted pages of workbenchReferencePageSize
// items and hand out the next offset until the last page.
func TestWorkbenchReferencesGlobalScopeReturnsSortedPages(t *testing.T) {
	h, u := workbenchFixture(t)
	const total = workbenchReferencePageSize + 5
	// Agents and skills interleave by name, so the merged list is only in
	// order if the handler sorts it after collecting every type.
	for i := total - 1; i >= 0; i-- {
		name := fmt.Sprintf("pagecase-%02d", i)
		var err error
		if i%2 == 0 {
			err = h.repo.PutAgent(domain.AgentDefinition{ID: name, ProjectID: "workbench", Name: name})
		} else {
			err = h.repo.PutSkill(domain.SkillDefinition{ID: name, ProjectID: "workbench", Name: name})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	page := func(offset int) ([]domain.AssistantReference, int) {
		t.Helper()
		c, rec := workbenchContext(u, "GET", fmt.Sprintf("/api/assistant/references?scope=all&q=pagecase&offset=%d", offset), bytes.NewBuffer(nil))
		h.workbenchReferences(c)
		var result struct {
			Items      []domain.AssistantReference `json:"items"`
			NextOffset int                         `json:"nextOffset"`
		}
		if rec.Code != 200 {
			t.Fatalf("offset=%d status=%d %s", offset, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Items, result.NextOffset
	}
	ids := func(refs []domain.AssistantReference) []string {
		out := []string{}
		for _, ref := range refs {
			out = append(out, ref.ID)
		}
		return out
	}
	want := func(from, to int) []string {
		out := []string{}
		for i := from; i < to; i++ {
			out = append(out, fmt.Sprintf("pagecase-%02d", i))
		}
		return out
	}
	items, next := page(0)
	if got := ids(items); !reflect.DeepEqual(got, want(0, workbenchReferencePageSize)) || next != workbenchReferencePageSize {
		t.Fatalf("first page = %v next=%d", got, next)
	}
	items, next = page(next)
	if got := ids(items); !reflect.DeepEqual(got, want(workbenchReferencePageSize, total)) || next != 0 {
		t.Fatalf("last page = %v next=%d", got, next)
	}
}

// Searching the picker for "SOP" (the LOOPs' former name), "LOOP" or "流程"
// must list the visible LOOPs even though their names contain none of those
// words, without leaking another project's private LOOP or unrelated objects.
func TestWorkbenchReferencesKindQueryListsWorkflows(t *testing.T) {
	h, u := workbenchFixture(t)
	if err := h.repo.PutProject(domain.Project{ID: "other", Name: "Other", OwnerID: u.ID}); err != nil {
		t.Fatal(err)
	}
	for _, wf := range []domain.WorkflowDefinition{
		{ID: "kind-backend", Name: "后端交付", ProjectID: "workbench"},
		{ID: "kind-review", Name: "需求评审", ProjectID: "workbench"},
		{ID: "kind-other", Name: "别的项目交付", ProjectID: "other"},
	} {
		if err := h.repo.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.repo.PutAgent(domain.AgentDefinition{ID: "kind-agent", ProjectID: "workbench", Name: "评审角色"}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"SOP", "sop", "loops", "%E6%B5%81%E7%A8%8B", "%20Sop%20"} {
		c, rec := workbenchContext(u, "GET", "/api/assistant/references?projectId=workbench&q="+q, bytes.NewBuffer(nil))
		h.workbenchReferences(c)
		if rec.Code != 200 {
			t.Fatalf("q=%s: status=%d %s", q, rec.Code, rec.Body.String())
		}
		var out []domain.AssistantReference
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, ref := range out {
			if ref.Type != "sop" {
				t.Fatalf("q=%s returned a non-LOOP reference: %+v", q, ref)
			}
			got[ref.ID] = true
		}
		if !got["kind-backend"] || !got["kind-review"] || got["kind-other"] {
			t.Fatalf("q=%s LOOPs = %v", q, got)
		}
	}
	c, rec := workbenchContext(u, "GET", "/api/assistant/references?projectId=workbench&type=agent&q=sop", bytes.NewBuffer(nil))
	h.workbenchReferences(c)
	if rec.Code != 200 || rec.Body.String() != "[]" {
		t.Fatalf("typed agent lookup for sop = %d %s", rec.Code, rec.Body.String())
	}
}

// The chat confirmation card names one ID at a time with type+q. The lookup
// must find that object in the project (and built-in/shared LOOPs) and not
// leak other kinds or other projects' private objects.
func TestWorkbenchReferencesTypedLookupNamesOneObject(t *testing.T) {
	h, u := workbenchFixture(t)
	if err := h.repo.PutProject(domain.Project{ID: "other", Name: "Other", OwnerID: u.ID}); err != nil {
		t.Fatal(err)
	}
	for _, wf := range []domain.WorkflowDefinition{
		{ID: "sop-lookup-1", Name: "后端交付 LOOP", ProjectID: "workbench"},
		{ID: "sop-lookup-2", Name: "别的项目 LOOP", ProjectID: "other"},
	} {
		if err := h.repo.PutWorkflow(wf); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.repo.PutAgent(domain.AgentDefinition{ID: "sop-lookup-1-agent", ProjectID: "workbench", Name: "同名前缀角色"}); err != nil {
		t.Fatal(err)
	}
	lookup := func(typ, q string) []domain.AssistantReference {
		t.Helper()
		c, rec := workbenchContext(u, "GET", "/api/assistant/references?projectId=workbench&type="+typ+"&q="+q, bytes.NewBuffer(nil))
		h.workbenchReferences(c)
		if rec.Code != 200 {
			t.Fatalf("%s %s: status=%d %s", typ, q, rec.Code, rec.Body.String())
		}
		var out []domain.AssistantReference
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	got := lookup("sop", "sop-lookup-1")
	if len(got) != 1 || got[0].Type != "sop" || got[0].ID != "sop-lookup-1" || got[0].Name != "后端交付 LOOP" {
		t.Fatalf("sop lookup = %+v", got)
	}
	if got := lookup("sop", "sop-lookup-2"); len(got) != 0 {
		t.Fatalf("another project's private LOOP leaked: %+v", got)
	}
	if got := lookup("agent", "sop-lookup-1"); len(got) != 1 || got[0].Type != "agent" {
		t.Fatalf("agent lookup = %+v", got)
	}
}

func TestReferencePickerMembershipReads(t *testing.T) {
	h, u := workbenchFixture(t)
	measure := func(query string) int {
		t.Helper()
		log := &sessionListQueryLog{Interface: h.repo.DB.Logger}
		h.repo.DB.Logger = log
		defer func() { h.repo.DB.Logger = log.Interface }()
		c, w := workbenchContext(u, "GET", "/api/assistant/references?type=sop&"+query, bytes.NewBuffer(nil))
		h.workbenchReferences(c)
		if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte("hidden-sop")) {
			t.Fatalf("unexpected reference response %d", w.Code)
		}
		return len(log.queries)
	}
	one := []int{measure("projectId=workbench"), measure("scope=all")}
	for i := 1; i <= 24; i++ {
		id := fmt.Sprintf("workspace-%d", i)
		if err := h.repo.PutProject(domain.Project{ID: id, Name: id, OwnerID: u.ID + 1}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.repo.PutWorkflow(domain.WorkflowDefinition{ID: "hidden-sop", Name: "hidden-sop", ProjectID: "workspace-1"}); err != nil {
		t.Fatal(err)
	}
	many := []int{measure("projectId=workbench"), measure("scope=all")}
	t.Logf("picker queries [scoped, global], 1 to 25 projects: %v -> %v", one, many)
	if !reflect.DeepEqual(many, one) {
		t.Fatal("picker reread memberships per project")
	}
}

func TestReferencePickerRefusesIncompleteRoster(t *testing.T) {
	h, u := workbenchFixture(t)
	const name = "picker-membership-failure"
	queries := h.repo.DB.Callback().Query()
	if err := queries.Before("gorm:query").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table == "project_members" {
			tx.AddError(errors.New("unavailable"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { queries.Remove(name) })
	if len(h.repo.Projects()) != 0 {
		t.Fatal("partial memberships escaped through the compatibility list")
	}
	c, w := workbenchContext(u, "GET", "/api/assistant/references?scope=all&type=sop", bytes.NewBuffer(nil))
	h.workbenchReferences(c)
	if w.Code != 503 {
		t.Fatalf("expected an unavailable directory, got %d", w.Code)
	}
}
