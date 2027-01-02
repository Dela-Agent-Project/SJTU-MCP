package agents

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gofrs/flock"
	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
	"github.com/tailscale/hujson"
	"gopkg.in/yaml.v3"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
)

// Target describes one supported AI Agent client configuration location.
type Target struct {
	Name     string `json:"name"`
	File     string `json:"file"`
	Shared   string `json:"shared,omitempty"`
	Detected bool   `json:"detected"`
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// DiscoverTargets detects user-level configuration locations for all supported Agent clients
// without reading or mutating any files.
func DiscoverTargets(home string, env func(string) string) []Target {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if env == nil {
		env = os.Getenv
	}
	dir := func(val, fallback string) string {
		if val != "" && filepath.IsAbs(val) {
			return val
		}
		return filepath.Join(home, fallback)
	}

	opencodeDir := dir(env("OPENCODE_CONFIG_DIR"), filepath.Join(".config", "opencode"))
	openFile := filepath.Join(opencodeDir, "opencode.jsonc")
	if !pathExists(openFile) {
		openFile = filepath.Join(opencodeDir, "opencode.json")
	}
	claudeDir := dir(env("CLAUDE_CONFIG_DIR"), ".claude")
	claudeFile := filepath.Join(home, ".claude.json")
	if env("CLAUDE_CONFIG_DIR") != "" {
		claudeFile = filepath.Join(claudeDir, ".claude.json")
	}
	minimaxEnv := env("MINIMAX_DATA_DIR")
	if minimaxEnv == "" {
		minimaxEnv = env("MAVIS_DATA_DIR")
	}
	workbuddyDir := dir(env("WORKBUDDY_CONFIG_DIR"), ".workbuddy")
	workbuddyFile := filepath.Join(workbuddyDir, "mcp.json")
	if pathExists(filepath.Join(workbuddyDir, ".mcp.json")) {
		workbuddyFile = filepath.Join(workbuddyDir, ".mcp.json")
	}
	qoderDir := dir(env("QODER_CONFIG_DIR"), ".qoder")
	qoderCNDir := dir(env("QODERCN_CONFIG_DIR"), ".qoder-cn")
	hasChina := pathExists(qoderCNDir)
	hasGlobalQoder := pathExists(qoderDir)

	qoderFile := filepath.Join(qoderDir, "settings.json")
	if hasChina && !hasGlobalQoder {
		qoderFile = filepath.Join(qoderCNDir, "settings.json")
	}

	// Trae stores global MCP settings under Electron's appData, not a project's .trae/.
	var appData string
	switch runtime.GOOS {
	case "windows":
		appData = dir(env("APPDATA"), filepath.Join("AppData", "Roaming"))
	case "darwin":
		appData = filepath.Join(home, "Library", "Application Support")
	default:
		appData = dir(env("XDG_CONFIG_HOME"), ".config")
	}

	geminiDir := filepath.Join(home, ".gemini")
	antigravityDir := filepath.Join(geminiDir, "config")
	hasAntigravity := pathExists(antigravityDir) || pathExists(filepath.Join(geminiDir, "antigravity")) ||
		pathExists(filepath.Join(geminiDir, "antigravity-ide"))

	raw := []Target{
		{Name: "Codex", File: filepath.Join(dir(env("CODEX_HOME"), ".codex"), "config.toml")},
		{Name: "Claude Code", File: claudeFile},
		{Name: "MiniMax Code", File: filepath.Join(dir(minimaxEnv, ".minimax"), "mcp.json")},
		{Name: "Dela", File: filepath.Join(home, ".dela", "mcp.json")},
		{Name: "DeepSeek Harness", File: filepath.Join(dir(env("DSH_HOME"), ".dsh"), "cordis.patch.yml")},
		{
			Name:   "ZCode",
			File:   filepath.Join(home, ".zcode", "cli", "config.json"),
			Shared: filepath.Join(home, ".agents", "mcp.json"),
		},
		{Name: "WorkBuddy", File: workbuddyFile},
		{Name: "Qoder", File: qoderFile},
	}
	if hasChina && hasGlobalQoder {
		raw = append(raw, Target{Name: "Qoder CN", File: filepath.Join(qoderCNDir, "settings.json")})
	}
	raw = append(raw,
		Target{Name: "Trae CN", File: filepath.Join(appData, "Trae CN", "User", "mcp.json")},
		Target{Name: "Trae", File: filepath.Join(appData, "Trae", "User", "mcp.json")},
		Target{Name: "OpenCode", File: openFile},
		Target{Name: "Gemini CLI", File: filepath.Join(geminiDir, "settings.json")},
		Target{Name: "Antigravity", File: filepath.Join(antigravityDir, "mcp_config.json")},
		Target{Name: "Cursor", File: filepath.Join(home, ".cursor", "mcp.json")},
		Target{Name: "GitHub Copilot CLI", File: filepath.Join(dir(env("COPILOT_HOME"), ".copilot"), "mcp-config.json")},
	)

	for i := range raw {
		t := &raw[i]
		if t.Name == "Antigravity" {
			t.Detected = hasAntigravity
			continue
		}
		if t.Name == "Gemini CLI" && hasAntigravity {
			t.Detected = pathExists(t.File)
			continue
		}
		dirCheck := filepath.Dir(t.File)
		if t.Name == "Claude Code" {
			dirCheck = claudeDir
		} else if t.Name == "Trae CN" || t.Name == "Trae" {
			dirCheck = filepath.Dir(dirCheck)
		}
		t.Detected = pathExists(t.File) || pathExists(dirCheck) ||
			(t.Name == "ZCode" && pathExists(filepath.Join(home, ".zcode")))
	}
	slices.SortStableFunc(raw, func(a, b Target) int {
		if a.Detected == b.Detected {
			return 0
		}
		if a.Detected {
			return -1
		}
		return 1
	})
	return raw
}

func serverObjectFor(target Target, spec core.ServerSpec) map[string]any {
	args := slices.Clone(spec.Args)
	if args == nil {
		args = []string{}
	}
	switch target.Name {
	case "OpenCode":
		cmd := append([]string{spec.Command}, args...)
		return map[string]any{"type": "local", "command": cmd}
	case "GitHub Copilot CLI":
		return map[string]any{"type": "local", "command": spec.Command, "args": args, "tools": []string{"*"}}
	case "Claude Code":
		return map[string]any{"type": "stdio", "command": spec.Command, "args": args}
	default:
		return map[string]any{"command": spec.Command, "args": args}
	}
}

func parseJSONObjectNoDup(raw []byte, keys []string) (map[string]any, *hujson.Value, error) {
	v, err := hujson.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	obj, ok := v.Value.(*hujson.Object)
	if !ok {
		return nil, nil, errors.New("not object")
	}
	cur := obj
	for _, key := range keys {
		matches := 0
		var child *hujson.Object
		for _, m := range cur.Members {
			var k string
			if lit, ok := m.Name.Value.(hujson.Literal); ok && json.Unmarshal(lit, &k) == nil && k == key {
				matches++
				if o, ok := m.Value.Value.(*hujson.Object); ok {
					child = o
				} else {
					return nil, nil, errors.New("section not object")
				}
			}
		}
		if matches > 1 {
			return nil, nil, errors.New("duplicate section")
		}
		if matches == 0 {
			break
		}
		cur = child
	}
	std := v.Clone()
	std.Standardize()
	var parsed map[string]any
	if err := json.Unmarshal(std.Pack(), &parsed); err != nil {
		return nil, nil, err
	}
	return parsed, &v, nil
}

// Only the two launch forms emitted by ServerCommand and ScopedServerCommand
// are eligible for a scope change. Never drop custom flags.
func scopeArgs(args []any) bool {
	if len(args) == 1 {
		return args[0] == "mcp"
	}
	if len(args) != 3 || args[0] != "mcp" || args[1] != "--services" {
		return false
	}
	scope, ok := args[2].(string)
	if !ok {
		return false
	}
	_, err := services.SelectServices(&scope)
	return err == nil
}

func yamlField(node *yaml.Node, key string) *yaml.Node {
	if node != nil && node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			if node.Content[i].Value == key {
				return node.Content[i+1]
			}
		}
	}
	return nil
}

