package main

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type names map[string]bool

func (s names) add(values ...string) {
	for _, v := range values {
		s[v] = true
	}
}

func (s names) list() string {
	if len(s) == 0 {
		return "无"
	}
	return strings.Join(slices.Sorted(maps.Keys(s)), "、")
}

var teachingRoles = []string{"student", "graduate", "teacher"}

// Fields correspond to testdata/tools/<service>.json. Tool order and JSON
// whitespace are irrelevant, but moving a tool to another service is a change.
type tool struct {
	Name, Title, Description         string
	InputSchema, OutputSchema        map[string]any
	Roles                            []string
	ReadOnly, Destructive, OpenWorld bool
	service                          string
	public                           bool
}

type snapshot struct {
	services     names
	tools        map[string]tool
	users        map[string]names
	entryImports map[string]names
}

const serviceDir = "internal/services/"
const fixtures = "testdata/tools/"

func entryPoint(file string) bool {
	return path.Dir(file) == "internal/cli" || path.Dir(file) == "internal/mcpserver"
}

func fileID(file string) string {
	return strings.TrimSuffix(strings.TrimSuffix(file, ".go"), "_test")
}

func scan(root fs.FS) (snapshot, error) {
	s := snapshot{names{}, map[string]tool{}, map[string]names{}, map[string]names{}}
	files, err := fs.Glob(root, fixtures+"*.json")
	if err != nil {
		return s, err
	}
	for _, file := range files {
		raw, err := fs.ReadFile(root, file)
		if err != nil {
			return s, err
		}
		var c struct {
			Public bool
			Tools  []tool
		}
		if err := json.Unmarshal(raw, &c); err != nil {
			return s, fmt.Errorf("%s: %w", file, err)
		}
		id := strings.TrimSuffix(path.Base(file), ".json")
		if !identifier.MatchString(id) || len(c.Tools) == 0 {
			return s, fmt.Errorf("invalid service contract: %s", file)
		}
		s.services.add(id)
		for _, t := range c.Tools {
			if _, exists := s.tools[t.Name]; exists || !identifier.MatchString(t.Name) {
				return s, fmt.Errorf("invalid or duplicate tool in %s", file)
			}
			for _, role := range t.Roles {
				if !slices.Contains(teachingRoles, role) {
					return s, fmt.Errorf("unknown role in %s", file)
				}
			}
			t.service, t.public = id, c.Public
			s.tools[t.Name] = t
		}
	}
	// Parse imports, never run PR packages. Include both sides of the diff so
	// removing the last use of a dependency still selects its previous users.
	err = fs.WalkDir(root, "internal", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" || (path.Dir(file) == "internal" &&
				file != "internal/services" && file != "internal/cli" && file != "internal/mcpserver") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		user, _, ok := strings.Cut(strings.TrimPrefix(file, serviceDir), "/")
		if id := fileID(path.Base(file)); entryPoint(file) && s.services[id] {
			user = id
			s.entryImports[file] = names{}
		} else if !strings.HasPrefix(file, serviceDir) || !ok {
			return nil
		}
		raw, err := fs.ReadFile(root, file)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, raw, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			relative, local := strings.CutPrefix(p, "github.com/Dela-Agent-Project/sjtu-mcp/"+serviceDir)
			if !local {
				continue
			}
			dep, _, _ := strings.Cut(relative, "/")
			if dep == user {
				continue
			}
			if deps := s.entryImports[file]; deps != nil && s.services[dep] {
				deps.add(dep)
			}
			if s.users[dep] == nil {
				s.users[dep] = names{}
			}
			s.users[dep].add(user)
		}
		return nil
	})
	return s, err
}

type report struct {
	direct, indirect        names
	directRoles, roles      names
	global                  bool
	added, changed, removed names
	review, issues          names
}

