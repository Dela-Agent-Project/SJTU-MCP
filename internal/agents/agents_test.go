package agents

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/tailscale/hujson"
	"gopkg.in/yaml.v3"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

func saveFile(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestImportAllClientsIdempotently(t *testing.T) {
	home := t.TempDir()
	spec := core.ServerSpec{Command: "/usr/local/bin/sjtu-mcp", Args: []string{"mcp"}}
	emptyEnv := func(string) string { return "" }

	targets := DiscoverTargets(home, emptyEnv)
	if len(targets) != 15 {
		t.Fatalf("expected 15 targets, got %d", len(targets))
	}
	for _, tgt := range targets {
		if tgt.Detected {
			t.Fatalf("expected undetected in empty home: %s", tgt.Name)
		}
		if res := ImportServer(tgt, spec); res != "已导入" {
			t.Fatalf("%s first import = %q, want 已导入", tgt.Name, res)
		}
		raw1, err := os.ReadFile(tgt.File)
		if err != nil {
			t.Fatalf("%s read: %v", tgt.Name, err)
		}
		if res := ImportServer(tgt, spec); res != "已存在" {
			t.Fatalf("%s second import = %q, want 已存在", tgt.Name, res)
		}
		raw2, _ := os.ReadFile(tgt.File)
		if string(raw1) != string(raw2) {
			t.Fatalf("%s mutated on idempotent re-import", tgt.Name)
		}
		switch tgt.Name {
		case "Codex":
			var parsed map[string]any
			if err := toml.Unmarshal(raw1, &parsed); err != nil {
				t.Fatal(err)
			}
			sjtu := parsed["mcp_servers"].(map[string]any)["sjtu"].(map[string]any)
			if sjtu["command"] != spec.Command {
				t.Fatalf("Codex command mismatch: %+v", sjtu)
			}
		case "DeepSeek Harness":
			var docs []map[string]any
			if err := yaml.Unmarshal(raw1, &docs); err != nil || len(docs) != 1 {
				t.Fatalf("DSH yaml invalid: %s err=%v", raw1, err)
			}
		default:
			var cfg map[string]any
			if err := json.Unmarshal(raw1, &cfg); err != nil {
				t.Fatalf("%s JSON invalid: %s err=%v", tgt.Name, raw1, err)
			}
			if tgt.Name == "ZCode" {
				sjtu := cfg["mcp"].(map[string]any)["servers"].(map[string]any)["sjtu"].(map[string]any)
				if sjtu["command"] != spec.Command {
					t.Fatalf("ZCode mismatch: %+v", sjtu)
				}
			} else if tgt.Name == "OpenCode" {
				sjtu := cfg["mcp"].(map[string]any)["sjtu"].(map[string]any)
				if !reflect.DeepEqual(sjtu["command"], []any{spec.Command, "mcp"}) {
					t.Fatalf("OpenCode mismatch: %+v", sjtu)
				}
			} else {
				sjtu := cfg["mcpServers"].(map[string]any)["sjtu"].(map[string]any)
				if sjtu["command"] != spec.Command {
					t.Fatalf("%s mismatch: %+v", tgt.Name, sjtu)
				}
			}
		}
	}
	after := DiscoverTargets(home, emptyEnv)
	detected := 0
	for _, tgt := range after {
		if tgt.Detected {
			detected++
		}
	}
	if detected != len(targets) {
		t.Fatalf("expected all %d detected after import, got %d", len(targets), detected)
	}
}

func TestAntigravityEmptyConfig(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	saveFile(t, path, "")
	var target Target
	for _, client := range DiscoverTargets(home, func(string) string { return "" }) {
		if client.Name == "Gemini CLI" && client.Detected {
			t.Fatal("Antigravity alone should not select Gemini CLI")
		}
		if client.Name == "Antigravity" {
			target = client
		}
	}
	if !target.Detected || target.File != path {
		t.Fatalf("unexpected Antigravity target: %+v", target)
	}
	spec := core.ServerSpec{Command: "sjtu-mcp", Args: []string{"mcp", "--services", "library"}}
	if got := ImportServer(target, spec); got != "已导入" {
		t.Fatal(got)
	}
}

func TestUpdateServiceScope(t *testing.T) {
	for _, target := range DiscoverTargets(t.TempDir(), func(string) string { return "" }) {
		t.Run(target.Name, func(t *testing.T) {
			spec := core.ServerSpec{Command: "sjtu-mcp", Args: []string{"mcp", "--services", "share"}}
			if got := ImportServer(target, spec); got != "已导入" {
				t.Fatal(got)
			}
			for _, scope := range []string{"guides", "", "public", "teaching,canvas"} {
				spec.Args = []string{"mcp"}
				if scope != "" {
					spec.Args = append(spec.Args, "--services", scope)
				}
				if got := ImportServer(target, spec); got != "已更新" {
					t.Fatalf("scope %q: %s", scope, got)
				}
				if got := ImportServer(target, spec); got != "已存在" {
					t.Fatalf("repeat scope %q: %s", scope, got)
				}
			}
		})
	}
}

func TestDelaScopeUpdatePreservesOtherSettings(t *testing.T) {
	target := Target{Name: "Dela", File: filepath.Join(t.TempDir(), ".dela", "mcp.json")}
	before := "\uFEFF{\r\n  // keep\r\n  \"mcpServers\": {" +
		`"other":{"command":"other","args":["mcp","--services","share"]},` +
		`"sjtu":{"args":["mcp","--services","share"],"command":"sjtu-mcp","disabled":true}}` + "\r\n}\r\n"
	saveFile(t, target.File, before)
	spec := core.ServerSpec{Command: "sjtu-mcp", Args: []string{"mcp", "--services", "guides"}}
	if got := ImportServer(target, spec); got != "已更新" {
		t.Fatal(got)
	}
	want := strings.Replace(before, `"share"],"command"`, `"guides"],"command"`, 1)
	if after, err := os.ReadFile(target.File); err != nil || string(after) != want {
		t.Fatalf("unexpected config after update: %s %v", after, err)
	}
}

func TestCodexScopeOnlyChangesTargetArray(t *testing.T) {
	target := Target{Name: "Codex", File: filepath.Join(t.TempDir(), "config.toml")}
	before := "# keep\r\n[mcp_servers.other]\r\nargs = [\"mcp\"]\r\n" +
		"[mcp_servers.sjtu]\r\ncommand = 'sjtu-mcp'\r\nargs = [ 'mcp' ] # keep\r\n" +
		"enabled = false\r\n[mcp_servers.sjtu.env]\r\nEXAMPLE = 'untouched'\r\n"
	saveFile(t, target.File, before)
	spec := core.ServerSpec{Command: "sjtu-mcp", Args: []string{"mcp", "--services", "public"}}
	if got := ImportServer(target, spec); got != "已更新" {
		t.Fatal(got)
	}
	want := strings.Replace(before, "[ 'mcp' ]", `["mcp","--services","public"]`, 1)
	if after, err := os.ReadFile(target.File); err != nil || string(after) != want {
		t.Fatalf("unexpected TOML: %s %v", after, err)
	}
}

func TestTraeProfilesAreIndependent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "Roaming Data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "Config Data"))
	root, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	cn := filepath.Join(root, "Trae CN", "User", "mcp.json")
	global := filepath.Join(root, "Trae", "User", "mcp.json")
	project := filepath.Join(home, ".trae", "mcp.json")
	saveFile(t, project, "{}")
	saveFile(t, cn, "{\r\n// keep\r\n\"mcpServers\":{\"other\":{\"command\":\"other\"},},\r\n}")
	find := func(name, file string, detected bool) Target {
		t.Helper()
		for _, target := range DiscoverTargets(home, os.Getenv) {
			if target.Name == name {
				if target.File != file || target.Detected != detected {
					t.Fatalf("%s: got %+v, want %s detected=%t", name, target, file, detected)
				}
				return target
			}
		}
		t.Fatalf("missing %s", name)
		return Target{}
	}
	china := find("Trae CN", cn, true)
	find("Trae", global, false)
	spec := core.ServerSpec{Command: "sjtu-mcp", Args: []string{"mcp", "--services", "jwc,bus"}}
	if got := ImportServer(china, spec); got != "已导入" || pathExists(global) {
		t.Fatalf("importing only Trae CN: %q, changed Trae=%t", got, pathExists(global))
	}
	raw, err := os.ReadFile(cn)
	if err != nil || !strings.Contains(string(raw), "// keep\r\n") {
		t.Fatalf("lost existing comments: %s %v", raw, err)
	}
	// Standardize replaces comments in place. Keep raw for the byte comparison below.
	std, err := hujson.Standardize(bytes.Clone(raw))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Servers map[string]core.ServerSpec `json:"mcpServers"`
	}
	if err := json.Unmarshal(std, &cfg); err != nil || cfg.Servers["other"].Command != "other" ||
		!reflect.DeepEqual(cfg.Servers["sjtu"], spec) {
		t.Fatalf("unexpected Trae CN config: %s %v", std, err)
	}
	if err := os.MkdirAll(filepath.Join(root, "Trae"), 0o700); err != nil {
		t.Fatal(err)
	}
	intl := find("Trae", global, true)
	find("Trae CN", cn, true)
	if got := ImportServer(intl, core.ServerSpec{Command: "sjtu-mcp", Args: []string{"mcp"}}); got != "已导入" {
		t.Fatalf("importing Trae: %s", got)
	}
	if saved, err := os.ReadFile(cn); err != nil || !bytes.Equal(saved, raw) {
		t.Fatal("writing Trae modified Trae CN", err)
	}
	if saved, err := os.ReadFile(project); err != nil || string(saved) != "{}" {
		t.Fatal("modified project-level config", err)
	}
}

