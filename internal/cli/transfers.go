package cli

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/canvas"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/pan"
)

func execute[In, Out any](ctx context.Context, out io.Writer, pf parsedFlags, q In, run func(context.Context, In) (*Out, string, error)) error {
	result, text, e := run(ctx, q)
	if e != nil {
		return e
	}
	return writeOut(out, pf.bools["json"], result, text)
}

// Read sensitive post bodies from stdin, never from shell history.
func writeAction[In, Out any](ctx context.Context, streams IO, args []string, run func(context.Context, In) (*Out, string, error)) error {
	pf, e := parseStrictFlags(args, nil, map[string]bool{"stdin": true, "json": true})
	if e != nil || len(pf.positionals) != 0 || !pf.bools["stdin"] {
		return core.NewFailure(core.ErrUsage)
	}
	var q In
	dec := json.NewDecoder(io.LimitReader(streams.Stdin, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
		return core.NewFailure(core.ErrUsage)
	}
	return execute(ctx, streams.Stdout, pf, q, run)
}

var panCommand = serviceCommand{
	name: "pan", summary: "浏览交大云盘，下载、建目录和上传",
	help: `sjtu-mcp login pan  扫码连接交大云盘
  pan list [--path /]
  pan info --path 远程路径
  pan download --path 远程文件 --confirm-save
  pan mkdir --path 远程目录
  pan upload --path 远程文件 --local-path 本机绝对路径 [--overwrite]
  上传和建目录需要本人在本机确认。支持 --json。`,
	run: bindCommand((*services.Client).Pan, runPan),
}

func runPan(ctx context.Context, c *pan.Client, action string, rest []string, out io.Writer) error {
	flags := map[string]bool{"path": true}
	switches := map[string]bool{"json": true}
	if action == "upload" {
		flags["local-path"] = true
		switches["overwrite"] = true
	}
	if action == "download" {
		switches["confirm-save"] = true
	}
	pf, e := parseStrictFlags(rest, flags, switches)
	p := pf.values["path"]
	if e != nil || len(pf.positionals) > 0 || p == "" && action != "list" {
		return core.NewFailure(core.ErrUsage)
	}
	switch action {
	case "list":
		return execute(ctx, out, pf, pan.Query{Path: p}, c.List)
	case "info":
		return execute(ctx, out, pf, pan.Query{Path: p}, c.Info)
	case "mkdir":
		return execute(ctx, out, pf, pan.Query{Path: p}, c.Mkdir)
	case "download":
		return execute(ctx, out, pf, pan.DownloadQuery{Path: p, ConfirmSave: pf.bools["confirm-save"]}, c.Download)
	case "upload":
		return execute(ctx, out, pf, pan.UploadQuery{Path: p, LocalPath: pf.values["local-path"], Overwrite: pf.bools["overwrite"]}, c.Upload)
	}
	return core.NewFailure(core.ErrUsage)
}

func canvasExtra(ctx context.Context, c *canvas.Client, action string, rest []string, out io.Writer) error {
	flags := map[string]bool{}
	switches := map[string]bool{"json": true}
	switch action {
	case "messages":
		flags["scope"] = true
		flags["conversation"] = true
		flags["page"] = true
	case "search":
		flags["query"] = true
		flags["limit"] = true
	case "todo":
	default:
		flags["course"] = true
	}
	switch action {
	case "discussion":
		flags["topic"] = true
	case "video-views", "video-download":
		flags["recording"] = true
	case "export-subtitles":
		flags["recordings"] = true
	}
	if action == "video-download" {
		flags["view"] = true
	}
	switch action {
	case "download-course", "index", "export-subtitles", "video-download":
		switches["confirm-save"] = true
	}
	pf, e := parseStrictFlags(rest, flags, switches)
	if e != nil || len(pf.positionals) != 0 {
		return core.NewFailure(core.ErrUsage)
	}
	ids := map[string]int{}
	for key := range pf.values {
		switch key {
		case "query", "recordings", "scope":
			continue
		}
		ids[key], e = intFlag(pf.values, key)
		if e != nil {
			return e
		}
	}
	q := canvas.SaveCourse{Course: ids["course"], ConfirmSave: pf.bools["confirm-save"]}
	video := canvas.CanvasVideoQuery{Course: q.Course, Recording: ids["recording"]}
	switch action {
	case "video-views":
		return execute(ctx, out, pf, video, c.Views)
	case "video-download":
		return execute(ctx, out, pf, canvas.VideoDownload{CanvasVideoQuery: video, View: ids["view"], ConfirmSave: q.ConfirmSave}, c.DownloadVideo)
	case "export-subtitles":
		var recordings []int
		for part := range strings.SplitSeq(pf.values["recordings"], ",") {
			id, e := parsePosInt(part)
			if e != nil {
				return e
			}
			recordings = append(recordings, id)
		}
		return execute(ctx, out, pf, canvas.ExportQuery{Course: q.Course, Recordings: recordings, ConfirmSave: q.ConfirmSave}, c.ExportSubtitles)
	case "download-course":
		return execute(ctx, out, pf, q, c.DownloadCourse)
	case "index":
		return execute(ctx, out, pf, q, c.IndexCourse)
	case "search":
		return execute(ctx, out, pf, canvas.Search{Query: pf.values["query"], Limit: ids["limit"]}, c.Search)
	case "messages":
		return execute(ctx, out, pf, canvas.MessageQuery{Scope: pf.values["scope"], Conversation: ids["conversation"], Page: ids["page"]}, c.Messages)
	case "discussion":
		return execute(ctx, out, pf, canvas.TopicQuery{Course: q.Course, Topic: ids["topic"]}, c.Discussion)
	case "todo":
		return execute(ctx, out, pf, struct{}{}, c.Todo)
	case "total":
		return execute(ctx, out, pf, canvas.CourseID{Course: q.Course}, c.Total)
	}
	return core.NewFailure(core.ErrUsage)
}