func editHarnessYAML(original *string, spec core.ServerSpec) (string, *string, error) {
	args := slices.Clone(spec.Args)
	if args == nil {
		args = []string{}
	}
	wantCfg := map[string]any{
		"serverName": "sjtu",
		"transport":  "stdio",
		"command":    spec.Command,
		"args":       toAnySlice(args),
	}
	text := ""
	if original != nil {
		text = *original
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return "", nil, err
	}
	// Empty or comment-only YAML file starts as a fresh sequence.
	var seq *yaml.Node
	if doc.Kind == 0 || len(doc.Content) == 0 {
		seq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{seq}}
	} else {
		if doc.Content[0].Kind != yaml.SequenceNode {
			return "", nil, errors.New("expected sequence")
		}
		seq = doc.Content[0]
	}

	var before []any
	if err := doc.Decode(&before); err != nil {
		return "", nil, err
	}
	result := "已导入"
	for i, row := range before {
		m, ok := row.(map[string]any)
		if !ok {
			return "", nil, errors.New("invalid row")
		}
		candidates := []any{m}
		if ins, ok := m["insert"].([]any); ok {
			candidates = append(candidates, ins...)
		}
		for j, entry := range candidates {
			em, ok := entry.(map[string]any)
			if !ok {
				return "", nil, errors.New("invalid entry")
			}
			cfg, _ := em["config"].(map[string]any)
			if em["id"] == "mcp-sjtu" || (cfg != nil && cfg["serverName"] == "sjtu") {
				if result == "已更新" {
					return "", nil, errors.New("duplicate sjtu entry")
				}
				if em["name"] == "@deepseek-ai/dsh-mcp-client" && reflect.DeepEqual(cfg, wantCfg) {
					return "已存在", nil, nil
				}
				old, _ := cfg["args"].([]any)
				if em["id"] != "mcp-sjtu" || em["name"] != "@deepseek-ai/dsh-mcp-client" ||
					cfg["serverName"] != "sjtu" || cfg["transport"] != "stdio" ||
					cfg["command"] != spec.Command || cfg["url"] != nil || !scopeArgs(old) || !scopeArgs(toAnySlice(args)) {
					return "同名，已保留", nil, nil
				}
				if reflect.DeepEqual(old, wantCfg["args"]) {
					return "已存在", nil, nil
				}
				node := seq.Content[i]
				if j > 0 {
					insert := yamlField(node, "insert")
					if insert == nil || insert.Kind != yaml.SequenceNode || j > len(insert.Content) {
						return "同名，已保留", nil, nil
					}
					node = insert.Content[j-1]
				}
				field := yamlField(yamlField(node, "config"), "args")
				if field == nil || field.Kind != yaml.SequenceNode || field.Anchor != "" {
					return "同名，已保留", nil, nil
				}
				if err := field.Encode(args); err != nil {
					return "", nil, err
				}
				cfg["args"] = wantCfg["args"]
				result = "已更新"
			}
		}
	}

	patchObj := map[string]any{
		"insert": []any{
			map[string]any{
				"id":     "mcp-sjtu",
				"name":   "@deepseek-ai/dsh-mcp-client",
				"config": wantCfg,
			},
		},
	}
	if result == "已导入" {
		var patchNode yaml.Node
		if err := patchNode.Encode(patchObj); err != nil {
			return "", nil, err
		}
		seq.Style = 0
		seq.Content = append(seq.Content, &patchNode)
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return "", nil, err
	}
	_ = enc.Close()
	next := buf.String()

	// Preserve leading comments if the original file had no YAML document nodes.
	if original != nil && strings.TrimSpace(text) != "" && len(before) == 0 {
		trimmed := strings.TrimRight(text, "\r\n")
		eol := "\n"
		if strings.Contains(text, "\r\n") {
			eol = "\r\n"
		}
		next = trimmed + eol + next
	}

	var after []any
	if err := yaml.Unmarshal([]byte(next), &after); err != nil {
		return "", nil, err
	}
	if result == "已导入" {
		before = append(before, patchObj)
	}
	if !reflect.DeepEqual(after, before) {
		return "", nil, errors.New("semantic mismatch")
	}
	return result, &next, nil
}

