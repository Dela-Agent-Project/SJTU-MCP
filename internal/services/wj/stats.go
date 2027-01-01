package wj

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

type ChoiceCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type ChoiceResult struct {
	Title   string        `json:"title"`
	Kind    string        `json:"kind"`
	Choices []ChoiceCount `json:"choices"`
}

type Stats struct {
	Form      Summary        `json:"form"`
	Questions []ChoiceResult `json:"questions"`
	Skipped   int            `json:"skipped"`
}

// Only retrieve aggregate option counts. Never call table-rows, individual
// answer sheets or free-text statistics.
func (c *Client) Stats(ctx context.Context, q Query) (*Stats, string, error) {
	if q.ID <= 0 {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	result, err := core.WithCredential(ctx, c.Store, core.ServiceWJ, core.ValidateToken, func(token, _ string) (*Stats, error) {
		form, err := c.find(ctx, token, q.ID)
		if err != nil {
			return nil, err
		}
		out := &Stats{Form: form, Questions: []ChoiceResult{}}
		path := created + "/" + strconv.Itoa(q.ID)
		var questions []struct {
			ID    int    `json:"id"`
			Kind  int    `json:"type"`
			Title string `json:"title"`
		}
		if err = c.get(ctx, token, path+"/questions", &questions); err != nil {
			return nil, err
		}
		for _, question := range questions {
			if question.Kind != 2 && question.Kind != 3 || len(out.Questions) >= 20 {
				out.Skipped++
				continue
			}
			if question.ID <= 0 {
				return nil, core.NewFailure(core.ErrResponse)
			}
			var chart struct {
				Data []struct {
					Label string `json:"x"`
					Count *int   `json:"y"`
				} `json:"data"`
			}
			if err = c.get(ctx, token, path+"/data/table/"+strconv.Itoa(question.ID), &chart); err != nil {
				return nil, err
			}
			if chart.Data == nil {
				return nil, core.NewFailure(core.ErrResponse)
			}
			choices := make([]ChoiceCount, 0, len(chart.Data))
			for _, p := range chart.Data {
				if p.Count == nil || *p.Count < 0 {
					return nil, core.NewFailure(core.ErrResponse)
				}
				choices = append(choices, ChoiceCount{Label: shared.CleanField(p.Label), Count: *p.Count})
			}
			out.Questions = append(out.Questions, ChoiceResult{Title: shared.CleanField(question.Title), Kind: map[int]string{2: "多选", 3: "单选"}[question.Kind], Choices: choices})
		}
		return out, nil
	})
	if err != nil {
		return nil, "", err
	}
	var b strings.Builder
	b.WriteString(label(result.Form))
	for _, item := range result.Questions {
		fmt.Fprintf(&b, "\n%s（%s）", item.Title, item.Kind)
		for _, v := range item.Choices {
			fmt.Fprintf(&b, "\n  %s  %d", v.Label, v.Count)
		}
	}
	if result.Skipped > 0 {
		fmt.Fprintf(&b, "\n已跳过 %d 题，仅显示前 20 道基础选择题。", result.Skipped)
	}
	return result, b.String(), nil
}
