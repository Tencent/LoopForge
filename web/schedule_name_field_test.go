package web

import (
	"os"
	"strings"
	"testing"
)

func TestScheduleNameFieldShownForDispatch(t *testing.T) {
	html, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	label := strings.Index(string(html), "<label>任务名称</label>")
	if label < 0 {
		t.Fatal("schedule name label not found")
	}
	start := strings.LastIndex(string(html)[:label], "<div")
	end := start + strings.Index(string(html)[start:], ">") + 1
	tag := string(html)[start:end]
	if strings.Contains(tag, "data-schedule-kind") || strings.Contains(tag, "hidden") {
		t.Fatalf("schedule name field is still limited to the AI task form: %s", tag)
	}

	js, err := os.ReadFile("app/sync-schedule.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), "f.elements.name.required=true;") {
		t.Fatal("the schedule name field must be required for both task kinds")
	}
	if strings.Contains(string(js), "f.elements.name.required=kind==='assistant'") {
		t.Fatal("the schedule name field must not be required only for AI tasks")
	}
}
