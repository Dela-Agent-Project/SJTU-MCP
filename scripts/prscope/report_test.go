package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDeclaration(t *testing.T) {
	const body = "说明\r\n```yaml\r\nservices: [teaching]\r\nroles: [teacher]\r\nchanges: []\r\n```\r\n```text\noutput\n```"
	d, err := parseDeclaration(body)
	if err != nil || !slices.Equal(d.Services, []string{"teaching"}) || !slices.Equal(d.Roles, []string{"teacher"}) || len(d.Changes) != 0 {
		t.Fatalf("%+v %v", d, err)
	}
	marked := strings.Replace(body, "```yaml", "```yaml sjtu-scope", 1)
	const config = "```yaml\nkey: unrelated\n```"
	for _, text := range []string{config + "\n" + marked, marked + "\n" + config} {
		got, err := parseDeclaration(text)
		if err != nil || !slices.Equal(got.Services, d.Services) {
			t.Fatalf("%+v %v", got, err)
		}
	}
	for _, bad := range []string{"", body + "\n" + body,
		marked + "\n" + marked,
		strings.Replace(marked, "changes", "change", 1) + "\n" + body,
		strings.Replace(body, "changes", "change", 1),
		strings.Replace(body, "changes: []", "changes: null", 1),
		strings.Replace(body, "changes: []", "changes: [null]", 1),
		strings.Replace(body, "changes: []", "changes: [true]", 1),
		strings.Replace(body, "changes: []", "changes: []\n---\nchanges: []", 1),
		strings.Replace(body, "changes: []", "changes: []\nroles: []", 1),
		strings.Replace(body, "teacher]", "teacher, teacher]", 1),
		strings.Replace(body, "teacher]", "unknown]", 1),
		strings.Replace(body, "changes: []", "changes: ['$(secret)']", 1),
	} {
		if _, err := parseDeclaration(bad); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("accepted invalid declaration or leaked body: %v", err)
		}
	}
	template, err := os.ReadFile("../../.github/pull_request_template.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseDeclaration(string(template) + "\n" + config); err != nil {
		t.Fatal("PR template needs a marked scope", err)
	}
}

