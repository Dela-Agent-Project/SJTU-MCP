package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type declaration struct {
	Services ids
	Roles    ids
	Changes  ids
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
var block = regexp.MustCompile("(?ms)^```yaml(?:[ \t]+(sjtu-scope))?[ \t]*\n(.*?)^```[ \t]*$")

// yaml.v3 would silently discard null elements and convert numbers to strings.
type ids []string

func (values *ids) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.SequenceNode {
		return errors.New("expected a list")
	}
	*values = ids{}
	seen := names{}
	for _, item := range node.Content {
		if item.Kind != yaml.ScalarNode || item.ShortTag() != "!!str" || !identifier.MatchString(item.Value) || seen[item.Value] {
			return errors.New("invalid or duplicate identifier")
		}
		seen.add(item.Value)
		*values = append(*values, item.Value)
	}
	return nil
}

func parseDeclaration(body string) (declaration, error) {
	var d declaration
	blocks := block.FindAllStringSubmatch(strings.ReplaceAll(body, "\r\n", "\n"), -1)
	var scope []string
	for _, match := range blocks {
		// Older PRs have one unmarked YAML block.
		if match[1] != "" || len(blocks) == 1 {
			scope = append(scope, match[2])
		}
	}
	if len(scope) != 1 {
		return d, errors.New("请用一个 yaml sjtu-scope 代码块声明 PR 范围")
	}
	decoder := yaml.NewDecoder(strings.NewReader(scope[0]))
	decoder.KnownFields(true)
	if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF ||
		d.Services == nil || d.Roles == nil || d.Changes == nil {
		return d, errors.New("请用 services、roles、changes 三个列表声明范围，标识不可重复，空列表写 []")
	}
	for _, role := range d.Roles {
		if !slices.Contains(teachingRoles, role) {
			return d, errors.New("教务身份仅支持 student、graduate、teacher")
		}
	}
	return d, nil
}

// Read the event as data. Never expand a PR body in a shell or copy its text
// (including YAML parser errors) into the workflow summary.
func readBody(body, event string) (string, error) {
	if event == "" {
		if body == "" {
			return "", nil
		}
		b, err := os.ReadFile(body)
		return string(b), err
	}
	var payload struct {
		PR struct{ Body string } `json:"pull_request"`
	}
	b, err := os.ReadFile(event)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		return "", err
	}
	return payload.PR.Body, nil
}

func git(args ...string) ([]byte, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git %s failed: %w", args[0], err)
	}
	return out, nil
}

// In Actions the working tree is GitHub's proposed merge. Locally include
// staged, unstaged and new files. Treat a rename as a deletion plus an addition.
func run(base, body, event string, strict bool) error {
	rev, err := git("rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return err
	}
	hash := strings.TrimSpace(string(rev))
	archive, err := git("archive", "--format=zip", hash)
	if err != nil {
		return err
	}
	root, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	before, err := scan(root)
	if err != nil {
		return err
	}
	current, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer current.Close()
	after, err := scan(current.FS())
	if err != nil {
		return err
	}
	tracked, err := git("diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", hash, "--")
	if err != nil {
		return err
	}
	untracked, err := git("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	files := strings.FieldsFunc(string(tracked)+string(untracked), func(r rune) bool { return r == 0 })
	text, err := readBody(body, event)
	if err != nil {
		return err
	}
	report := compare(before, after, files)
	d, err := parseDeclaration(text)
	if err != nil {
		report.issues.add(err.Error())
	} else {
		report.check(d)
	}
	fmt.Print(report.summary())
	if strict && len(report.issues) > 0 {
		return errors.New("PR 范围未核对通过")
	}
	return nil
}

func main() {
	base := flag.String("base", "origin/main", "Git revision to compare against")
	body := flag.String("body", "", "Markdown file containing the PR body")
	event := flag.String("event", "", "GitHub pull_request event file")
	strict := flag.Bool("strict", false, "fail on a missing or inconsistent scope declaration")
	flag.Parse()
	if err := run(*base, *body, *event, *strict); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