func toAnySlice(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// Find only the args array in the Codex table we write. Re-encoding the
// entire TOML document would remove comments and unrelated formatting.
func codexArgs(text string) (int, int, bool) {
	var p unstable.Parser
	p.Reset([]byte(text))
	inServer := false
	for p.NextExpression() {
		expr := p.Expression()
		switch expr.Kind {
		case unstable.Table, unstable.ArrayTable:
			keys := expr.Key()
			inServer = expr.Kind == unstable.Table && keys.Next() && string(keys.Node().Data) == "mcp_servers" &&
				keys.Next() && string(keys.Node().Data) == "sjtu" && !keys.Next()
		case unstable.KeyValue:
			keys := expr.Key()
			if !inServer || !keys.Next() || string(keys.Node().Data) != "args" || keys.Next() || expr.Value().Kind != unstable.Array {
				continue
			}
			raw := p.Raw(expr.Raw)
			start := bytes.IndexByte(raw, '[')
			if start < 0 || bytes.Contains(raw, []byte("#")) {
				break
			}
			return int(expr.Raw.Offset) + start, int(expr.Raw.Offset) + len(raw), true
		}
	}
	return 0, 0, false
}

func updateScope(target Target, spec core.ServerSpec, text string, root, servers map[string]any, keys []string, doc *hujson.Value) (string, *string, error) {
	existing, ok := servers["sjtu"].(map[string]any)
	if !ok {
		return "同名，已保留", nil, nil
	}
	server := serverObjectFor(target, spec)
	if reflect.DeepEqual(existing["command"], normalizeJSON(server["command"])) &&
		reflect.DeepEqual(existing["args"], normalizeJSON(server["args"])) {
		return "已存在", nil, nil
	}
	field := "args"
	old, _ := existing[field].([]any)
	sameCommand := existing["command"] == spec.Command
	if target.Name == "OpenCode" {
		field = "command"
		cmd, _ := existing[field].([]any)
		sameCommand = len(cmd) > 0 && cmd[0] == spec.Command && existing["type"] == "local" && existing["args"] == nil
		if sameCommand {
			old = cmd[1:]
		}
	}
	if !sameCommand || spec.Command == "" || existing["url"] != nil || !scopeArgs(old) || !scopeArgs(toAnySlice(spec.Args)) {
		return "同名，已保留", nil, nil
	}
	if kind, ok := existing["type"]; ok && kind != "stdio" && kind != "local" {
		return "同名，已保留", nil, nil
	}

	var start, end int
	if doc == nil {
		start, end, ok = codexArgs(text)
		if !ok {
			return "同名，已保留", nil, nil
		}
	} else {
		path := "/" + strings.Join(keys, "/")
		// hujson.Find resolves the first match, encoding/json keeps the last.
		// Reject ambiguous paths before selecting any bytes to replace.
		if len(doc.Find(path).Value.(*hujson.Object).Members) != len(servers) {
			return "", nil, errors.New("duplicate server name")
		}
		entry := doc.Find(path + "/sjtu")
		if len(entry.Value.(*hujson.Object).Members) != len(existing) {
			return "", nil, errors.New("duplicate server field")
		}
		value := entry.Find("/" + field)
		if value == nil {
			return "", nil, errors.New("missing args")
		}
		start, end = value.StartOffset, value.EndOffset
		if strings.Contains(text[start:end], "//") || strings.Contains(text[start:end], "/*") {
			// Do not erase comments embedded in a custom argument list.
			return "同名，已保留", nil, nil
		}
	}
	args, err := json.Marshal(server[field])
	if err != nil {
		return "", nil, err
	}
	next := text[:start] + string(args) + text[end:]
	var after map[string]any
	if doc == nil {
		err = toml.Unmarshal([]byte(next), &after)
	} else {
		after, _, err = parseJSONObjectNoDup([]byte(next), keys)
	}
	existing[field] = normalizeJSON(server[field])
	if err != nil || !reflect.DeepEqual(root, after) {
		return "", nil, errors.New("scope update mismatch")
	}
	return "已更新", &next, nil
}

func editConfig(target Target, original *string, spec core.ServerSpec) (string, *string, error) {
	if target.Name == "DeepSeek Harness" {
		return editHarnessYAML(original, spec)
	}
	isTOML := target.Name == "Codex"
	var keys []string
	switch target.Name {
	case "Codex":
		keys = []string{"mcp_servers"}
	case "OpenCode":
		keys = []string{"mcp"}
	case "ZCode":
		keys = []string{"mcp", "servers"}
	default:
		keys = []string{"mcpServers"}
	}
	text := "{}\n"
	if isTOML {
		text = ""
	}
	// Antigravity creates an empty file before the first server is added.
	if original != nil && (target.Name != "Antigravity" || strings.TrimSpace(*original) != "") {
		text = *original
	}

	var root map[string]any
	var huVal *hujson.Value
	if isTOML {
		root = map[string]any{}
		if strings.TrimSpace(text) != "" {
			if err := toml.Unmarshal([]byte(text), &root); err != nil {
				return "", nil, err
			}
		}
	} else {
		var err error
		root, huVal, err = parseJSONObjectNoDup([]byte(text), keys)
		if err != nil {
			return "", nil, err
		}
	}

	servers := root
	for _, k := range keys {
		rawSec, exists := servers[k]
		if !exists {
			servers = map[string]any{}
			break
		}
		sec, ok := rawSec.(map[string]any)
		if !ok {
			return "", nil, errors.New("section is not object")
		}
		servers = sec
	}

	// ZCode ignores ~/.agents/mcp.json once any native server entry exists.
	if target.Name == "ZCode" && len(servers) == 0 && target.Shared != "" && pathExists(target.Shared) {
		info, err := os.Lstat(target.Shared)
		if err != nil || !info.Mode().IsRegular() {
			return "请先检查 .agents/mcp.json", nil, nil
		}
		sharedBytes, err := os.ReadFile(target.Shared)
		if err != nil {
			return "请先检查 .agents/mcp.json", nil, nil
		}
		sharedRoot, _, err := parseJSONObjectNoDup(sharedBytes, []string{"mcpServers"})
		if err != nil {
			return "请先检查 .agents/mcp.json", nil, nil
		}
		if sharedServers, ok := sharedRoot["mcpServers"].(map[string]any); ok && len(sharedServers) > 0 {
			return "请先把 .agents 的服务导入 ZCode", nil, nil
		}
	}

	if _, ok := servers["sjtu"]; ok {
		return updateScope(target, spec, text, root, servers, keys, huVal)
	}

	server := serverObjectFor(target, spec)
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}

	var next string
	if isTOML {
		cmdJSON, _ := json.Marshal(spec.Command)
		argsJSON, _ := json.Marshal(spec.Args)
		prefix := text
		if prefix != "" && !strings.HasSuffix(prefix, "\n") {
			prefix += eol
		}
		if prefix != "" {
			prefix += eol
		}
		next = prefix + strings.Join([]string{
			"[mcp_servers.sjtu]",
			"command = " + string(cmdJSON),
			"args = " + string(argsJSON),
			"",
		}, eol)
		after := map[string]any{}
		if err := toml.Unmarshal([]byte(next), &after); err != nil {
			return "", nil, err
		}
		if err := verifyAddedEntry(root, after, keys, server); err != nil {
			return "", nil, err
		}
	} else {
		var ops []map[string]any
		curMap := root
		var pathParts []string
		for _, k := range keys {
			pathParts = append(pathParts, k)
			if _, exists := curMap[k]; !exists {
				ops = append(ops, map[string]any{
					"op":    "add",
					"path":  "/" + strings.Join(pathParts, "/"),
					"value": map[string]any{},
				})
				curMap = map[string]any{}
			} else if nextMap, ok := curMap[k].(map[string]any); ok {
				curMap = nextMap
			}
		}
		ops = append(ops, map[string]any{
			"op":    "add",
			"path":  "/" + strings.Join(append(pathParts, "sjtu"), "/"),
			"value": server,
		})
		patchBytes, err := json.Marshal(ops)
		if err != nil {
			return "", nil, err
		}
		patched := huVal.Clone()
		if err := patched.Patch(patchBytes); err != nil {
			return "", nil, err
		}
		patched.Format()
		next = string(patched.Pack())
		if eol == "\r\n" {
			next = strings.ReplaceAll(strings.ReplaceAll(next, "\r\n", "\n"), "\n", "\r\n")
		}
		after, _, err := parseJSONObjectNoDup([]byte(next), keys)
		if err != nil {
			return "", nil, err
		}
		if err := verifyAddedEntry(root, after, keys, server); err != nil {
			return "", nil, err
		}
	}
	return "已导入", &next, nil
}

