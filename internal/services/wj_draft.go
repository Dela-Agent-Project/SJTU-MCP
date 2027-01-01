package services

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
)

// WJDraft uses 1-based question and option numbers so a reviewer can check
// conditional questions without knowing the site's internal widget IDs.
type WJDraft struct {
	Title          string       `json:"title" jsonschema:"问卷标题。"`
	Questions      []WJQuestion `json:"questions" jsonschema:"按展示顺序给出 1 至 100 题。"`
	RequireLogin   bool         `json:"requireLogin,omitempty" jsonschema:"要求填写人登录。"`
	RecordIdentity bool         `json:"recordIdentity,omitempty" jsonschema:"自动记录账号等身份信息，须明确告知填写人。"`
	OnlyOnce       bool         `json:"onlyOnce,omitempty" jsonschema:"每人限填一次。需要登录且记录身份。"`
	Deadline       string       `json:"deadline,omitempty" jsonschema:"可选，带时区的 RFC3339 截止时间。审核稿以北京时间展示。"`
	Quota          int          `json:"quota,omitempty" jsonschema:"总回收上限，0 表示不限制。"`
}
type WJQuestion struct {
	Kind     string       `json:"kind" jsonschema:"text 填空、single 单选、multiple 多选。"`
	Title    string       `json:"title" jsonschema:"题目文本。"`
	Required bool         `json:"required,omitempty"`
	Options  []string     `json:"options,omitempty" jsonschema:"选择题的选项，按顺序列出。"`
	ShowIf   *WJCondition `json:"showIf,omitempty" jsonschema:"前面的选择题选中指定选项时才显示本题。"`
}
type WJCondition struct {
	Question int `json:"question" jsonschema:"前置选择题题号，从 1 开始。"`
	Option   int `json:"option" jsonschema:"触发显示的选项序号，从 1 开始。"`
}
type WJPreview struct {
	Review    string  `json:"review"`
	Draft     WJDraft `json:"draft"`
	LocalOnly bool    `json:"localOnly"`
}

func wjInvalid(message string, args ...any) error {
	return &core.Failure{Code: core.ErrUsage, Message: fmt.Sprintf(message, args...)}
}

func wjValidLabel(s string) bool {
	return !strings.ContainsAny(s, "<>") && strings.TrimSpace(s) != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 300 &&
		!strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) })
}

// PreviewWJ never loads credentials, writes a file or makes an HTTP request.
func PreviewWJ(_ context.Context, d WJDraft) (*WJPreview, string, error) {
	if !wjValidLabel(d.Title) || len(d.Questions) < 1 || len(d.Questions) > 100 {
		return nil, "", wjInvalid("请输入有效标题和 1 至 100 道题。")
	}
	if d.RecordIdentity && !d.RequireLogin || d.OnlyOnce && (!d.RequireLogin || !d.RecordIdentity) {
		return nil, "", wjInvalid("自动记录身份需要登录。每人限填一次还需要记录身份，请先确认是否需要收集个人信息。")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "本地草稿 · 未上传、未发布\n%s\n", d.Title)
	if d.RequireLogin {
		b.WriteString("需要登录")
	} else {
		b.WriteString("公开填写（持链接即可填写）")
	}
	if d.RecordIdentity {
		b.WriteString(" · 自动记录姓名、账号、单位")
	} else {
		b.WriteString(" · 不自动记录身份（题目仍可能收集个人信息）")
	}
	if d.OnlyOnce {
		b.WriteString(" · 每人限填一次")
	}
	if d.Quota < 0 {
		return nil, "", wjInvalid("回收上限不能为负数。")
	}
	if d.Quota > 0 {
		fmt.Fprintf(&b, " · 最多回收 %d 份", d.Quota)
	} else {
		b.WriteString(" · 无回收上限")
	}
	if d.Deadline != "" {
		end, err := time.Parse(time.RFC3339, d.Deadline)
		if err != nil {
			return nil, "", wjInvalid("请使用带时区的截止时间，例如 2027-03-05T17:00:00+08:00。")
		}
		fmt.Fprintf(&b, "\n截止时间 %s（北京时间）", end.In(time.FixedZone("UTC+8", 8*3600)).Format("2006-01-02 15:04:05.999999999"))
	} else {
		b.WriteString(" · 无截止时间")
	}
	for i, q := range d.Questions {
		kind := map[string]string{"text": "填空", "single": "单选", "multiple": "多选"}[q.Kind]
		if kind == "" || !wjValidLabel(q.Title) {
			return nil, "", wjInvalid("第 %d 题的题型或标题无效。", i+1)
		}
		if q.Kind == "text" && len(q.Options) != 0 || q.Kind != "text" && (len(q.Options) < 2 || len(q.Options) > 50) {
			return nil, "", wjInvalid("第 %d 题的选项数量不符。填空题不设选项，选择题需 2 至 50 项。", i+1)
		}
		if q.Required {
			kind += " · 必填"
		} else {
			kind += " · 选填"
		}
		fmt.Fprintf(&b, "\n\n%d. %s [%s]", i+1, q.Title, kind)
		if c := q.ShowIf; c != nil {
			if c.Question < 1 || c.Question > i || c.Option < 1 || c.Option > len(d.Questions[c.Question-1].Options) {
				return nil, "", wjInvalid("第 %d 题的显示条件必须引用前面选择题的有效选项。", i+1)
			}
			fmt.Fprintf(&b, "\n   仅当第 %d 题选中「%s」时显示", c.Question, d.Questions[c.Question-1].Options[c.Option-1])
		}
		seen := map[string]bool{}
		for j, option := range q.Options {
			key := NormalizeSearch(strings.TrimSpace(option))
			if !wjValidLabel(option) || seen[key] {
				return nil, "", wjInvalid("第 %d 题第 %d 个选项无效或重复。", i+1, j+1)
			}
			seen[key] = true
			fmt.Fprintf(&b, "\n   %d) %s", j+1, option)
		}
	}
	if b.Len() > 32000 {
		return nil, "", wjInvalid("草稿过长，请精简题目或拆分问卷。")
	}
	return &WJPreview{Review: b.String(), Draft: d, LocalOnly: true}, b.String(), nil
}
