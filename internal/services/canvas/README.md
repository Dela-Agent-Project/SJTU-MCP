# Canvas

## 账号服务

使用 `sjtu-mcp login canvas` 连接自己的 Canvas。`sjtu-mcp canvas courses` 可查询课程编号。

**作业反馈**

先用 `list_canvas_assignments` 找到同一门课的作业编号。`get_canvas_assignment_feedback` 只查询本人的提交状态、提交次数、已公布给本人的评分、已交附件名和可见评语。

```sh
sjtu-mcp canvas feedback --course 93095 --assignment 1001
```

评语可能来自教师、助教或本人。最多显示 30 个附件名和 50 条文字评语。`matchesCurrentSubmission=false` 表示评分属于之前的提交，缺少分数不代表零分。Canvas 的响应可能包含答案正文，程序不提取或返回答案，也不下载预览或附件，不输出附件下载地址。

**课堂录播**

用 `list_canvas_videos` 查课程录播。把同一课程编号和返回的 `recordingId` 传给 `get_canvas_video_subtitles` 查看机器转写字幕，或者传给 `get_canvas_video_summary` 查看课堂视频平台生成的分段总结和知识点大纲。机器生成的内容可能有误，请结合课件核对。

```sh
sjtu-mcp canvas videos --course 93095 --date 2026-12-30
sjtu-mcp canvas subtitles --course 93095 --recording 312939 --start-sec 30 --end-sec 150 --query 达朗贝尔
sjtu-mcp canvas video-summary --course 93095 --recording 312939
```

课程日期按上海时间筛选。字幕起止秒数从录播开头算，范围与字幕重叠时保留该段。课后可能需要等待平台生成字幕或总结。每次查询只用本机 Canvas 登录临时进入课堂视频平台，并核对该场录播属于所选课程。程序不打开播放器、不上报观看进度、不返回视频或截图直链。学校平台仍可能记录登录和查询。
