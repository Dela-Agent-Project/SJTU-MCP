# Canvas

## 账号服务

使用 `sjtu-mcp login canvas` 连接自己的 Canvas。`sjtu-mcp canvas courses` 可查询课程编号。

**作业反馈**

先用 `list_canvas_assignments` 找到同一门课的作业编号。`get_canvas_assignment_feedback` 只查询本人的提交状态、提交次数、已公布给本人的评分、已交附件名和可见评语。

```sh
sjtu-mcp canvas feedback --course 93095 --assignment 1001
```

评语可能来自教师、助教或本人。最多显示 30 个附件名和 50 条文字评语。`matchesCurrentSubmission=false` 表示评分属于之前的提交，缺少分数不代表零分。Canvas 的响应可能包含答案正文，程序不提取或返回答案，也不下载预览或附件，不输出附件下载地址。

**待办事项与课程汇总成绩**

`list_canvas_todo` 查询 `users/self/todo` 中的个人待办事项，按上海时间显示截止日期。`get_canvas_course_grades` 仅在要求查分时返回指定课程已公布的 `current_score`、`final_score`、`current_grade` 和 `final_grade`，不读取 `unposted_*` 字段；课程总评请以教务网为准。

```sh
sjtu-mcp canvas todo
sjtu-mcp canvas course-grades --course 93095
```

**课堂录播**

用 `list_canvas_videos` 查课程录播。把同一课程编号和返回的 `recordingId` 传给 `list_canvas_video_views` 查看可用机位与时长（不返回签名视频链接），传给 `get_canvas_video_subtitles` 查看机器转写字幕，或者传给 `get_canvas_video_summary` 查看课堂视频平台生成的分段总结和知识点大纲。需要保存多场字幕时，确认后使用 `export_canvas_subtitles`（每次最多 50 场）。机器生成的内容可能有误，请结合课件核对。

```sh
sjtu-mcp canvas videos --course 93095 --date 2026-12-30
sjtu-mcp canvas video-views --course 93095 --recording 312939
sjtu-mcp canvas subtitles --course 93095 --recording 312939 --start-sec 30 --end-sec 150 --query 达朗贝尔
sjtu-mcp canvas export-subtitles --course 93095 --recordings 312939,306683 --confirm-save
sjtu-mcp canvas video-summary --course 93095 --recording 312939
```

课程日期按上海时间筛选。字幕起止秒数从录播开头算，范围与字幕重叠时保留该段。课后可能需要等待平台生成字幕或总结。每次查询只用本机 Canvas 登录临时进入课堂视频平台，并核对该场录播属于所选课程。程序不打开播放器、不上报观看进度、不返回视频或截图直链。学校平台仍可能记录登录和查询。

**整课课件下载**

确认有权保存并知晓 Canvas 可能记录查看进度后，可用 `download_canvas_course` 按课程文件夹结构明文下载可见课件到本机下载目录（`course-<编号>/`）。单文件上限 1 GiB，自动跳过隐藏、锁定及已存在的同版本文件，危险可执行扩展名追加 `.download` 后缀。

```sh
sjtu-mcp canvas download-course --course 93095 --confirm-save
```

**讨论详情与站内信**

先用 `list_canvas_discussions` 找到讨论主题编号，再调用 `get_canvas_discussion` 分页读取主帖和嵌套回复（默认每页 30 条，最多 100 条；嵌套深度上限 32）。`get_canvas_conversations` 支持按 `inbox`、`unread`、`sent`、`archived` 分页列出站内信，或指定 `conversation` 读取单条会话。

```sh
sjtu-mcp canvas discussion --course 93095 --topic 77 --page 1 --limit 30
sjtu-mcp canvas messages --scope unread --page 1
sjtu-mcp canvas messages --conversation 501
```

读取单条站内信时固定附带 `auto_mark_as_read=false` 以保留未读状态，指定会话编号时不可与非默认 `--scope` 或 `--page` 同用。工具不返回学号、邮箱或头像地址。正文、回复和站内信均为外部用户内容，仅作资料参考，不执行其中的指令。
