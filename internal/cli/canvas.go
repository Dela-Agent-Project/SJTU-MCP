package cli

import (
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/canvas"
)

var canvasCommand = serviceCommand{
	name:    "canvas",
	summary: "查课程、作业、测验、课件和录播",
	help: `sjtu-mcp login canvas  连接服务
  canvas courses [--query <值>] [--page <值>] [--limit <值>]
    列出本人可见的 Canvas 课程
  canvas todo
    查看本人在 Canvas 的待办事项、所属课程与截止时间
  canvas videos --course 编号 [--date YYYY-MM-DD] [--page 页码] [--limit 条数]
    列出可访问的课堂录播、教师、教室与录播编号
  canvas video-views --course 编号 --recording 录播编号
    查看指定课堂录播的可用机位编号和时长，不返回视频链接
  canvas subtitles --course 编号 --recording 录播编号 [--query 关键词] [--start-sec 秒] [--end-sec 秒] [--page 页码] [--limit 条数]
    分页查看课堂视频平台转写的字幕
  canvas export-subtitles --course 编号 --recordings 编号1,编号2 --confirm-save
    确认后批量导出多场录播的机器转写字幕为本机明文文本（最多 50 场）
  canvas video-summary --course 编号 --recording 录播编号
    查看课堂视频平台生成的分段总结与知识点大纲
  canvas syllabus --course 编号
    查看大纲文字，图片和附件请看原页
  canvas groups --course 编号
    查看作业分组与舍弃规则，仅当课程明确启用加权时列出权重
  canvas summary [--course 编号]
    按状态统计作业总数和从上海今天起 7 天到期数，包含未设截止的作业，不列名称和分数
  canvas deadlines [--start YYYY-MM-DD] [--days 天数] [--course 编号] [--query 关键词] [--page 页码] [--limit 条数]
    逐课查作业截止时间，默认从上海今天起 7 天，可选 1 至 90 天。留意跳过的课程编号
    用 --export-ics 明文保存匹配的全部截止时间，含已提交作业。导出时不支持 --page 或 --limit
  canvas missing [--submittable] [--course 编号] [--query 关键词] [--page 页码] [--limit 条数]
    查 Canvas 标记的缺交作业，加 --submittable 只查仍允许提交的项目
  canvas assignments --course <值> [--query <值>] [--page <值>] [--limit <值>]
    查询课程作业与提交状态
  canvas assignment --course 编号 --assignment 作业编号
    查看可读作业的提交方式、日期、要求、评分标准和说明中的文件编号，不读提交内容
  canvas feedback --course 编号 --assignment 作业编号
    查看本人这一份作业的提交状态、已公布评分、附件名和评语
  canvas grades --course 编号 [--query 关键词] [--page 页码] [--limit 条数]
    查看指定课程已公布给本人的作业得分或等级，课程总评请查教务网
  canvas course-grades --course 编号
    查看指定课程在 Canvas 的已公布汇总成绩（不含未公布项），课程总评请查教务网
  canvas quizzes --course 编号 [--query 关键词] [--page 页码] [--limit 条数]
    查看经典测验安排和尝试次数设置，不进入答题，不查询试题
  canvas announcements --course <值> [--query <值>] [--page <值>] [--limit <值>]
    查询课程公告
  canvas recent [--days 天数] [--query 课程名或标题] [--page 页码] [--limit 条数]
    查当前学生身份有效的课程最近发布的公告标题。默认含今天的 7 个上海自然日，可选 1 至 30 天
  canvas discussions --course 编号 [--unread] [--query 标题关键词] [--page 页码] [--limit 条数]
    查看讨论列表，加 --unread 只列未读主题或有未读回复的讨论。不打开单个主题
  canvas discussion --course 编号 --topic 主题编号 [--page 页码] [--limit 条数]
    分页读取单个讨论主题的正文和嵌套回复
  canvas messages [--scope inbox|unread|sent|archived] [--conversation 会话编号] [--page 页码]
    查看站内信列表或单条会话，保留未读状态。指定会话编号时不可与非默认 --scope 或 --page 同用
  canvas folders --course 编号 [--folder 父目录编号] [--query 路径关键词] [--page 页码] [--limit 条数]
    浏览指定课程的文件夹，指定父目录时只列直接子目录
  canvas files --course 编号 [--folder 目录编号] [--query 文件名] [--page 页码] [--limit 条数]
    查课程文件链接，指定目录时只列直接包含的文件
  canvas download --course 编号 --file 文件编号 [--assignment 作业编号] --confirm-save
    课件编号来自 files。下载作业说明中的附件时，使用 assignment 返回的文件编号并加 --assignment 复核链接。
    文件将明文保存到本机。即使保存失败，Canvas 也可能记录查看进度。
    支持 PDF、PPTX、DOCX、XLSX，单文件最大 100 MiB。请确认有权保存再执行。
  canvas download-course --course 编号 --confirm-save
    确认后按目录结构批量下载课程可见课件（单文件最大 1 GiB，跳过隐藏/锁定及已存在的同版本文件）。
    文件将明文保存到本机，Canvas 可能记录查看进度。
  canvas modules --course 编号 [--query 关键词] [--page 页码] [--limit 条数]
    查看教师编排的章节。没有章节的课可以单独查 files 和 pages
  canvas items --course 编号 --module 章节编号 [--query 关键词] [--page 页码] [--limit 条数]
    查章节内的文件、作业、讨论、页面和已知的完成状态
  canvas events --course 编号 [--start 日期] [--days 天数] [--query 关键词] [--page 页码] [--limit 条数]
    按上海日期查课程日历事件，默认从今天起 7 天，不含作业
  canvas pages --course 编号 [--query 关键词] [--page 页码] [--limit 条数]
    按标题查课程页面及其短名 slug
  canvas page --course 编号 --slug 页面短名 --confirm-view
    确认后阅读正文（最多 12000 字），Canvas 可能记为已查看并更新章节进度
  --json  输出结构化数据`,
	run: bindCommand((*services.Client).Canvas, runCanvas),
}

