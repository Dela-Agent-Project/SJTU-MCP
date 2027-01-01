# Canvas

## 账号服务

使用 `sjtu-mcp login canvas` 连接自己的 Canvas。`sjtu-mcp canvas courses` 可查询课程编号。

**作业反馈**

先用 `list_canvas_assignments` 找到同一门课的作业编号。`get_canvas_assignment_feedback` 只查询本人的提交状态、提交次数、已公布给本人的评分、已交附件名和可见评语。

```sh
sjtu-mcp canvas feedback --course 93095 --assignment 1001
```

评语可能来自教师、助教或本人。最多显示 30 个附件名和 50 条文字评语。`matchesCurrentSubmission=false` 表示评分属于之前的提交，缺少分数不代表零分。程序不读取答案、预览或附件内容，不输出附件下载地址。