func normalizeJSON(v any) any {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

func verifyAddedEntry(before, after map[string]any, keys []string, server map[string]any) error {
	normAfter := normalizeJSON(after).(map[string]any)
	normBefore := normalizeJSON(before).(map[string]any)
	normServer := normalizeJSON(server).(map[string]any)

	curAfter := normAfter
	curBefore := normBefore
	for _, k := range keys {
		blk, ok := curAfter[k].(map[string]any)
		if !ok {
			return errors.New("missing block after edit")
		}
		if _, had := curBefore[k]; !had {
			// Remember to delete this synthesized section before comparing root maps.
			defer func(parent map[string]any, key string) {
				if len(blk) == 0 {
					delete(parent, key)
				}
			}(curAfter, k)
			curBefore = map[string]any{}
		} else if bm, ok := curBefore[k].(map[string]any); ok {
			curBefore = bm
		}
		curAfter = blk
	}
	added, ok := curAfter["sjtu"].(map[string]any)
	if !ok || !reflect.DeepEqual(added, normServer) {
		return errors.New("added sjtu entry mismatch")
	}
	delete(curAfter, "sjtu")
	// Re-check deep equality after cleanup.
	for i := len(keys) - 1; i >= 0; i-- {
		// Remove empty newly created sections.
		pAfter := normAfter
		pBefore := normBefore
		existed := true
		for j := range i {
			pAfter = pAfter[keys[j]].(map[string]any)
			if bm, ok := pBefore[keys[j]].(map[string]any); ok {
				pBefore = bm
			} else {
				existed = false
			}
		}
		if !existed || pBefore[keys[i]] == nil {
			if m, ok := pAfter[keys[i]].(map[string]any); ok && len(m) == 0 {
				delete(pAfter, keys[i])
			}
		}
	}
	if !reflect.DeepEqual(normAfter, normBefore) {
		return errors.New("unrelated config mutated")
	}
	return nil
}

// ImportServer safely imports the sjtu MCP entry into one Agent client config file.
func ImportServer(target Target, spec core.ServerSpec) string {
	// Trae parses command as a single token. Never write a broken or truncated executable path.
	if (target.Name == "Trae CN" || target.Name == "Trae") && strings.ContainsAny(spec.Command, " \t\r\n") {
		return "程序路径含空格，未写入"
	}
	parent := filepath.Dir(target.File)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "未写入，请检查权限或占用"
	}
	pInfo, err := os.Lstat(parent)
	if err != nil || !pInfo.IsDir() || pInfo.Mode()&os.ModeSymlink != 0 {
		return "目录为链接，已跳过"
	}
	fl := flock.New(target.File + ".sjtu-mcp.lock")
	if err := fl.Lock(); err != nil {
		return "未写入，请检查权限或占用"
	}
	defer func() {
		_ = fl.Unlock()
		_ = os.Remove(target.File + ".sjtu-mcp.lock")
	}()

	var originalBytes []byte
	var originalText *string
	stat, statErr := os.Lstat(target.File)
	if statErr == nil {
		if !stat.Mode().IsRegular() {
			return "非普通文件，已跳过"
		}
		raw, err := os.ReadFile(target.File)
		if err != nil {
			return "未写入，请检查权限或占用"
		}
		originalBytes = raw
		trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
		if !utf8.Valid(trimmed) {
			return "格式不兼容，已跳过"
		}
		s := string(trimmed)
		originalText = &s
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "未写入，请检查权限或占用"
	}

	result, next, err := editConfig(target, originalText, spec)
	if err != nil {
		return "格式不兼容，已跳过"
	}
	if next == nil {
		return result
	}

	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	tmp := fmt.Sprintf("%s.%s.tmp", target.File, hex.EncodeToString(idBytes))
	defer os.Remove(tmp)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "未写入，请检查权限或占用"
	}
	if bytes.HasPrefix(originalBytes, []byte{0xEF, 0xBB, 0xBF}) {
		*next = "\uFEFF" + *next
	}
	_, wErr := f.WriteString(*next)
	cErr := f.Close()
	if wErr != nil || cErr != nil {
		return "未写入，请检查权限或占用"
	}
	if originalBytes != nil {
		current, err := os.ReadFile(target.File)
		if err != nil || !bytes.Equal(current, originalBytes) {
			return "文件已变动，请重试"
		}
		if err := os.Rename(tmp, target.File); err != nil {
			return "未写入，请检查权限或占用"
		}
	} else {
		if err := os.Link(tmp, target.File); err != nil {
			return "未写入，请检查权限或占用"
		}
	}
	return result
}