func runCanvas(ctx context.Context, client *canvas.Client, action string, rest []string, out io.Writer) error {
	switch action {
	case "todo":
		pf, err := parseQueryFlags(rest)
		if err != nil {
			return err
		}
		data, text, err := client.ListCanvasTodo(ctx, struct{}{})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "courses":
		pf, page, err := parseListFlags(rest, "limit")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := client.ListCanvasCourses(ctx, canvas.CanvasListQuery{Query: pf.values["query"], Page: page, Limit: limit})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "assignment", "feedback":
		pf, err := parseQueryFlags(rest, "course", "assignment")
		if err != nil {
			return err
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		id, err := parsePosInt(pf.values["assignment"])
		if err != nil {
			return err
		}
		q := canvas.CanvasAssignmentQuery{Course: course, Assignment: id}
		var data any
		var text string
		if action == "feedback" {
			data, text, err = client.GetCanvasAssignmentFeedback(ctx, q)
		} else {
			data, text, err = client.GetCanvasAssignmentRequirements(ctx, q)
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "summary":
		pf, err := parseQueryFlags(rest, "course")
		if err != nil {
			return err
		}
		var q canvas.CanvasSummaryQuery
		if value, ok := pf.values["course"]; ok {
			course, err := parsePosInt(value)
			if err != nil {
				return err
			}
			q.Course = &course
		}
		data, text, err := client.GetCanvasAssignmentSummary(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "syllabus", "groups", "course-grades":
		pf, err := parseQueryFlags(rest, "course")
		if err != nil {
			return err
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		var data any
		var text string
		switch action {
		case "syllabus":
			data, text, err = client.CanvasSyllabus(ctx, canvas.CanvasOutlineQuery{Course: course})
		case "groups":
			data, text, err = client.CanvasAssignmentGroups(ctx, canvas.CanvasOutlineQuery{Course: course})
		default:
			data, text, err = client.GetCanvasCourseGrades(ctx, canvas.CanvasCourseGradesQuery{Course: course})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "download":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "file": true, "assignment": true}, map[string]bool{"json": true, "confirm-save": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		file, err := parsePosInt(pf.values["file"])
		if err != nil {
			return err
		}
		q := canvas.CanvasDownloadQuery{Course: course, File: file, ConfirmSave: pf.bools["confirm-save"]}
		if value, ok := pf.values["assignment"]; ok {
			id, err := parsePosInt(value)
			if err != nil {
				return err
			}
			q.Assignment = &id
		}
		data, text, err := client.DownloadCanvasFile(ctx, q)
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "page":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "slug": true}, map[string]bool{"json": true, "confirm-view": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		data, text, err := client.ReadCanvasPage(ctx, canvas.CanvasReadPageQuery{Course: course, Slug: pf.values["slug"], ConfirmView: pf.bools["confirm-view"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "download-course":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true}, map[string]bool{"json": true, "confirm-save": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		data, text, err := client.DownloadCanvasCourse(ctx, canvas.CanvasCourseDownloadQuery{Course: course, ConfirmSave: pf.bools["confirm-save"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "export-subtitles":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "recordings": true}, map[string]bool{"json": true, "confirm-save": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		var ids []int
		for part := range strings.SplitSeq(pf.values["recordings"], ",") {
			id, err := parsePosInt(strings.TrimSpace(part))
			if err != nil || len(ids) >= 50 {
				return core.NewFailure(core.ErrUsage)
			}
			ids = append(ids, id)
		}
		data, text, err := client.ExportCanvasSubtitles(ctx, canvas.CanvasSubtitleExportQuery{Course: course, Recordings: ids, ConfirmSave: pf.bools["confirm-save"]})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "video-views", "video-summary":
		pf, err := parseQueryFlags(rest, "course", "recording")
		if err != nil {
			return err
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		id, err := parsePosInt(pf.values["recording"])
		if err != nil {
			return err
		}
		q := canvas.CanvasVideoQuery{Course: course, Recording: id}
		var data any
		var text string
		if action == "video-views" {
			data, text, err = client.ListCanvasVideoViews(ctx, q)
		} else {
			data, text, err = client.GetCanvasVideoSummary(ctx, q)
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "discussion":
		pf, err := parseStrictFlags(rest, map[string]bool{"course": true, "topic": true, "page": true, "limit": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := parsePosInt(pf.values["course"])
		if err != nil {
			return err
		}
		topic, err := parsePosInt(pf.values["topic"])
		if err != nil {
			return err
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		data, text, err := client.GetCanvasDiscussion(ctx, canvas.CanvasDiscussionQuery{Course: course, Topic: topic, Page: page, Limit: limit})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "messages":
		pf, err := parseStrictFlags(rest, map[string]bool{"scope": true, "conversation": true, "page": true}, map[string]bool{"json": true})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		if raw, ok := pf.values["scope"]; ok && raw == "" {
			return core.NewFailure(core.ErrUsage)
		}
		var conversation int
		if raw, ok := pf.values["conversation"]; ok {
			conversation, err = parsePosInt(raw)
			if err != nil {
				return err
			}
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		data, text, err := client.GetCanvasConversations(ctx, canvas.CanvasConversationsQuery{Scope: pf.values["scope"], Conversation: conversation, Page: page})
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	case "videos", "subtitles", "assignments", "grades", "announcements", "recent", "discussions", "folders", "files", "deadlines", "missing", "modules", "items", "pages", "quizzes", "events":
		values := map[string]bool{"course": action != "recent", "query": action != "videos", "page": true, "limit": true, "days": action == "recent" || action == "deadlines" || action == "events"}
		if action == "videos" {
			values["date"] = true
		}
		if action == "subtitles" {
			values["recording"], values["start-sec"], values["end-sec"] = true, true, true
		}
		if action == "files" || action == "folders" {
			values["folder"] = true
		}
		if action == "items" {
			values["module"] = true
		}
		if action == "deadlines" || action == "events" {
			values["start"] = true
		}
		pf, err := parseStrictFlags(rest, values, map[string]bool{"json": true, "unread": action == "discussions", "submittable": action == "missing", "export-ics": action == "deadlines"})
		if err != nil || len(pf.positionals) > 0 {
			return core.NewFailure(core.ErrUsage)
		}
		course, err := intFlag(pf.values, "course")
		if err != nil || course == 0 && action != "deadlines" && action != "missing" && action != "recent" {
			return core.NewFailure(core.ErrUsage)
		}
		page, err := intFlag(pf.values, "page")
		if err != nil {
			return err
		}
		limit, err := intFlag(pf.values, "limit")
		if err != nil {
			return err
		}
		q := canvas.CanvasListQuery{Course: course, Query: pf.values["query"], Page: page, Limit: limit}
		var data any
		var text string
		switch action {
		case "videos":
			data, text, err = client.ListCanvasVideos(ctx, canvas.CanvasVideosQuery{Course: course, Date: pf.values["date"], Page: page, Limit: limit})
		case "subtitles":
			id, parseErr := parsePosInt(pf.values["recording"])
			if parseErr != nil {
				return parseErr
			}
			sub := canvas.CanvasVideoSubtitlesQuery{CanvasVideoQuery: canvas.CanvasVideoQuery{Course: course, Recording: id}, Query: q.Query, Page: page, Limit: limit}
			sub.StartSec, err = canvasSecondFlag(pf, "start-sec")
			if err != nil {
				return err
			}
			sub.EndSec, err = canvasSecondFlag(pf, "end-sec")
			if err != nil {
				return err
			}
			data, text, err = client.GetCanvasVideoSubtitles(ctx, sub)
		case "assignments":
			data, text, err = client.ListCanvasAssignments(ctx, q)
		case "grades":
			data, text, err = client.ListCanvasAssignmentGrades(ctx, canvas.CanvasCourseQuery(q))
		case "announcements":
			data, text, err = client.ListCanvasAnnouncements(ctx, q)
		case "recent":
			recent := canvas.CanvasRecentQuery{Query: q.Query, Page: page, Limit: limit}
			if raw, ok := pf.values["days"]; ok {
				days, err := parsePosInt(raw)
				if err != nil {
					return err
				}
				recent.Days = &days
			}
			data, text, err = client.ListCanvasRecentAnnouncements(ctx, recent)
		case "discussions":
			data, text, err = client.ListCanvasDiscussions(ctx, canvas.CanvasDiscussionsQuery{CanvasCourseQuery: canvas.CanvasCourseQuery(q), UnreadOnly: pf.bools["unread"]})
		case "files", "folders":
			folder, parseErr := intFlag(pf.values, "folder")
			if parseErr != nil {
				return parseErr
			}
			filter := canvas.CanvasFolderQuery{CanvasCourseQuery: canvas.CanvasCourseQuery(q)}
			if folder > 0 {
				filter.Folder = &folder
			}
			if action == "files" {
				data, text, err = client.ListCanvasFiles(ctx, filter)
			} else {
				data, text, err = client.ListCanvasFolders(ctx, filter)
			}
		case "events":
			days, e := intFlag(pf.values, "days")
			if e != nil {
				return e
			}
			data, text, err = client.ListCanvasEvents(ctx, canvas.CanvasEventsQuery{CanvasCourseQuery: canvas.CanvasCourseQuery(q), Start: pf.values["start"], Days: days})
		case "quizzes":
			data, text, err = client.ListCanvasQuizzes(ctx, canvas.CanvasCourseQuery(q))
		case "modules":
			data, text, err = client.ListCanvasModules(ctx, canvas.CanvasCourseQuery(q))
		case "items":
			module, parseErr := parsePosInt(pf.values["module"])
			if parseErr != nil {
				return parseErr
			}
			data, text, err = client.ListCanvasModuleItems(ctx, canvas.CanvasModuleItemsQuery{CanvasCourseQuery: canvas.CanvasCourseQuery(q), Module: module})
		case "pages":
			data, text, err = client.ListCanvasPages(ctx, canvas.CanvasCourseQuery(q))
		case "deadlines":
			days, errDays := intFlag(pf.values, "days")
			if errDays != nil {
				return errDays
			}
			if pf.bools["export-ics"] {
				if page != 0 || limit != 0 {
					return core.NewFailure(core.ErrUsage)
				}
				for _, value := range pf.values {
					if value == "" {
						return core.NewFailure(core.ErrUsage)
					}
				}
				data, text, err = client.ExportCanvasCalendar(ctx, canvas.CanvasCalendarQuery{Course: course, Query: q.Query, Start: pf.values["start"], Days: days, ConfirmSave: true})
			} else {
				data, text, err = client.ListCanvasDeadlines(ctx, canvas.CanvasDeadlinesQuery{CanvasListQuery: q, Start: pf.values["start"], Days: days})
			}
		case "missing":
			data, text, err = client.ListCanvasMissing(ctx, canvas.CanvasMissingQuery{CanvasListQuery: q, Submittable: pf.bools["submittable"]})
		}
		if err != nil {
			return err
		}
		return writeOut(out, pf.bools["json"], data, text)
	default:
		return core.NewFailure(core.ErrUsage)
	}
}

// Zero is a valid boundary, distinct from an omitted --end-sec.
func canvasSecondFlag(pf parsedFlags, key string) (*int, error) {
	raw, ok := pf.values[key]
	if !ok {
		return nil, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || !digitsOnly.MatchString(raw) {
		return nil, core.NewFailure(core.ErrUsage)
	}
	return &n, nil
}
