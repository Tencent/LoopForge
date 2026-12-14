package repo

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

	"agentflow/internal/domain"

	"gorm.io/gorm/schema"
)

// Verify the actual names GORM resolves, including custom TableName methods.
func TestSchemaOwnership(t *testing.T) {
	var cache sync.Map
	seen := map[string]string{}
	var out, contract bytes.Buffer
	fmt.Fprint(&out, "# 数据库模型归属\n\n按增量建表顺序列出 GORM 管理的表。列数来自模型定义，另行执行的 SQL 生成列和历史表不在此表中。\n\n| 序号 | 模块 | 表 | 列数 | 主键 |\n|---:|---|---|---:|---|\n")
	for _, group := range schemaGroups() {
		if group.owner == "" || len(group.rows) == 0 {
			t.Fatal("empty module")
		}
		for _, model := range group.rows {
			m, err := schema.Parse(model, &cache, schema.NamingStrategy{})
			if err != nil {
				t.Fatal(err)
			}
			if other, ok := seen[m.Table]; ok {
				t.Fatalf("table %s registered by %s and %s", m.Table, other, group.owner)
			}
			seen[m.Table] = group.owner
			// Names only. This file cannot execute DDL and never contains row values.
			specs := append([]string{}, m.DBNames...)
			if len(m.PrimaryFieldDBNames) > 0 {
				specs = append(specs, "@primary=0,"+strings.Join(m.PrimaryFieldDBNames, ","))
			}
			for _, idx := range m.ParseIndexes() {
				nonUnique := "1"
				if idx.Class == "UNIQUE" {
					nonUnique = "0"
				}
				cols := []string{nonUnique}
				for _, f := range idx.Fields {
					if f.DBName == "" || f.Expression != "" {
						t.Fatalf("index %s requires a reviewed schema check", idx.Name)
					}
					cols = append(cols, f.DBName)
				}
				specs = append(specs, "@"+idx.Name+"="+strings.Join(cols, ","))
			}
			sort.Strings(specs)
			fmt.Fprintln(&contract, strings.ToLower(m.Table+" "+strings.Join(specs, " ")))
			fmt.Fprintf(&out, "| %d | %s | %s | %d | %v |\n", len(seen), group.owner, m.Table, len(m.DBNames), m.PrimaryFieldDBNames)
		}
	}
	checkSchemaFile(t, "../../docs/schema-ownership.zh-CN.md", out.Bytes())
	checkSchemaFile(t, "../../migrations/runtime-schema.txt", contract.Bytes())
}

func checkSchemaFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if os.Getenv("LOOPFORGE_UPDATE_SCHEMA_DOC") == "1" {
		if err := os.WriteFile(path, content, 0644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatal("review schema changes and regenerate with LOOPFORGE_UPDATE_SCHEMA_DOC=1 go test -run ^TestSchemaOwnership$ ./internal/repo")
	}
}

func TestVisibleRepositoryProjection(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, id := range []string{"one", "two", "shared", "mismatch"} {
		physical, encoded := id, id
		if id == "shared" {
			physical, encoded = "", ""
		}
		if id == "mismatch" {
			physical, encoded = "one", "two"
		}
		err = s.DB.Create(&repositoryRow{ID: "test-" + id, ProjectID: physical, Name: id, Payload: mustJSON(domain.Repository{ID: "test-" + id, ProjectID: encoded, Name: id})}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		scope      map[string]bool
		restricted bool
		count      int
	}{{nil, true, 1}, {map[string]bool{"one": true, "two": false}, true, 2}, {nil, false, 4}} {
		count := 0
		for _, v := range s.VisibleRepositories(tc.scope, tc.restricted) {
			if len(v.ID) > 5 && v.ID[:5] == "test-" {
				count++
			}
		}
		if count != tc.count {
			t.Fatalf("%+v: got %d", tc, count)
		}
	}
}