func scanFixture(t *testing.T, data map[string]string) snapshot {
	t.Helper()
	files := fstest.MapFS{"internal/services/empty.go": {Data: []byte("package services")}}
	for path, text := range data {
		files[path] = &fstest.MapFile{Data: []byte(text)}
	}
	got, err := scan(files)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestServiceImpact(t *testing.T) {
	const prefix = "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/"
	files := map[string]string{
		"testdata/tools/graduate.json":           `{"public":true,"tools":[{"name":"list_graduate","readOnly":true}]}`,
		"testdata/tools/notices.json":            `{"public":true,"tools":[{"name":"list_notices","readOnly":true}]}`,
		"testdata/tools/teaching.json":           `{"public":false,"tools":[{"name":"get_schedule","readOnly":true,"roles":["teacher"]}]}`,
		"internal/services/notices/aggregate.go": "package notices\nimport g \"" + prefix + "graduate\"",
		"internal/services/graduate/basic.go":    "package graduate\nimport \"" + prefix + "shared\"",
	}
	before := scanFixture(t, files)
	delete(files, "internal/services/notices/aggregate.go")
	after := scanFixture(t, files)
	r := compare(before, after, []string{"internal/services/shared/helper.go", "internal/cli/teaching_test.go", "internal/core/store.go", ".github/workflows/check.yml"})
	if r.direct.list() != "teaching" || r.indirect.list() != "graduate、notices" || len(r.roles) != 3 || len(r.review) != 3 {
		t.Fatal(r.summary())
	}
	r = compare(before, after, []string{"internal/services/graduate/basic.go"})
	if r.direct.list() != "graduate" || r.indirect.list() != "notices" || len(r.roles) != 0 {
		t.Fatal(r.summary())
	}
	r.check(declaration{Services: []string{"graduate"}})
	if len(r.issues) != 0 {
		t.Fatal(r.summary())
	}
	r = compare(before, after, []string{"internal/services/teaching/teacher_timetable.go", "internal/mcpserver/graduate.go"})
	if r.roles.list() != "teacher" || r.direct.list() != "graduate、teaching" || len(r.indirect) != 0 {
		t.Fatal(r.summary())
	}
}

func TestGlobalImpact(t *testing.T) {
	s := scanFixture(t, map[string]string{
		"testdata/tools/news.json":     `{"public":true,"tools":[{"name":"list_news","readOnly":true}]}`,
		"testdata/tools/share.json":    `{"tools":[{"name":"purchase","destructive":true}]}`,
		"testdata/tools/teaching.json": `{"tools":[{"name":"classes","readOnly":true,"roles":["teacher"]}]}`,
	})
	for _, file := range []string{
		"internal/core/store.go", "internal/services/client.go", "internal/cli/cli.go",
		"internal/mcpserver/server.go", "cmd/sjtu-mcp/main.go", "internal/services/unknown/handler.go",
		"internal/cli/other.go", "internal/newmodule/helper.go", "go.mod",
	} {
		r := compare(s, s, []string{file})
		r.check(declaration{})
		if len(r.issues) > 0 || !strings.Contains(r.summary(), "全局影响") || len(r.roles) != 3 ||
			r.indirect.list() != s.services.list() || !r.review["含写入或其他副作用的服务（share）"] {
			t.Error(file, r.summary())
		}
	}
	r := compare(s, s, []string{"internal/cli/cli.go", "internal/services/teaching/teacher_timetable.go"})
	r.check(declaration{Services: []string{"teaching"}, Roles: []string{"teacher"}})
	if len(r.issues) > 0 || len(r.roles) != 3 || r.indirect.list() != "news、share" {
		t.Fatal(r.summary())
	}
	r = compare(s, s, []string{"internal/core/store_test.go", "internal/services/README.md", "scripts/prscope/main.go"})
	if r.global || len(r.roles) > 0 || len(r.indirect) > 0 {
		t.Fatal(r.summary())
	}
}

func TestExtraEntryImports(t *testing.T) {
	const prefix = "github.com/Dela-Agent-Project/sjtu-mcp/internal/services/"
	files := map[string]string{
		"testdata/tools/news.json":      `{"public":true,"tools":[{"name":"list_news","readOnly":true}]}`,
		"testdata/tools/bus.json":       `{"public":true,"tools":[{"name":"bus","readOnly":true}]}`,
		"testdata/tools/teaching.json":  `{"tools":[{"name":"classes","readOnly":true,"roles":["teacher"]}]}`,
		"internal/services/bus/data.go": "package bus\nimport \"" + prefix + "campuslife\"",
		"internal/cli/bus.go":           "package cli\nimport t \"" + prefix + "teaching\"",
	}
	before := scanFixture(t, files)
	delete(files, "internal/cli/bus.go")
	files["internal/mcpserver/bus.go"] = "package mcpserver\nimport \"" + prefix + "news\""
	after := scanFixture(t, files)
	r := compare(before, after, []string{"internal/cli/bus.go", "internal/mcpserver/bus.go"})
	r.check(declaration{Services: []string{"bus"}})
	if r.indirect.list() != "news、teaching" || len(r.roles) != 3 || len(r.issues) != 0 {
		t.Fatal(r.summary())
	}
	r = compare(before, after, []string{"internal/services/campuslife/data.go"})
	r.check(declaration{})
	if r.global || r.indirect.list() != "bus" || len(r.issues) != 0 {
		t.Fatal(r.summary())
	}
}

func TestEntryPoints(t *testing.T) {
	s := snapshot{services: names{"news": true, "notices": true, "logistics": true, "teaching": true}}
	r := compare(s, s, []string{"internal/cli/news.go", "internal/cli/notices.go"})
	if r.direct.list() != "news、notices" || r.indirect.list() != "logistics" {
		t.Fatal(r.summary())
	}
	for file, want := range map[string]string{
		"grades.go": "student", "catalog.go": "student、teacher",
		"graduate_exams.go": "graduate、student", "teacher_timetable_test.go": "teacher",
		"teacher_and_student.go": "graduate、student、teacher",
	} {
		r := compare(s, s, []string{serviceDir + "teaching/" + file})
		if r.roles.list() != want {
			t.Errorf("%s: got %s, want %s", file, r.roles.list(), want)
		}
	}
}

func TestToolChanges(t *testing.T) {
	before := scanFixture(t, map[string]string{
		"testdata/tools/teaching.json": `{"public":false,"tools":[{"name":"classes","roles":["student"],"readOnly":true},{"name":"grades","inputSchema":{"type":"object"}}]}`,
		"testdata/tools/old.json":      `{"public":true,"tools":[{"name":"old_tool","readOnly":true}]}`,
	})
	after := scanFixture(t, map[string]string{
		"testdata/tools/teaching.json": `{"public":false,"tools":[{"name":"classes","roles":["student","teacher"],"readOnly":true},{"name":"grades","inputSchema":{"type":"object","required":["week"]}}]}`,
		"testdata/tools/share.json":    `{"public":false,"tools":[{"name":"purchase","destructive":true}]}`,
	})
	r := compare(before, after, []string{"internal/services/old/removed.go"})
	if r.added.list() != "purchase" || r.changed.list() != "classes、grades" || r.removed.list() != "old_tool" || r.roles.list() != "student、teacher" || !r.review["写入或有副作用的工具"] {
		t.Fatal(r.summary())
	}
	r.check(declaration{Services: []string{"teaching", "share", "old"}, Roles: []string{"student", "teacher"}, Changes: []string{"purchase", "grades", "classes", "old_tool"}})
	if len(r.issues) != 0 {
		t.Fatal(r.summary())
	}
	r.check(declaration{Services: []string{"share", "teaching"}, Roles: []string{"teacher"}, Changes: []string{"purchase", "grades", "classes", "unexpected"}})
	for _, problem := range []string{"服务漏报 old", "身份漏报 student", "工具漏报 old_tool", "工具声明多出 unexpected"} {
		if !r.issues[problem] {
			t.Error(problem, r.summary())
		}
	}
	first := compare(scanFixture(t, nil), after, nil)
	if len(first.issues) == 0 || len(first.added) != 0 {
		t.Fatal(first.summary())
	}
}

func TestToolSchemaAndTitle(t *testing.T) {
	const file = "testdata/tools/news.json"
	before := scanFixture(t, map[string]string{file: `{"public":true,"tools":[
		{"name":"a","title":"Previous"},
		{"name":"b","outputSchema":{"properties":{"count":{"type":"string"}}}},
		{"name":"c","inputSchema":{"type":"object","required":["week"]}}
	]}`})
	after := scanFixture(t, map[string]string{file: `{"public":true,"tools":[
		{"name":"c","inputSchema": { "required": [ "week" ], "type": "object" }},
		{"name":"b","outputSchema":{"properties":{"count":{"type":"number"}}}},
		{"name":"a","title":"New"}
	]}`})
	if r := compare(before, after, []string{file}); r.changed.list() != "a、b" {
		t.Fatal(r.summary())
	}
}