func TestTraeCommandWithSpaces(t *testing.T) {
	for _, name := range []string{"Trae CN", "Trae"} {
		target := Target{Name: name, File: filepath.Join(t.TempDir(), name, "User", "mcp.json")}
		spec := core.ServerSpec{Command: "/path with spaces/sjtu-mcp", Args: []string{"mcp"}}
		if got := ImportServer(target, spec); !strings.Contains(got, "空格") || pathExists(filepath.Dir(target.File)) {
			t.Fatalf("%s: expected a warning without creating any config, got %q", name, got)
		}
	}
}

func TestImportPreservesCommentsQoderCNAndGuardsZCode(t *testing.T) {
	home := t.TempDir()
	spec := core.ServerSpec{Command: "sjtu-mcp", Args: []string{"mcp"}}
	envMap := map[string]string{
		"CODEX_HOME":           filepath.Join(home, "codex-custom"),
		"DSH_HOME":             filepath.Join(home, "dsh"),
		"WORKBUDDY_CONFIG_DIR": filepath.Join(home, "workbuddy"),
	}
	env := func(k string) string { return envMap[k] }

	saveFile(t, filepath.Join(envMap["CODEX_HOME"], "config.toml"), "# keep me\r\n[mcp_servers.other]\r\ncommand = \"other\"\r\n")
	saveFile(t, filepath.Join(home, ".config", "opencode", "opencode.jsonc"), "{\n// keep me\n\"mcp\": {\"old\": {\"enabled\": false},},\n}\n")
	saveFile(t, filepath.Join(envMap["DSH_HOME"], "cordis.patch.yml"), "# keep me\n- insert:\n    - id: old\n      name: example\n")
	saveFile(t, filepath.Join(envMap["WORKBUDDY_CONFIG_DIR"], ".mcp.json"), `{"mcpServers":{}}`)
	saveFile(t, filepath.Join(home, ".qoder-cn", "settings.json"), `{"theme":"dark"}`)
	if err := os.MkdirAll(filepath.Join(home, ".qoder"), 0o700); err != nil {
		t.Fatal(err)
	}

	targets := DiscoverTargets(home, env)
	byName := map[string]Target{}
	for _, tgt := range targets {
		byName[tgt.Name] = tgt
	}
	if _, ok := byName["Qoder CN"]; !ok {
		t.Fatal("expected separate Qoder CN target when both .qoder and .qoder-cn exist")
	}
	for _, name := range []string{"Codex", "OpenCode", "DeepSeek Harness", "WorkBuddy", "Qoder CN"} {
		if res := ImportServer(byName[name], spec); res != "已导入" {
			t.Fatalf("%s import = %q", name, res)
		}
	}
	codexRaw, _ := os.ReadFile(byName["Codex"].File)
	if !strings.HasPrefix(string(codexRaw), "# keep me\r\n") {
		t.Fatalf("Codex comment/CRLF not preserved: %q", codexRaw)
	}
	openRaw, _ := os.ReadFile(byName["OpenCode"].File)
	if !strings.Contains(string(openRaw), "// keep me") {
		t.Fatalf("OpenCode JSONC comment lost: %s", openRaw)
	}
	stdOpen, err := hujson.Standardize(openRaw)
	if err != nil {
		t.Fatalf("OpenCode invalid hujson: %v", err)
	}
	var openCfg map[string]any
	_ = json.Unmarshal(stdOpen, &openCfg)
	if openCfg["mcp"].(map[string]any)["old"].(map[string]any)["enabled"] != false {
		t.Fatal("OpenCode old entry altered")
	}
	dshRaw, _ := os.ReadFile(byName["DeepSeek Harness"].File)
	if !strings.Contains(string(dshRaw), "# keep me") {
		t.Fatalf("DSH YAML comment lost: %s", dshRaw)
	}

	// ZCode .agents guard must refuse to shadow existing .agents/mcp.json servers.
	zHome := t.TempDir()
	saveFile(t, filepath.Join(zHome, ".agents", "mcp.json"), `{"mcpServers":{"example":{"command":"existing"}}}`)
	var zcode Target
	for _, tgt := range DiscoverTargets(zHome, func(string) string { return "" }) {
		if tgt.Name == "ZCode" {
			zcode = tgt
		}
	}
	if res := ImportServer(zcode, spec); !strings.Contains(res, ".agents") {
		t.Fatalf("expected ZCode .agents guard message, got %q", res)
	}
	if pathExists(zcode.File) {
		t.Fatal("ZCode config file should not have been created")
	}
}