func compare(old, cur snapshot, files []string) report {
	r := report{
		direct: names{}, indirect: names{}, directRoles: names{},
		added: names{}, changed: names{}, removed: names{}, review: names{}, issues: names{},
	}
	known := func(id string) bool { return old.services[id] || cur.services[id] }
	affected := names{}
	for _, file := range files {
		production := !strings.HasSuffix(file, "_test.go") && !strings.HasSuffix(file, ".md") && !strings.Contains(file, "/testdata/")
		common := func(label string) {
			r.review.add(label)
			if production {
				r.global = true
			}
		}
		switch {
		case strings.HasPrefix(file, fixtures):
			id := strings.TrimSuffix(path.Base(file), ".json")
			if known(id) {
				r.direct.add(id)
			} else {
				r.review.add("工具基准目录")
			}
		case strings.HasPrefix(file, serviceDir):
			id, sub, ok := strings.Cut(strings.TrimPrefix(file, serviceDir), "/")
			if !ok {
				common("服务公共入口")
				continue
			}
			switch {
			case known(id):
				r.direct.add(id)
			case id == "shared", id == "account", id == "campuslife", id == "servicetest":
				r.review.add("服务共用包（" + id + "）")
			default:
				common("未登记的服务模块")
			}
			if production {
				affected.add(id)
			}
			if id == "teaching" {
				// Narrow the scope only for known role-specific implementations.
				switch fileID(sub) {
				case "teacher_timetable":
					r.directRoles.add("teacher")
				case "graduate_exams", "graduate_timetable":
					r.directRoles.add("graduate", "student")
				case "grades":
					r.directRoles.add("student")
				case "catalog":
					r.directRoles.add("student", "teacher")
				default:
					r.directRoles.add(teachingRoles...)
				}
			}
		case entryPoint(file):
			id := fileID(path.Base(file))
			if known(id) {
				r.direct.add(id)
				if id == "teaching" {
					r.directRoles.add(teachingRoles...)
				}
				maps.Copy(r.indirect, old.entryImports[file])
				maps.Copy(r.indirect, cur.entryImports[file])
				// The news command also dispatches "recent" and "logistics".
				if file == "internal/cli/news.go" {
					for _, sub := range []string{"notices", "logistics"} {
						if known(sub) {
							r.indirect.add(sub)
						}
					}
				}
			} else {
				common("命令行或 MCP 公共入口")
			}
		case strings.HasPrefix(file, "internal/webview/"), strings.HasPrefix(file, "internal/core/"):
			common("登录、凭据或程序核心")
		case strings.HasPrefix(file, "internal/agents/"), strings.HasPrefix(file, "internal/gui/"):
			common("桌面端或 Agent 配置")
		case file == "go.mod", file == "go.sum":
			common("项目依赖")
		case strings.HasPrefix(file, ".github/"), strings.HasPrefix(file, "scripts/"), file == "mygo.json":
			r.review.add("检查规则、依赖或发布流程")
		case strings.HasPrefix(file, "internal/"), strings.HasPrefix(file, "cmd/"), strings.HasSuffix(file, ".go"):
			common("其他程序入口或公共文件")
		case !strings.HasSuffix(file, ".md"):
			r.review.add("其他公共文件")
		}
	}
	queue := slices.Collect(maps.Keys(affected))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, users := range []names{old.users[id], cur.users[id]} {
			for user := range users {
				if known(user) {
					r.indirect.add(user)
				}
				if affected[user] {
					continue
				}
				affected.add(user)
				queue = append(queue, user)
			}
		}
	}
	r.compareTools(old, cur)
	if r.global {
		maps.Copy(r.indirect, old.services)
		maps.Copy(r.indirect, cur.services)
	}
	r.roles = maps.Clone(r.directRoles)
	if r.global || r.indirect["teaching"] {
		r.roles.add(teachingRoles...)
	}
	for id := range r.direct {
		delete(r.indirect, id)
	}
	// A change to an implementation may affect writes even when its public
	// contract is unchanged. Report these services separately for reviewers.
	writes := names{}
	for _, state := range []snapshot{old, cur} {
		for _, t := range state.tools {
			if (r.direct[t.service] || r.indirect[t.service]) && (!t.ReadOnly || t.Destructive) {
				writes.add(t.service)
			}
		}
	}
	if len(writes) > 0 {
		r.review.add("含写入或其他副作用的服务（" + writes.list() + "）")
	}
	return r
}

func (r report) compareTools(old, cur snapshot) {
	if len(old.tools) == 0 {
		r.issues.add("目标分支尚无工具基准，首次建立的清单请人工核对")
		return
	}
	all := names{}
	for name := range old.tools {
		all.add(name)
	}
	for name := range cur.tools {
		all.add(name)
	}
	for name := range all {
		a, b := old.tools[name], cur.tools[name]
		switch {
		case a.Name == "":
			r.added.add(name)
		case b.Name == "":
			r.removed.add(name)
		case !reflect.DeepEqual(a, b):
			r.changed.add(name)
		default:
			continue
		}
		for _, t := range []tool{a, b} {
			if t.Name == "" {
				continue
			}
			r.direct.add(t.service)
			if t.service == "teaching" {
				r.directRoles.add(t.Roles...)
			}
			if !t.public {
				r.review.add("账号工具变更")
			}
			if !t.ReadOnly || t.Destructive {
				r.review.add("写入或有副作用的工具")
			}
		}
	}
}

func (r report) check(d declaration) {
	check := func(label string, declared []string, groups ...names) {
		want := names{}
		for _, g := range groups {
			maps.Copy(want, g)
		}
		for _, v := range declared {
			if !want[v] {
				r.issues.add(label + "声明多出 " + v)
			}
			delete(want, v)
		}
		if len(want) > 0 {
			r.issues.add(label + "漏报 " + want.list())
		}
	}
	check("服务", d.Services, r.direct)
	check("身份", d.Roles, r.directRoles)
	check("工具", d.Changes, r.added, r.changed, r.removed)
}

func (r report) summary() string {
	var b strings.Builder
	b.WriteString("## PR 影响范围\n\n")
	if r.global {
		b.WriteString("**全局影响**　公共实现发生变更，回归范围覆盖所有服务和三种教务身份。\n\n")
	}
	for _, row := range []struct {
		label string
		group names
	}{
		{"直接改动", r.direct}, {"直接涉及的教务身份", r.directRoles},
		{"间接影响", r.indirect}, {"回归覆盖的教务身份", r.roles},
		{"新增工具", r.added}, {"变更工具", r.changed}, {"移除工具", r.removed},
		{"需人工核对", r.review},
	} {
		fmt.Fprintf(&b, "- **%s**　%s\n", row.label, row.group.list())
	}
	if len(r.issues) == 0 {
		b.WriteString("- **声明差异**　无\n")
	} else {
		for _, problem := range slices.Sorted(maps.Keys(r.issues)) {
			fmt.Fprintf(&b, "- **待核对**　%s\n", problem)
		}
	}
	b.WriteString("\n按文件、服务依赖与工具基准推算。请结合实际请求、回归检查和实测记录审核。声明一致不代表已获批准。\n")
	return b.String()
}
