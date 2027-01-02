# 账号服务实现笔记

本文记录 9 个需要登录或个人令牌的校园服务在上游接口、身份校验、分页筛选与安全收敛方面的实现约定。返回 [架构与实现思路](../architecture.md) · [公开服务实现笔记](public.md) · [能力清单](../capabilities.md)。

- [教务系统（teaching）](#教务系统teaching)
- [Canvas（canvas）](#canvascanvas)
- [选课社区（jcourse）](#选课社区jcourse)
- [水源社区（shuiyuan）](#水源社区shuiyuan)
- [第二课堂（activity）](#第二课堂activity)
- [交大问卷（wj）](#交大问卷wj)
- [传承交大（share）](#传承交大share)
- [交大云盘（pan）](#交大云盘pan)
- [交大邮箱（mail）](#交大邮箱mail)

---

## 教务系统（teaching）

### 登录与身份验证

本科生和教师从 `i.sjtu.edu.cn` 登录，通过 `make-https` 规则和 `OnWillNavigate` 把该站的 HTTP 回调升级为 HTTPS。研究生从 `yjs.sjtu.edu.cn` 的课表应用登录。两个平台的登录窗口分别限制跳转范围，只允许所选站点和 jAccount。返回后通过 `sess.Cookies.List` 取得含 `HttpOnly` 的受限域 Cookie。研究生连接只保留 jAccount 和交大父域的 Cookie，验证和日常查询都用这些 Cookie 临时进入研究生平台。验证通过后，身份和凭据一起加密保存。教学信息服务网遇到 `901` 时会尝试续期一次。两个平台的 HTTP 403 均按拒绝访问处理。

登录和刷新状态共用 `teaching.Client.CheckTeaching`。本科生（`student`）和研究生（`graduate`）分别用对应平台的本人课表验证，课表为空时也接受结构正确的响应。旧版没有 `role` 的登录沿用本科生默认值，查询续期只更新 Cookie。成功重新登录才会替换原来的一份凭据。

教师（`teacher`）请求[教务主页](https://i.sjtu.edu.cn/xtgl/index_initMenu.html)，根据 [pysjtu 主页样例](https://github.com/PhotonQuantum/pysjtu/blob/570889f73ab783fb85b8d6a923ae5a19dafb3188/tests/resources/website/index_initMenu.html) 检查非空的 `sessionUserKey`，若角色菜单明确选中学生则提示核对身份。主页只用于确认登录，实际权限由学校决定。

`TeachingToolRoles` 给桌面连接面板、离线搜索和 MCP 工具说明提供统一的身份范围。MCP 工具列表保持稳定，每次调用重新核对已保存的身份。课表、空档和课表日历共用 `teachingSession.timetable`，按本次教务会话的身份选择数据源。教师查本人本科授课课表，若指定 `graduate=true` 或查询学生个人信息，程序在联网前拒绝请求。研究生连接在 `withTeaching` 内拦截所有本科平台工具，包括成绩、培养方案下载和开课信息。研究生考试日历导出会在请求前单独说明限制。

### 教师授课课表

对照[学院通知](https://me.sjtu.edu.cn/bkjx/tg_tzgg/3362.html)和[教务网教师课表脚本](https://i.sjtu.edu.cn/js/comp/jwglxt/pkgl/kbcx/jskbcx.js)，在教师主页核对了「信息查询 → 个人课表查询」入口（`N2150`）。`teacherTimetable` 向 `/kbcx/jskbcx_cxJsKb1.html?gnmkdm=N2150` 提交学年 `xnm`、学期 `xqm`、`kzlx=ck` 和 `djsktkb=0`。由登录会话确定本人，不接受调用方指定工号，也不调用学生课表接口。返回结果中 `teacher=true` 表示教师授课课表。

### 研究生课表

研究生连接默认查询[研究生应用管理平台](https://www.gs.sjtu.edu.cn/zwgk/glxxxtczzn)，本科生也可通过 `graduate=true` 单次指定该平台。研究生平台查询使用当前登录的临时副本，查询结束即丢弃临时 Cookie。课表只查本人，沿用原有的退出和换号检查。

### 节次与课表空档

参考[教务处上课时间表](https://jwc.sjtu.edu.cn/info/1041/1110.htm)及 [Dela Wiki 日历示例](https://github.com/Chang-Yo/Dela/wiki/Recipe-Calendar)，内置第 1 至 12 节和晚间 11 至 13 节连上的起止时间。按上海日期查询本人课表，核对日期和星期，合并重叠节次，再计算第 1 至 12 节的空档。遇到未识别的节次时原课表仍可查，空档计算停止。空档结果不含课程名、教师姓名和教室。

教师课表接口返回整学期安排。程序在本机按 `kbList` 的周次 `zcd` 和星期 `xqj` 筛选，按 `jc` 或 `jcs` 解析节次。未指定星期或单日时，另列 `sjkList` 实践课。单日、本周和下周查询按内置校历核对教学周。校历无法确定日期时，仍可查整学期或按周数查询，无法核实的日期留空。教师课表空档只反映教务网的常规本科授课安排，不含实践课、监考和研究生教学安排。

研究生课表按教学班关联排课和课程信息，按 `ZCBH` 从左至右逐周读取，合并同一班级、教师、教室和周次内的连续节次。用各班首次上课日期和最早排课反推第一周周一。缺少有效日期或推算结果冲突时，仅提供全学期或指定周次的常规排课。起止时间采用[研究生院上课时间表](https://www.gs.sjtu.edu.cn/post/detail/Z3MzNjY)。

### 单日调课对照

参考 [sjtu-agent](https://github.com/kuan-er/sjtu-agent) 的调休场景。只有按 `date` 查一天时才对照[校历与调课](public.md#校历与调课)所列日期表，保留原记录。调课日按通知指定的教学周与星期算出参考日期，在同一次登录内核对该日期的教务网课表，独立列出参考日及课程，不对参考日再次调课。空档只取两份课表均未排课的节次。校级放假日仍保留原始排课供核对。整周查询与日历文件沿用常规排课。

### 课表日历

本科生指定周用教务网返回的日期，导出全学期时用同一次登录查询学期课表和第一周周一。教师授课日期按内置校历核对，研究生课表按上述首次上课日期推算。全学期导出按周次分段展开单双周，去重后写入 [RFC 5545](https://www.rfc-editor.org/rfc/rfc5545.html) 日历。日期、周次或节次无法确认时停止导出。[golang-ical](https://github.com/arran4/golang-ical) 处理中文折行和文本转义，时间按上海时区转换成 UTC。仅接受本次确认，沿用培养方案的下载目录与独占文件创建机制。文件明文保存，不导入、不发布订阅链接。仅导出普通授课日程，单列的实践课只报告条数。

### 研究生考试安排

研究生连接或学生指定 `graduate=true` 时，`exam_schedule` 使用研究生应用管理平台[「我的考试」](https://www.gs.sjtu.edu.cn/post/detail/Z3MzODQ5)的独立应用入口及 `wdksxxcx.do`，借用现有 jAccount 会话，临时 Cookie 不写回。查询限定登录页面本人的学号、指定学期、已发布且存在考试安排的记录，并核对返回学号、学期、发布状态及分页。只输出课名、课程号、日期时间、个人考场（`JASMC`）和考试类型。不返回身份、其他考场或记录编号。研究生暂不支持考试日历导出。

### 本科考试日历

沿用 `exam_schedule` 的教务网查询，同一次登录读取一个学期的所有页，核对页数、总条数和返回的学年学期标记。换号、学期冲突、重复场次或日期异常时停止。参考 [Dela 日历实践](https://github.com/Chang-Yo/Dela/wiki/Recipe-Calendar)、[pysjtu 考试字段](https://github.com/PhotonQuantum/pysjtu/blob/master/pysjtu/models/exam.py)和[社区考试日历转换](https://github.com/youyeyejie/SJTU-Exam-Schedule-to-ICS-Converter)。按上海时间解析 `kssj` 中的 `YYYY-MM-DD(HH:MM-HH:MM)`，不推算时长。未排时间的记录单独计数。沿用课表日历的确认和文件保存方式，日历正文只含课名（缺失时用考试名称）、起止时间、校区与考场，不含学号、座位号或教学班编号。

---

## Canvas（canvas）

使用个人令牌在线校验。查询示例和返回范围另见 [internal/services/canvas/README.md](../../internal/services/canvas/README.md)。

### 作业截止时间与缺交清单

参考 [Dela Wiki 的交大实例记录](https://github.com/Chang-Yo/Dela/wiki/Canvas)和[日历示例](https://github.com/Chang-Yo/Dela/wiki/Recipe-Calendar)。交大的日程接口可能为空。`list_canvas_deadlines` 从[学生身份有效的课程](https://developerdocs.instructure.com/services/canvas/resources/courses)逐门读取[作业](https://developerdocs.instructure.com/services/canvas/resources/assignments)的 `due_at`，在同一次登录状态下跟完分页，按上海日期筛选、排序后分页。没有截止时间的作业单独计数。单课无权限或资源不存在时返回被跳过的课程编号，令牌失效或网络错误则中止。`list_canvas_missing_assignments` 读取[本人的缺交清单](https://developerdocs.instructure.com/services/canvas/resources/users#method.users.missing_submissions)，避免从截止时间猜测缺交。两项仅返回作业标题、时间、状态、课程信息和按编号构造的站内链接。

### 单份作业反馈和课堂录播

作业反馈只取本人记录，核对作业编号、评分公布时间和评语可见性。录播查询使用 Canvas 令牌打开指定课程的工具入口，只跟随预期的登录路径。课堂视频平台使用独立的临时凭据。字幕和总结查询先核对录播属于所选课程，不启动播放器。用 `go test -count=1 ./internal/services/canvas` 覆盖登录跳转、跨课编号、隐藏评分和暂缺字幕等情况。

### 作业状态总览

参考 [openclaw-sjtu](https://github.com/xhh678876/openclaw-sjtu) 的作业总览需求和 [Canvas 提交记录](https://developerdocs.instructure.com/services/canvas/resources/submissions)。`get_canvas_assignment_summary` 与截止时间清单共用逐课查询，每门课全部页面成功后才计数。`byStatus` 含无截止日期的作业，`dueByStatus` 仅含上海当天至第七天到期的子集。按已豁免、需重交、缺交、已批改、已迟交、已提交、线下或无需提交、未提交、状态未知的顺序，每项归入首个匹配状态。JSON 省略数量为零的状态，读取时按零处理。只返回数量、日期范围和跳过的课程编号。

### 课程日历

按 [Calendar Events](https://developerdocs.instructure.com/services/canvas/resources/calendar_events) 限定 `type=event` 和一门课的 `context_codes[]`，在本机按上海日期筛选。分班事件仅在 `effective_context_code` 与所查课程一致时显示。跳过隐藏的总安排和[随课程返回的预约](https://github.com/instructure/canvas-lms/blob/master/app/models/calendar_event.rb#L165-L208)。全天事件优先用 `all_day_date`。不读取参与人、会议链接或个人日历。

### 课程资料

按 [Modules](https://developerdocs.instructure.com/services/canvas/resources/modules) 和 [Pages](https://developerdocs.instructure.com/services/canvas/resources/pages) 分别查询章节、条目、页面目录和指定页面。没有章节的课程仍可从文件或页面目录查找资料。工具只返回 Canvas 站内入口，不转发文件签名地址和外部工具链接。页面短名 `slug` 限单个路径片段，响应须与请求一致。正文转为最多 12,000 字的纯文本，不加载页面内资源。按 [Canvas 正文处理](https://github.com/instructure/canvas-lms/blob/master/lib/api/v1/wiki_page.rb)和[章节完成规则](https://github.com/instructure/canvas-lms/blob/master/app/models/context_module.rb)，读取正文时服务端可能记为已查看并满足 `must_view`。因此 `read_canvas_page` 标为非只读，调用方取得本次确认后须传 `confirmView=true`，命令行对应 `--confirm-view`。目录不请求正文。解析失败不会返回原始 HTML，正文及标题中带查询串的链接会被省略。

### 单份作业要求

参考 [SJTU Canvas Skill](https://github.com/xhh678876/sjtu-canvas) 的作业要求提取场景和 [Canvas 作业列表](https://developerdocs.instructure.com/services/canvas/resources/assignments)。`get_canvas_assignment_requirements` 用 `assignment_ids[]` 限定课程下的一份作业，应用本人覆盖日期，避开会[记录章节读取的详情接口](https://github.com/instructure/canvas-lms/blob/master/app/controllers/assignments_api_controller.rb#L1157-L1174)。只接受课程和作业编号匹配、已发布的唯一记录。[Canvas 的说明可见性判断](https://github.com/instructure/canvas-lms/blob/1c9f0bb8013ed69c4f2efe11fd483025469b7e6c/app/models/abstract_assignment.rb#L1958-L1963)允许已锁定的作业在 `lock_info.can_view=true` 且无 `context_module` 限制时展示说明。要求最多 12,000 字，评分标准取前 30 条的标题与说明。`linkedFiles` 只保留说明中前 30 个不同的本课程文件编号和链接文字。仅 GET 列表，不请求提交、评分结果、图片、附件或外部工具。平台仍可能记录列表访问。Canvas 会[将未设置的作业次数写成 -1](https://github.com/instructure/canvas-lms/blob/master/lib/api/v1/assignment.rb#L159)，[经典测验另有自己的次数限制](https://github.com/instructure/canvas-lms/blob/master/app/models/quizzes/quiz.rb#L462-L488)。仅全部提交方式均为 Canvas 原生在线提交时，才展示作业次数设置。

### 本人作业评分

参考 [sjtu-canvas](https://github.com/xhh678876/sjtu-canvas)、[Assignments](https://developerdocs.instructure.com/services/canvas/resources/assignments) 和 [Submissions](https://developerdocs.instructure.com/services/canvas/resources/submissions)。单独查询一门课，使用同一登录核对本人、课程和作业编号。只列已发布作业中，未豁免且[本人记录](https://github.com/instructure/canvas-lms/blob/master/app/models/submission.rb)上 `posted_at` 已到的评分。分批公布时，其他人的未公布记录也会影响[整份作业的 muted 标志](https://github.com/instructure/canvas-lms/blob/master/lib/mutable.rb)，因此按本人记录判断。区分零分、没有分数和旧版提交评分。原作业、提交状态和截止日期工具不输出得分。

### 作业日历

`export_canvas_deadline_calendar` 复用截止时间查询的一次登录和完整结果，先在服务层按上海日期、课程、关键词筛选，再决定分页展示或整批导出。缺少截止时间的作业只计数，跳过的课程编号写入导出提示。每条日历项只含必要的课名、作业名、时间和事件标识，不写入成绩、提交记录和附件链接。截止时间是单个时刻，用 UTC 标记且不占用空闲时间。重复导出同一份作业会生成同一事件标识，导入客户端是否去重取决于客户端实现。

### 测验安排

沿用 [Dela Wiki 的交大端点记录](https://github.com/Chang-Yo/Dela/wiki/Canvas)与 [Canvas 经典测验列表](https://developerdocs.instructure.com/services/canvas/resources/quizzes)。仅 GET 指定课程的 `quizzes` 列表，不调用[开始测验](https://developerdocs.instructure.com/services/canvas/resources/quiz_submissions)或题目接口。区分开放、截止和关闭时间。输出仅保留安排信息，不返回访问码、题目、说明、IP 限制或带参数的链接。未开通或找不到目录时单独提示，可另查课程作业及章节。

### 大纲与考核设置

使用 [Courses](https://developerdocs.instructure.com/services/canvas/resources/courses) 和 [Assignment Groups](https://developerdocs.instructure.com/services/canvas/resources/assignment_groups)。只有大纲查询请求 `syllabus_body`。作业分组查询在同一次登录下核对课程编号和 `apply_assignment_group_weights`，再读完整分组列表。只有明确启用加权才返回平台权重，未设置的数值不作零分处理。保留舍弃规则和例外作业编号，供对照作业列表，不计算或修改成绩。

### 文件夹

参考 [Canvas 文件与文件夹](https://developerdocs.instructure.com/services/canvas/resources/files)与 [Dela Wiki 文件目录](https://github.com/Chang-Yo/Dela/wiki/Canvas)。仅请求 `courses/{course}/folders` 或 `courses/{course}/files`，文件夹还要核对所属课程。保留完整路径和父目录编号，按 `parent_folder_id`、`folder_id` 筛直接子项，再分页。隐藏项跳过，锁定项注明状态。文件只返回需登录的页面入口，省略带参数的链接。仍沿用最多 20 个上游分页的限制。

### 指定课件下载

参考 [SJTU Canvas Skill](https://github.com/leinfinitr/sjtu-canvas-skill)、[Dela Wiki 下载链路](https://github.com/Chang-Yo/Dela/wiki/Recipe-Course-Downloader)、[课程文件接口](https://developerdocs.instructure.com/services/canvas/resources/files)与 [Canvas 对查看进度的处理](https://github.com/instructure/canvas-lms/blob/master/app/controllers/files_controller.rb)。只用课程内的 `courses/{course}/files/{file}`，检查文件编号、当前用户的隐藏和锁定状态。请求同一文件在 `oc.sjtu.edu.cn` 的下载地址时才附本人令牌。仅跟随一次到 `s3.jcloud.sjtu.edu.cn` 的 HTTPS 签名链接，用无 Cookie、无令牌的新请求接收文件流。两段网址和签名不返回、不落日志。按元数据限制长度，核对实际大小与文档格式，再确认登录身份未变。只在本机保留文档，不解压、不打开。访问文件本身可能计入章节进度，工具标为非只读。

[仅通过链接访问的文件](https://community.instructure.com/en/instructure/kb/articles/662851-how-do-i-restrict-files-and-folders)可能在目录中隐藏。[Canvas 分别判断目录可见性和下载权限](https://github.com/instructure/canvas-lms/blob/1c9f0bb8013ed69c4f2efe11fd483025469b7e6c/lib/api/v1/attachment.rb#L83-L94)。下载时传入 `assignment`，服务端用同一次登录重新查询该课程的作业，确认说明可读且 `linkedFiles` 仍包含目标编号后，才会查询文件信息。只有通过这项核对才能下载目录隐藏的文件。文件本身锁定、权限字段缺失或下载地址无效时均拒绝保存。

### 待办、课程汇总成绩、录播机位与批量导出

- `list_canvas_todo` 跟随 `users/self/todo` 分页，清洗课程与作业字段并将截止时间转为上海时间。
- `get_canvas_course_grades` 读取 `courses/{course}/enrollments?user_id=self&type[]=StudentEnrollment`，仅解码 `current_score`、`final_score`、`current_grade` 和 `final_grade`，绝不读取 `unposted_*`。
- `list_canvas_video_views` 在 `withRecording` 校验归属后调用 `v1/course_vod_urls_new`，严格校验 `live.sjtu.edu.cn` / `videos.sjtu.edu.cn` 的 HTTPS `.mp4` 链接与正数机位号，只输出机位号与时长，绝不返回签名 URL。
- `export_canvas_subtitles` 复用 `videoTranscript`，单次 `WithCredential` 校验录播归属并去重（1 至 50 场），无字幕场次跳过，跨课编号记入失败，遇取消、限流或鉴权错误中止，需 `confirmSave=true`。
- `download_canvas_course` 复用 `canvasDocumentStream` 与 `account.SaveStream`（单文件上限 1 GiB），以 `filepath.EvalSymlinks` 与 `filepath.Rel` 校验目录不越界，拒绝 `.`/`..` 目录段；有 `updated_at` 时按账号与更新时间哈希生成确定性版本名并跳过同大小已有文件；危险扩展名经 `account.SafeAttachmentBase` 追加 `.download`。

### 跨课程近期公告

参考 [sjtu-agent](https://github.com/kuan-er/sjtu-agent) 的通知汇总场景和 [Announcements](https://developerdocs.instructure.com/services/canvas/resources/announcements)。与作业清单共用当前学生课程列表。按上海自然日计算时间范围，每组至多 20 门，指定课程编号、起止时间和 `active_only=true`。遇到无权限或课程不存在时，仅对该组逐门重查。校验公告所属课程、发布时间，按课程和编号去重后统一排序、分页。返回标题和链接，不输出正文、作者和附件。

### 讨论目录

参考 [Discussion Topics](https://developerdocs.instructure.com/services/canvas/resources/discussion_topics) 和 [Canvas 控制器](https://github.com/instructure/canvas-lms/blob/master/app/controllers/discussion_topics_controller.rb)。只用指定课程的主题列表，按最近活动排序。[Canvas 模型](https://github.com/instructure/canvas-lms/blob/master/app/models/discussion_topic.rb) 在发布和编辑时也可能更新 `last_reply_at`，因此显示为最近活动。平台可能记录列表访问。正文、作者、头像、附件地址和回复不返回。保留主题已读状态与未读回复数的区别。在本机筛选后分页。公告仍单独查询，公告中带查询参数的链接文字也会省略。

### 讨论详情与站内信

`get_canvas_discussion` 先请求 `courses/{course}/discussion_topics/{topic}` 并核对主题编号，再请求 `.../view`。参与者仅映射 `id` 与清洗后的 `display_name`，主帖正文上限 8,000 字，回复正文上限 4,000 字，均经 HTML 清洗与控制字符过滤。回复树递归展平时限制深度上限 32，再按 `page`/`limit`（默认 30，上限 100）在本机分页。`get_canvas_conversations` 列表模式按 `scope`（`inbox`、`unread`、`sent`、`archived`）请求每页 30 条，校验同源 `Link` 头判定 `nextPage`，摘要上限 500 字；单会话模式固定附加 `auto_mark_as_read=false` 并核对会话编号，正文上限 8,000 字，不返回邮箱或头像。

---

## 选课社区（jcourse）

使用个人 API Key 在线校验。

- **热度和评分**：参照 [jCourse 官方 skill](https://github.com/SJTU-jCourse/jcourse-skill/blob/main/skills/jcourse/references/api_zh_CN.md)和后端的[热度周期](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/domain/course/hot.go)、[评分趋势](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/infrastructure/repository/review.go)。复用个人 API Key，仅 GET `course/hot` 和 `course/{id}/review/trend`。榜单保留服务端顺序和周期编号，活跃分与课程平均星级分别展示。分学期统计排除未标学期的点评。
- **筛选**：按[课程筛选实现](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/infrastructure/repository/course.go)和[教师课程查询](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/application/course_query.go)处理。类别和年级各用重复参数传递，同一字段内取并集。课程和主讲教师的课程均可按关键词、院系等条件查询。排序仅开放后端明确实现的综合分和点评条数，未采用文档中会回退到按课号排序的 `rating_avg`。筛选项及计数直接读服务端，历史学期仅作参考。
- **点评**：依据[点评查询实现](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/application/review_query.go)和 [Dela Wiki 实测](https://github.com/Chang-Yo/Dela/wiki/Course-Community)。单课、全站、本人关注三个范围各走指定的只读接口。全站查询由服务端排除已忽略课程。单课点评可先查看有评价的学期和各星级数量。校验点评与课程编号，列表正文限 4,000 字，单条限 12,000 字，不返回作者编号、本人投票或管理备注。
- **个人清单**：依照 [jCourse 官方技能](https://github.com/SJTU-jCourse/jcourse-skill/blob/main/skills/jcourse/references/api_zh_CN.md)和[选课记录查询实现](https://github.com/SJTU-jCourse/next/blob/main/backend/internal/application/course_enrollment_query.go)，显式选择 `enrolled`、`followed` 或 `ignored`。选课记录由社区一次返回，在内存中按本人的选课学期筛选后分页。关注、忽略列表分别由服务端分页。只读本人的指定清单，省略记录编号和时间，不发起教务同步。
- **本人点评与积分**：`list_my_jcourse_reviews` 与 `get_my_jcourse_points` 在同一凭据快照内解析当前账号的 `uid` 后访问 `user/{uid}/...`，不接受也不返回账号编号、用户名或邮箱。
- **教师详情与社区公告**：`get_jcourse_teacher` 读取 `teacher/{id}` 并核对返回的教师编号与非空姓名；`list_jcourse_announcements` 读取 `announcement/`，兼容数组与分页对象 `results` 两种格式，在 `content` 为空时回退到 `message`，并清洗控制字符与限制正文长度。

---

## 水源社区（shuiyuan）

采用一次性 RSA-2048 OAEP（SHA-1）密钥协商且仅申请只读权限。

`list_shuiyuan_tags` 读取 `/tags.json` 后过滤 `pm_only` 标签，并在本机完成筛选与分页。`list_shuiyuan_bookmarks` 在同一会话内解析当前用户名，过滤已删除、隐藏及私信书签。`list_shuiyuan_notifications` 固定以 `recent=true&silent=true&limit=30` 只读最近一页，不改变已读状态，先过滤私信、聊天与未知类型，再应用 `unreadOnly` 筛选。

---

## 第二课堂（activity）

从 `https://activity.sjtu.edu.cn/auth` 开始，等站点完成认证并写入本站的 `IMPSA-Token` Cookie。网页自行完成授权码交换，随后调用 `LoginToken` 在线验证，单独加密保存站点令牌。

使用独立站点令牌，登录只拿 `profile` 的 ID 核验会话。服务端可能在 HTTP 200 中返回业务码 401。普通列表的总数在顶层，热门列表用 `activity_id`，详情拆成 `base_info` 和 `sign_up_info`。只发送固定站点的 GET 请求，不返回联系人、报名表或跳转报名链接。参考 [Dela 接口记录](https://github.com/Chang-Yo/Dela/wiki/Activity) 和 [思源极客的第二课堂实现](https://github.com/SJTU-Geek/sjtu-mcp-contrib/blob/main/scripts/sjtu_activity.py)。

---

## 交大问卷（wj）

从 `https://wj.sjtu.edu.cn/questionnaire/list` 开始，只读取问卷域名上的 `sjtu_token`。网页自行完成授权码交换，随后调用 `LoginToken` 在线验证，单独加密保存站点令牌。

只向 `wj.sjtu.edu.cn` 发送独立登录令牌。程序在读取详情和选择题汇总前，先在本人创建的问卷中核对编号。写入在本机串行进行，每次写请求前核对登录会话。创建只填写刚新建的空白问卷并回读。发布前读取本人未发布、无答卷的基础草稿。可选的 `version` 绑定本次登录、问卷编号、题目及主要设置，省略时使用当前草稿。服务器校验与发布是两个请求，其他窗口同时编辑仍可能改变发布内容。网络异常时请核对官网，不自动重试。用 `go test -count=1 ./internal/services/wj ./internal/cli ./internal/mcpserver -run TestWJ` 在模拟站点验证流程，无需真实发布。

---

## 传承交大（share）

从 `https://share.dyweb.sjtu.cn/` 开始，允许用户点击后打开受相同限制的 jAccount 子窗口。程序只在传承交大原页面读取 `localStorage` 的 `token`。网页自行完成授权码交换，随后调用 `LoginToken` 在线验证，单独加密保存站点令牌。

只向 `api-v2.share.dyweb.sjtu.cn` 发送独立的 `Auth` 头，登录校验用资料类型。课程搜索使用 `prompt/course`，资料按 `material` 的 `classes` 和 `unarchived` 展开。部分已归档资料的课程、班级编号与当前分组不同，筛选和链接沿用[传承交大课程页](https://share.dyweb.sjtu.cn/)的课程编号和外层班级编号。先过滤网站隐藏的资料，再去重、计数和分页，因此可见数量可能与搜索页标注不同。见 [Dela 的接口实测](https://github.com/Chang-Yo/Dela/wiki/Share) 和 [传承交大 MCP](https://github.com/Flagwill/SJTU_SHARE_MCP)。

清单直接读取 `like_count`、`hate_count` 和 `comment_count`。单份资料的评价先用 `material/get/{id}` 核对资料，再查其下的 `comments` 或 `comments/{commentId}/replies`。资料的评论数包括回复，分页则使用各接口自己的 `count`。主评论附带的回复预览可能不完整，回复单独分页读取。已删除或折叠的评论保留状态和回复入口，省略正文。工具不返回作者账号、昵称、头像或举报记录。

课程清单的 `has_purchased` 在兑换后仍可能为假。遇到这种情况，用最近 6 条兑换记录补全当前页的已兑换标记。其余条目的状态留空。兑换和下载都用 `material/get` 核实当前账号是否已拥有该资料。调用方负责取得用户授权，服务端直接执行，无需 MCP 确认表单。购买时可以传入 `expectedPoints` 限定标价，下载时可以传入 `output` 指定本机目录或文件路径。

站点的 `material/purchase` 通过 GET 扣分。兑换前复核标价，使用独立 HTTP/1.1 连接提交一次，随后核对资料详情。下载工具只处理已拥有的资料，向 `material/download` 请求临时地址，再向 `s3.jcloud.sjtu.edu.cn` 发起不带登录信息的 HTTPS 请求。签名地址不会返回给客户端。

`get_sjtu_share_points` 仅从 `user/profile` 提取积分余额。`list_sjtu_share_my_records` 支持 `purchases`、`uploads`（均由站点固定每页 6 条）和 `point_logs`（支持按类型筛选及自定义每页条数）。

---

## 交大云盘（pan）

从 `pan.LoginURL` 启动独立 jAccount 窗口，允许导航到 `pan.sjtu.edu.cn`、`jaccount.sjtu.edu.cn` 及 `jaccount-api.sjtu.edu.cn`。在 `LoadURL` 之前注册 `OnWillNavigate`，回调返回 `pan.sjtu.edu.cn` 且带 `code` 查询参数时立即拦截导航，避免 SPA 提前消耗一次性授权码；同时保留 `OnDidNavigate` 作为兜底。程序以 `POST /user/v1/sign-in/verify-account-login/xpw8ou8y` 换取 `userToken`，再经 `POST /user/v1/space/1/personal` 核验非空 `libraryId`、`spaceId` 与 `accessToken` 后加密保存。

目录列表（`GET /api/v1/directory/...`，`page_size=200`）最多翻 50 页，元数据接口附带 `info=` 参数并校验类型为 `file` 或 `dir`。新建目录使用 `PUT /api/v1/directory/...?conflict_resolution_strategy=ask`。下载和上传只允许跳转到 `https` 且无自定义端口/userinfo 的 `pan.sjtu.edu.cn`、`*.sjtu.edu.cn`、`*.myqcloud.com`、`*.tencentcos.cn` 主机；下载重定向不携带登录凭据，使用 `account.SaveStream` 流式写盘（`maxBytes=0`，不限体积，硬链接发布防覆盖）。上传通过 `account.OpenUpload` 校验本机普通文件（拒绝相对路径、符号链接和非常规文件），按 4 MiB 分块、每 50 片一批申请/续期票据，剥离 `cookie`/`proxy-authorization`/`host`/`content-length` 头，逐块复核 SHA-256 及整文件摘要后提交 `confirm`；默认 `ask`，仅显式 `overwrite=true` 时覆盖。非 GET 请求遇网络异常、5xx 或非法响应体时统一返回不确定提示，不自动重试。

---

## 交大邮箱（mail）

通过强制 TLS 校验的只读 IMAP（`EXAMINE`）在线查询，不改变已读状态。

邮箱计数和查信共用 [IMAP SEARCH](https://www.rfc-editor.org/rfc/rfc9051#section-6.4.4) 条件。`flagged` 表示星标，`unread` 排除已读，所有条件同时生效，排除标记为已删除的信件。收件日期含起点、不含终点。条件会发往交大邮箱服务器，`query` 由服务器查邮件头与正文。`count_sjtu_mail` 只统计服务器返回的匹配编号，不请求信件摘要、正文或附件，只输出 `total`。