func TestImportNeverOverwritesConflictsOrMalformedConfigs(t *testing.T) {
	home := t.TempDir()
	spec := core.ServerSpec{Command: "sjtu-mcp", Args: []string{"mcp"}}
	targets := DiscoverTargets(home, func(string) string { return "" })
	byName := map[string]Target{}
	for _, tgt := range targets {
		byName[tgt.Name] = tgt
	}
	cases := []struct {
		name string
		text string
		want string
	}{
		{"Codex", "[mcp_servers.sjtu]\ncommand = \"mine\"\n", "同名，已保留"},
		{"Claude Code", `{"mcpServers":{"sjtu":{"url":"https://example.org"}}}`, "同名，已保留"},
		{"DeepSeek Harness", "- insert:\n    - id: mcp-sjtu\n      name: custom\n", "同名，已保留"},
		{"Qoder", `{"mcpServers":[]}`, "格式不兼容，已跳过"},
		{"Trae", `{"mcpServers":{"sjtu":{"command":"existing","args":["mcp"]}}}`, "同名，已保留"},
		{"Trae CN", `{"mcpServers":{}, "mcpServers":{}}`, "格式不兼容，已跳过"},
		{"ZCode", `{"mcp":{"servers":[]}}`, "格式不兼容，已跳过"},
		{"Dela", `{"mcpServers":{}, "mcpServers":{}}`, "格式不兼容，已跳过"},
		{"Dela", `{"mcpServers":{"sjtu":{"command":"other","args":["mcp","--services","share"]}}}`, "同名，已保留"},
		{"Dela", `{"mcpServers":{"sjtu":{"command":"sjtu-mcp","args":["mcp","--custom","share"]}}}`, "同名，已保留"},
		{"Dela", `{"mcpServers":{"sjtu":{"command":"sjtu-mcp","args":["mcp","--services","unknown"]}}}`, "同名，已保留"},
		{"Dela", `{"mcpServers":{"sjtu":{"command":"sjtu-mcp","args":["mcp","--services","share","--custom"]}}}`, "同名，已保留"},
		{"Dela", `{"mcpServers":{"sjtu":{"command":"sjtu-mcp","args":["mcp","--services","share"],"url":"https://example.org"}}}`, "同名，已保留"},
		{"Dela", `{"mcpServers":{"sjtu":{"command":"other","command":"sjtu-mcp","args":["mcp","--services","share"]}}}`, "格式不兼容，已跳过"},
		{"Dela", `{"mcpServers":{"sjtu":{},"sjtu":{"command":"sjtu-mcp","args":["mcp","--services","share"]}}}`, "格式不兼容，已跳过"},
		{"WorkBuddy", `{"mcpServers":{`, "格式不兼容，已跳过"},
		{"DeepSeek Harness", "unexpected: true\n", "格式不兼容，已跳过"},
	}
	for _, tc := range cases {
		tgt := byName[tc.name]
		saveFile(t, tgt.File, tc.text)
		if got := ImportServer(tgt, spec); got != tc.want {
			t.Fatalf("%s (%s): got %q, want %q", tc.name, tc.text, got, tc.want)
		}
		after, _ := os.ReadFile(tgt.File)
		if string(after) != tc.text {
			t.Fatalf("%s file was modified on refusal", tc.name)
		}
	}
}
