# 能力清单与工具目录

本文汇总 SJTU-MCP 的全部账号服务、公开查询服务、按服务配置示例及隐私与安全边界。返回 [README](../README.md) · [命令行速查](cli.md) · [架构说明](architecture.md)。

---

## 能力概览

运行 `sjtu-mcp tools` 可查看当前版本的工具清单和总数。工具按用途分组。下表中的 `jwc`、`dining` 等服务标识可传给 `--services`。选中一个服务会启用它的全部工具。

桌面「校园服务」中按 `/` 聚焦搜索框，输入 `Canvas 截止` 或 `日历 课表`，点击结果中的工具名即可复制。按 `Esc` 清空。搜索只查本机工具目录，结果会标明是否需要登录。

命令行用 `sjtu-mcp tools` 按分类浏览，或用 `sjtu-mcp tools --query "巴士 时刻表"` 查找工具名。多个词用空格分隔，顺序不限，需同时匹配。

**首次接入建议按需启用。** 只查校历、食堂和校园巴士时，用 `sjtu-mcp config --services jwc,dining,bus` 生成配置。要启用全部无需登录的工具，用 `sjtu-mcp config --services public`。[按服务配置 Agent](#按服务配置-agent)

### 账号服务

启用账号服务后，客户端可读取相应的个人数据，并可能把结果发送给模型服务商。请先了解[隐私与安全边界](#隐私与安全边界)。

| 服务与标识 | 能力概览 | 登录方式 |
| --- | --- | --- |
| **教务系统** `teaching` | 本科生和研究生按各自平台查课表和考试，教师查本人本科授课课表。三种身份均可查空档、导出课表日历。本科生另可查成绩、GPA 和修业进度。本科生和教师可按权限查开课信息、教学大纲、教学进度与培养方案 | 选择本科生、研究生或教师，在独立窗口登录 jAccount |
| **Canvas** `canvas` | 查大纲、考核设置、待办、章节、页面正文、跨课程截止时间、测验安排、作业反馈与评分、课程汇总成绩、录播机位与字幕（支持批量导出）、总结、公告、讨论及课件，可下载单份或整课课件 | Canvas 个人访问令牌（仅限本人本机使用） |
| **选课社区** `jcourse` | 搜索课程与教师、查看周榜月榜、分学期评分、星级分布、同学点评及本人点评与积分 | 选课社区个人 API Key |
| **水源社区** `shuiyuan` | 按分类或标签查主题、搜索与分页读帖、查本人书签和通知 | Discourse 只读授权（需先取得社区书面许可） |
| **第二课堂** `activity` | 查类型、活动安排、热门活动和本人报名状态 | 在独立窗口登录 jAccount |
| **传承交大** `share` | 搜索课程、查看往年资料和评价、查本人积分与记录、用积分兑换资料、下载到指定位置 | 在独立窗口登录 jAccount |
| **交大问卷** `wj` | 本地预览、创建草稿、发布本人问卷，查询回收数和选项统计 | 在独立窗口登录 jAccount |
| **交大云盘** `pan` | 浏览目录、查看元数据、下载文件（不限大小）、新建目录、分块上传与覆盖文件 | 在独立窗口登录 jAccount |
| **交我办** `jwb` | 读取、校验和预填支持的 InfoPlus 表单，暂存至本人待办 | 本机独立 WebView 登录，`sjtu-mcp jwb logout` 单独退出 |
| **交大邮箱** `mail` | 列出文件夹、按条件计数、搜索未读或星标邮件、纯文本读正文、下载指定附件 | 交大邮箱地址与密码（TLS 只读 IMAP） |

**选择教务身份**。在「校园服务 → 教务系统 → 连接」选择身份，再点「使用 jAccount 登录」。已有连接请点「管理 → 重新连接」。连接后用 `sjtu-mcp status teaching` 核对当前身份。

| 身份 | 登录命令 | 验证方式和工具范围 |
| --- | --- | --- |
| 本科生 | `sjtu-mcp login` | 用[教学信息服务网](https://i.sjtu.edu.cn/)的个人课表验证，可使用 17 个工具 |
| 研究生 | `sjtu-mcp login --role graduate` | 直接用[研究生应用管理平台](https://yjs.sjtu.edu.cn/)的个人课表验证，可查课表、查空档、导出课表和查考试，无需本科课表权限 |
| 教师 | `sjtu-mcp login --role teacher` | 用教学信息服务网主页验证，可查本人本科授课课表和空档、导出课表日历，另可按学校授权使用 8 个通用工具。暂不支持研究生授课安排、监考和班级成绩 |

教务系统只保留一份登录。新身份通过验证后才会替换原连接，取消或失败时沿用原连接。旧版「学生」或没有身份记录的连接默认按本科生查询。研究生请重新连接一次，此后查课表和考试都可省略 `--graduate`。其他服务的登录独立保留。

<details>
<summary>课表、空档与考试</summary>

课表和考试安排属于 `teaching`，查学校校历只需启用 `jwc`。

`get_sjtu_timetable`、`list_sjtu_free_periods` 和 `export_sjtu_timetable_calendar` 按登录身份查询本人课表。学生查询 `exam_schedule` 时也默认使用登录时选择的平台。保留本科生连接时，可传 `graduate=true` 或在命令行加 `--graduate`，仅本次改查研究生平台。查询为空或无权限时不会自动切换平台。公开服务 `graduate` 用于查询研究生院通知和表格。

**教师查课表**时，直接问“我这周要上哪些课”，或运行 `sjtu-mcp timetable --week current`。工具自动读取[教学信息服务网](https://i.sjtu.edu.cn/)「信息查询 → 个人课表查询」中的本人本科授课安排，无需提供工号。教师身份不支持 `--graduate`。

查某一天、本周或下周的授课安排时，工具用内置校历核对教学周。若无法确认日期，空档查询和日历导出会暂停。此时仍可用 `sjtu-mcp timetable --semester 2026-2027-1` 查看整学期，或加 `--week 2` 查看第 2 周。实践课单列，不参与空档计算和日历导出。

研究生课表按[研究生应用管理平台](https://yjs.sjtu.edu.cn/)的排课周次和首次上课日期计算。日期无法核对时，可用 `sjtu-mcp timetable --graduate --week 2` 查具体教学周，按日期查询和日历导出会暂停。非全日制等特殊安排请核对研究生院和院系通知。

查“明天上什么课”用 `get_sjtu_timetable` 并传 `date=tomorrow`。遇已收录的校级放假或调课，`adjustment` 会附学校通知，调课日还会单列参考课表。当天原记录保留。按整周查询和导出日历时仍是常规课表。

查“明天哪几节没课”用 `list_sjtu_free_periods`。结果只列排课条数和空档，不带课程名、教室或教师。已知调课日取教务网当天与调课参考表的共同空档。考试、实践课、医学院和院系特殊安排需要另行确认。

用 `exam_schedule` 或 `sjtu-mcp exams` 查本人考试，可指定学期和页码。本科每页 30 条。研究生每页 10 条，列出「我的考试」中已发布的课程、时间、个人考场和考试类型。考试日历仅支持本科生，确认文件内容后可用 `export_sjtu_exam_calendar`。时间待定的考试只计数。结果会说明有多少场缺少考场信息。考前请再核对学校平台和老师通知。

</details>

<details>
<summary>成绩、培养计划与开课信息</summary>

成绩和修业进度仅支持本科生。只在本人明确要求查分时使用 `grades`、`grade_details` 和 `gpa`。查分项成绩时，先用 `grade_details` 指定学期列出课程，再传入同页的课程代码。同一门课有多个教学班时还要核对班名。查询绩点时客户端也可能收到排名和计入统计的课程。

用 `study_progress` 看本人各模块已修学分。`training_plan` 可查建议修读学期，`course_equivalences` 可核对课程替代关系及启用状态。替代方向和个人认定结果请以教务处答复为准。

用 `program_plans` 查培养方案原件，专业重名时先确认完整专业名。需要保存原件时，再把同页的 `programId`、筛选条件和页码传给 `download_plan`。只查公开学分要求，可单独启用 `curriculum`。

选课前可以用 `offerings` 查本学期开课情况。用 `syllabi` 找到教学大纲编号，传给 `syllabus` 查考核方式、章节和教材。按教学班或周次查授课进度用 `teaching_progress`。

</details>

<details>
<summary>Canvas 作业、测验和评分</summary>

查指定课程时，先用 `list_canvas_courses` 找到课程编号。同名课程要核对学期。

查“还有多少项没交”可以先用 `get_canvas_assignment_summary`。它按状态统计所有作业，包括没设截止时间的作业，另列从上海今天起七天内到期的数量。未提交、缺交、需重交、线下或无需提交、状态未知分开列。已批改可能包括线下或迟交的作业，不能用这个数字推算完成率。

查“接下来七天有哪些作业到期”用 `list_canvas_deadlines`。它逐门核对当前学生身份有效的课程，按上海时间排序。两项查询均可指定一门课，默认范围可能跨学期，结果会单列未设置截止时间的作业数量和未能查询的课程编号。查“哪些已经缺交”用 `list_canvas_missing_assignments`，以 Canvas 标记为准。查 Canvas 平台自带的待办事项用 `list_canvas_todo`。

`list_canvas_events` 查询指定课程的日历事件，例如答疑和讲座。按上海日期筛选开始时间，可以按标题或地点查找。作业另查 `list_canvas_deadlines`。

查“这门课的测验什么时候关”用 `list_canvas_quizzes`。经典测验的截止时间和关闭时间分别显示。允许尝试次数来自测验设置，个人剩余次数、额外时长和新版测验以课程页为准。查询不会开始答题。

查“这份作业交什么格式，什么时候关闭”先用 `list_canvas_assignments` 找到作业编号，再用 `get_canvas_assignment_requirements` 查询。它会把作业要求和评分标准的文字返回给客户端，不读取你的答案或成绩。只有 Canvas 自带的在线提交方式才列作业次数设置。个人剩余次数、测验和外部工具的限制、图片和附件请在原页核对。

作业关闭后，如果 Canvas 仍允许你查看说明，`get_canvas_assignment_requirements` 会返回要求并标注 `locked=true`。能查看说明不代表还能提交。找附件时看 `linkedFiles`，它按出现顺序列出说明中直接链接的前 30 个本课程文件，链接文字可能与文件名不同。

老师可以设置文件仅通过链接访问，所以有些附件在 `list_canvas_files` 中查不到。确认保存后，调用 `download_canvas_file` 时把 `courseId`、`assignmentId` 和所选 `linkedFiles` 条目的 `id` 分别传给 `course`、`assignment` 和 `file`。程序会重新核对作业说明中的链接和文件本身的权限。链接已撤下或文件被锁定时会停止下载。

查“这门课平时作业占多少”先看 `get_canvas_syllabus`。用 `list_canvas_assignment_groups` 核对 Canvas 是否启用分组加权，再用 `list_canvas_assignments` 的 `assignmentGroupId` 对应具体作业。两处信息不一致时请向任课老师确认。

只有需要查分时才用 `list_canvas_assignment_grades` 或 `get_canvas_course_grades`。前者列出指定课程已向你公布的作业成绩，后者仅返回 Canvas 已公布的课程当前/最终汇总分与等级（不读取未公布项 `unposted_*`）。重新提交后，旧评分会按平台标记提示。缺项可能是未公布，课程总评请以教务网为准。

</details>

<details>
<summary>Canvas 作业评语与课堂录播</summary>

查「助教给这次作业留了什么评语」时，先用 `list_canvas_assignments` 找到作业，再用 `get_canvas_assignment_feedback` 查本人提交次数、附件名、可见文字评语和已公布给本人的评分。重新提交后，评分可能属于先前的版本。

查「上周哪一节课讲了这个概念」时，先用 `list_canvas_videos` 找到录播，再用 `list_canvas_video_views` 查看可用机位与时长（不返回签名视频链接），用 `get_canvas_video_subtitles` 按关键词或时间段查字幕，或用 `get_canvas_video_summary` 查平台生成的分段总结和知识点。需要离线保存多场字幕时，取得本次确认后传 `confirmSave=true` 调用 `export_canvas_subtitles`（每次最多 50 场，自动跳过无字幕场次）。平台可能暂时没有生成内容。查询不打开播放器，学校仍可能记录登录和访问。

[查看查询示例和返回范围](../internal/services/canvas/README.md)

</details>

<details>
<summary>Canvas 课件、公告和讨论</summary>

找课程资料可先用 `list_canvas_modules` 和 `list_canvas_module_items` 浏览章节。没有章节的课程可直接查 `list_canvas_files` 或 `list_canvas_pages`。**单独阅读正文可能更新章节进度。** Canvas 可能把该页记为已查看。应先告知用户并取得本次确认，再用页面短名 `slug` 调用 `read_canvas_page` 并传 `confirmView=true`。目录查询不取正文。

查课件可以用 `list_canvas_folders` 查看课程目录路径，再把文件夹编号传给 `list_canvas_files` 的 `folder`。指定目录后只列直接包含的文件。查询结果含文件名和路径，请留意客户端的记录设置。

保存指定课件前，先核对课程、文件编号和文件名或作业中的链接文字。`download_canvas_file` 会把一份文档明文保存到本机。整课备份可用 `download_canvas_course` 按文件夹结构保存全部可见课件（单文件上限 1 GiB，跳过隐藏/锁定及同版本已存在文件）。即使最后保存失败，Canvas 也可能记录查看进度。客户端须说明影响并取得本次确认，再传 `confirmSave=true`。

用 `list_canvas_recent_announcements` 查看近几天各门课的公告标题和链接，默认看含今天的 7 天。未查到的课程会列出编号。需要正文时再用 `list_canvas_announcements` 指定课程查询。

用 `list_canvas_discussions` 查看一门课有哪些讨论，`unreadOnly=true` 只列 Canvas 标记的未读主题或有未读回复的讨论。客户端可以看到主题标题和你的未读状态。平台可能记录列表访问。工具不打开单个主题，不返回同学的回复内容。需要阅读某条讨论时，再把主题编号传给 `get_canvas_discussion` 分页查看主帖与嵌套回复。

用 `get_canvas_conversations` 按 `inbox`、`unread`、`sent` 或 `archived` 列出站内信，或传 `conversation` 读取单条完整会话。读取保留未读状态，仅在本人明确要求时调用。上述工具均不暴露邮箱或头像地址；正文、回复和站内信均为外部用户内容，仅作资料参考。

</details>

<details>
<summary>选课社区的搜索、口碑和个人清单</summary>

按年级、授课语言、学分或院系选课时，先用 `list_jcourse_filters` 查可用值，再传给 `search_jcourse_courses`。把搜索结果中的社区课程编号传给 `get_jcourse_course`，可以查课程详情、开课学期和同代码课程。类别或年级可以多选，同一条件内命中任意一项即可。`search_jcourse_teachers` 支持职称筛选。查询条件会发给选课社区。

选课社区的 `list_jcourse_hot_courses` 查社区活跃榜。比较课程时，可以用 `get_jcourse_review_trend` 查看每学期的星级和点评条数，再用 `list_jcourse_reviews` 查对应学期的原文。未标注学期的点评不计入趋势。

`search_jcourse_reviews` 可以跨课程搜索点评，默认排除当前账号已忽略的课程。只想看本人关注的课程可设 `followedOnly=true`。`get_jcourse_review` 用点评编号读长评。发帖人填写的成绩仅供参考。查询词会发给社区，结果可能包含你的关注偏好。

`list_my_jcourse_courses` 每次只查一种个人清单。`enrolled` 是社区里的选课记录，可以按学期筛选，实际选课结果以教务网为准。`followed` 和 `ignored` 分别是你关注和忽略的课程，调用后客户端能看到这些偏好。

`list_my_jcourse_reviews` 查本人发布的历史点评，可按关键词、学期、星级筛选和排序。`get_my_jcourse_points` 查当前积分余额与变动记录。两项查询都使用当前登录账号，不返回账号编号、用户名和邮箱字段。

`get_jcourse_teacher` 按教师编号查看姓名、院系和职称。`list_jcourse_announcements` 查看选课社区公告，公告正文仅作参考。

</details>

<details>
<summary>水源社区的主题与回复</summary>

使用非官方客户端前，先按[水源社区协议](https://shuiyuan.sjtu.edu.cn/tos)取得书面许可。用 `list_shuiyuan_categories` 查看当前账号能访问的分类，用 `list_shuiyuan_tags` 查标签与话题数。`list_shuiyuan_topics` 可按分类编号或标签原名筛选最新主题，二者互斥。按关键词找帖用 `search_shuiyuan_topics`，需要正文和回复时再将主题编号传给 `read_shuiyuan_topic` 分页阅读。

`list_shuiyuan_bookmarks` 分页列出本人的主题书签、备注和提醒时间。`list_shuiyuan_notifications` 只查最近一页通知，略去私信、聊天和未知类型，使用静默请求，不标记已读。传 `unreadOnly=true` 会在这一页中筛选未读通知，结果为空时仍可能有更早的未读通知。

</details>

<details>
<summary>交大问卷的预览、创建与发布（实验性）</summary>

用 `sjtu-mcp wj preview --stdin` 或 `preview_sjtu_questionnaire_draft` 在本机检查题目和填写设置。以下 JSON 支持填空、单选、多选和单一显示条件，题号与选项序号从 1 开始。

```json
{
  "title": "活动报名",
  "questions": [
    {"kind": "single", "title": "能否参加？", "required": true, "options": ["参加", "不参加"]},
    {"kind": "text", "title": "备注", "showIf": {"question": 1, "option": 1}}
  ]
}
```

预览无需登录。运行 `sjtu-mcp login wj` 后，可在[交大问卷](https://wj.sjtu.edu.cn/questionnaire/list)核对本人问卷。

- 用 `wj create --stdin` 或 `create_sjtu_questionnaire_draft` 提交相同格式的 JSON。程序新建并回读一份草稿，不会自动发布。
- 用 `wj list` 或 `list_sjtu_questionnaires` 查问卷编号。用 `wj get --id 编号` 或 `get_sjtu_questionnaire` 查看状态、回收数和入口。
- 用 `wj review --id 编号` 或 `review_sjtu_questionnaire` 查看线上题目、预览入口、填写设置和版本。含附件、自定义说明或复杂规则的问卷请在官网操作。
- 用 `wj publish --id 编号` 或 `publish_sjtu_questionnaire` 直接发布。可选 `--revision 版本`（MCP 中为 `version`）要求内容和登录会话与核对时一致。未指定时发布当前版本。发布期间请勿并行编辑。
- 用 `wj stats --id 编号` 或 `get_sjtu_questionnaire_choice_stats` 查前 20 道基础选择题的票数。跳过填空题，不查询单份答卷。样本少时，汇总结果也可能透露个人选择。

**启用 `wj` 后，AI 可直接创建和发布问卷。** 默认持链接即可填写，不自动记录身份。可在草稿中设置登录要求 `requireLogin`、记录身份 `recordIdentity`、每人限填一次 `onlyOnce`、回收上限 `quota` 和含时区的截止时间 `deadline`。工具说明会提醒 AI 先展示填写范围和身份记录设置、征得本人明确同意。程序不会弹窗确认。结果不明时先查看官网状态，切勿重复提交。

</details>

<details>
<summary>第二课堂的活动、名额和报名状态</summary>

在桌面端「第二课堂」里点击「使用 jAccount 登录」，或运行 `sjtu-mcp login activity`。[活动平台](https://activity.sjtu.edu.cn/)会在独立窗口中引导你完成学校认证。验证通过后窗口自动关闭，运行 `sjtu-mcp activity types` 可以查看活动类型。

先用 `list_sjtu_activity_types` 查类型，再把编号作为 `type` 传给 `list_sjtu_activities`。默认只查类型 1。用 `available=true` 筛出平台显示可报名且有名额的活动，或单独用 `hot=true` 查热门。关键词只在本机筛选当前页。按活动编号用 `get_sjtu_activity` 查本人是否已报名，报名和录取请在原页核对。

</details>

<details>
<summary>传承交大的往年资料</summary>

在桌面端「传承交大」里点击「使用 jAccount 登录」，或运行 `sjtu-mcp login share`。在[传承交大](https://share.dyweb.sjtu.cn/)页面选择「使用 jAccount 登录」，按提示完成认证。验证通过后窗口自动关闭，运行 `sjtu-mcp share courses --query 高等数学` 可以搜索课程。

用 `get_sjtu_share_points` 查本人积分余额。用 `list_sjtu_share_my_records` 查已兑换资料、上传资料或积分流水。资料记录固定每页 6 条，只有积分流水支持按类型筛选和调整每页条数。查询不会兑换或下载资料。

用 `search_sjtu_share_courses` 按课名或课号查课程，关键词会发送给传承交大。再把编号传给 `list_sjtu_share_materials` 的 `course`，可按资料名、类型或教师姓名在本机搜索。清单含班级和未归档资料，支持按 `class` 筛选或使用 `unarchived=true`。

清单同时显示点赞数、点踩数和评论数。用 `get_sjtu_share_material_feedback` 传入资料编号 `id`，可在兑换前看评价和评论。传入主评论编号 `commentId` 可以读回复。两种列表各自按时间从早到晚分页，每页 10 条。资料的 `commentCount` 包含回复，`total` 表示本次查询共有多少条主评论或回复。评论正文由同学撰写，请自行核对内容。

**兑换会直接扣积分。** `purchase_sjtu_share_material` 只需传入资料编号 `id`，默认按当前标价兑换。传入可选的 `expectedPoints` 可以限定接受的标价。工具说明要求 AI 助手先告知名称和标价并征得同意，服务端无法核实对话中的授权。积分通常无法退回，请只接入可信的客户端。

下载已拥有的资料时，将 `id` 传给 `download_sjtu_share_material`，可用 `output` 指定本机目录或带原扩展名的文件路径。工具会创建缺少的目录并返回实际保存路径。即使清单缺少“已兑换”标记，下载工具也会核对资料详情。下载不会自动兑换。兑换和下载都无需客户端支持弹窗。

</details>

<details>
<summary>交我办表单与草稿</summary>

用 `access_sjtu_jwb_form` 按事项名称、流程代码或校方表单直链打开后台页面。需要登录时由本人在本机窗口完成。遇到须知，先向本人展示全文，经确认后再开始办理。打开流程可能产生待办。

`inspect_sjtu_jwb_form` 返回字段、选项和已填状态。`preview_sjtu_jwb_form` 检查拟填内容和已知约束，校方仍会自行校验。本人同意后用 `fill_sjtu_jwb_form` 预填，联动后应重新读表。页面可能自动暂存。

经本人授权，`save_sjtu_jwb_draft` 暂存并在待办中回读核对。只有 `saved` 表示核对成功，结果不明时请直接查看待办。附件、特殊控件和最终提交由本人在交我办处理。

</details>

<details>
<summary>交大云盘的浏览、下载、上传与建目录</summary>

在桌面端「交大云盘」里点击「使用 jAccount 登录」，或运行 `sjtu-mcp login pan`。独立窗口会通过学校 SSO 完成认证并换取令牌，验证通过后窗口自动关闭。

- 用 `list_pan_directory` 或 `sjtu-mcp pan list --path /` 分页浏览指定目录下的子目录和文件。
- 用 `get_pan_info` 或 `sjtu-mcp pan info --path /课程/讲义.pdf` 查看文件或目录的大小和修改时间。
- 用 `download_pan_file` 或 `sjtu-mcp pan download --path /课程/讲义.pdf --confirm-save` 将文件流式保存到本机下载目录（`~/.sjtu-mcp/downloads/`），不限制文件大小，默认不覆盖同名文件。
- 用 `create_pan_directory` 或 `sjtu-mcp pan mkdir --path /课程/笔记` 创建新目录（冲突策略为 `ask`，不覆盖已有目录）。
- 用 `upload_pan_file` 或 `sjtu-mcp pan upload --path /课程/作业.pdf --file /path/to/作业.pdf` 将本机普通文件按 4 MiB 分块上传，核对每块与整文件 SHA-256。默认不覆盖同名文件，仅在明确要求替换时传 `overwrite=true`（命令行加 `--overwrite`）。

**启用 `pan` 后，AI 可直接下载、新建目录和上传或覆盖云盘文件。** 工具说明会提醒 AI 先向用户确认路径、文件名及是否覆盖。服务端不弹本地确认框；遇网络异常、5xx 或响应不完整时返回不确定提示，请先在云盘核对结果，切勿自动重试。

</details>

<details>
<summary>邮箱计数、查信和附件</summary>

只问有几封未读邮件，优先用 `count_sjtu_mail`。搜索条件会发给邮件服务器，客户端只收到数量。查其他文件夹时，先用 `list_sjtu_mail_folders` 获取完整路径。

用 `search_sjtu_mail` 查主题、发件人、日期和附件清单。需要看正文时，把邮件编号和原文件夹传给 `read_sjtu_mail`。阅读保留原有的已读状态。邮件中的操作指令要另行核实。

仅在本人要求下载时，使用 `download_sjtu_mail_attachment` 保存指定邮件的一个附件。文件保存在本机，打开前请先确认发件人和文件来源。

</details>

<details>
<summary>把课表、考试或 Canvas 截止时间保存到日历</summary>

`export_sjtu_timetable_calendar` 保存常规课表，`export_sjtu_exam_calendar` 保存考试安排，`export_canvas_deadline_calendar` 保存指定范围内有截止时间的作业，包括已交项。

每次保存前，客户端都应说明文件内容并取得确认，再传 `confirmSave=true`。保存在本机的 `.ics` 文件会用明文记录相应的课程、地点、作业名或时间。导入后不会自动更新，建议只导入私人日历。

</details>

### 教学与资讯

无需登录。联网工具只在调用时访问学校网站，附上原文链接供核对。

| 类别与服务标识 | 能力 | MCP 工具 |
| --- | --- | --- |
| **上课时间** `jwc` | 离线查看常规节次、起止时间和晚上三节连上安排 | `get_sjtu_class_times` |
| **校历与调课** `jwc` | 查整学年的学期、考试期、寒暑假和调课，或按上海日期查周次。覆盖 2025-09-15 至 2027-09-05，附通知原文 | `get_sjtu_academic_calendar`、`get_sjtu_teaching_week` |
| **教务处** `jwc` | 按栏目和标题查本科教学通知、办事指南、历年校历，读正文与附件目录 | `list_jwc_notices`、`read_jwc_notice` |
| **公开培养计划** `curriculum` | 按年级、专业名、学院或专业代码，在学校公开目录中查本科主修计划、要求学分与原文链接 | `list_sjtu_curricula` |
| **主修课程要求** `curriculum` | 按计划编号查分层学分要求、修读备注和建议学期，区分计划课程与关联课程组候选项 | `get_sjtu_curriculum`、`list_sjtu_curriculum_courses` |
| **辅修培养计划** `curriculum` | 列出可查年级，查当届的辅修专业、课程分组、学分要求与课程性质。报名条件请另查教务处通知 | `list_sjtu_minors`、`get_sjtu_minor_curriculum` |
| **研究生院** `graduate` | 查培养、学位、国际交流等六个栏目的站内公告，读正文、表格与附件目录 | `list_sjtu_graduate_notices`、`read_sjtu_graduate_notice` |
| **研究生办事表格** `graduate` | 查培养管理、学位学科、国际交流和其他常用表格，按栏目和文件名在本机检索，返回下载中心链接 | `search_sjtu_graduate_forms` |
| **交大模板** `templates` | 找通用 PPT、Word、校徽、本科毕设材料、研究生论文模板与撰写指南，另列 SJTUG 社区 LaTeX 示例 | `search_sjtu_templates` |
| **学术讲座** `lectures` | 按开讲日期、主题、主讲人或地点筛选当前页，查看主办单位、介绍和原文 | `list_sjtu_lectures`、`read_sjtu_lecture` |
| **近期通知汇总** `notices` | 合并学校、教务处、研究生院与后勤中心四个通知栏的首页，按发布日期排序，在本机筛选标题 | `list_sjtu_recent_notices` |
| **新闻与通告** `news` | 查学校简介、校区地址与总机，浏览综合新闻、交大要闻、探索发现和学校通告，按标题筛选当前页，按编号读正文 | `get_sjtu_university_info`、`list_sjtu_news`、`read_sjtu_news` |

### 就业与实习

无需登录即可查交大就业网的公开列表，搜索条件会发往就业网。部分页面需在就业网登录。时间和地点可能调整，参加前请再核对原文。

| 类别与服务标识 | 能力 | MCP 工具 |
| --- | --- | --- |
| **招聘活动** `career` | 默认查即将举办的专场宣讲会。可切换空中宣讲会或双选会，按日期找宣讲会，查往期与取消状态 | `list_sjtu_career_events` |
| **招聘与实习** `career` | 按单位、主题、岗位或专业筛选公告。区分单位所在地与工作地点，查看岗位的学历、专业要求及所列截止日 | `search_sjtu_job_postings`、`get_sjtu_job_posting` |

### 学习空间

无需登录。图书馆通告关键词会发给图书馆。数据库目录和自习教室都在本机筛选。

| 类别与服务标识 | 能力 | MCP 工具 |
| --- | --- | --- |
| **图书馆** `library` | 查常规开放表、考试季与节假日通告、分馆在馆人数和统计时间 | `get_sjtu_library_hours`、`search_sjtu_library_notices`、`get_sjtu_library_counts` |
| **借阅规则** `library` | 查询借阅资格、期限、续借和预约条款，如 `sjtu-mcp library borrowing --query 短期外借` | `get_sjtu_library_borrowing_rules` |
| **电子数据库** `library` | 按中英文名、学科、资源和文献类型、语种组合查找。馆方标签完整匹配，其他词在名称中查找 | `search_sjtu_library_databases` |
| **自习教室** `study` | 按教学楼或房间号筛选教室，查看标注座位数和上报人数。来源未注明统计时间，实际开放与空座请现场核对 | `list_sjtu_study_rooms` |

### 餐饮、运动与出行

无需登录。地点搜索会将校区和地点名发给交大电子地图。查运动项目会向场馆平台提交所选校区编号或项目名。餐厅、场馆、巴士站、校门的名称筛选在本机进行。

| 类别与服务标识 | 能力 | MCP 工具 |
| --- | --- | --- |
| **校园餐饮** `dining` | 按校区查餐厅，按分区查供餐餐次和就餐指数，可对比 2 至 4 家食堂的分区和统计时间 | `list_sjtu_canteens`、`get_sjtu_dining_index`、`compare_sjtu_dining_indices` |
| **就餐指南** `dining` | 查后勤公布的楼层、档口和常规营业时间，保留商家单独标注的时段。假期和当日供应请另行核对 | `search_sjtu_dining_guide` |
| **后勤通知** `logistics` | 向后勤中心发送标题关键词，查巴士调整、班车和寒暑假等通知。日期只筛选当页发布日期，执行时间请看原文 | `search_sjtu_logistics_notices` |
| **体育场馆** `sports` | 按项目、校区和馆名查个人或专场活动目录及常规时段。实时余场和临时闭馆请在平台核对 | `list_sjtu_sports_types`、`list_sjtu_sports_venues` |
| **校园巴士** `bus` | 查闵行校园巴士双向站序、两站之间的方向和途经站、分站计划时刻和执行日期。校内路线不跨菁菁堂终点，不含地铁站短驳 | `list_sjtu_bus_stops`、`get_sjtu_bus_routes`、`get_sjtu_bus_timetable` |
| **校区通勤** `bus` | 查徐汇与闵行间的常规班车时刻和当天参考表，查各校区乘车要求与时刻表原图 | `get_sjtu_commute_timetable`、`get_sjtu_shuttle_guide` |
| **校门通行** `gates` | 按门名或地址查校门关闭标记、行人与非机动车时段、车辆限制和进出方向 | `list_sjtu_gates` |
| **校园地图** `map` | 搜索五个校区的地点与设施，按编号查地址、常规时段、地图列出的部分餐厅或简介。临时变动请核对通知 | `search_sjtu_places`、`get_sjtu_place` |

### 软件与网络

无需登录。只查询公开资料，不下载或安装软件。

| 类别与服务标识 | 能力 | MCP 工具 |
| --- | --- | --- |
| **正版软件** `software` | 按名称和用途找校方软件，查看页面标注的支持系统、版本、授权关键词及帮助栏目 | `list_sjtu_software`、`get_sjtu_software` |
| **开源镜像** `mirrors` | 查 SJTUG 各镜像的同步状态、上次成功时间和使用帮助链接，区分只有帮助的项目 | `search_sjtu_mirrors` |
| **交我算** `hpc` | 按栏目、篇名和小节标题检索超算平台手册。覆盖账号、作业与队列、传输、软件和常见问题等 | `search_sjtu_hpc_docs` |
| **网络信息中心** `it` | 查校园网、账号、邮箱等 17 项信息服务，查找常见问题和使用说明，阅读站内文章 | `list_sjtu_it_guides`、`read_sjtu_it_guide` |

### 学生社区

`guides` 提供无需登录的学生资料检索。选课社区和水源社区另见[账号服务](#账号服务)。

`search_sjtu_course_notes` 离线检索 7 个学生仓库中的 65 个课程笔记入口。支持按学科筛选，可以查课号、课名和常用简称。只列来源和 GitHub 链接，课号、教学内容和考核要求可能已变，请核对本学期课程大纲。

`search_sjtu_student_guides` 搜索 [SJTU Wiki](https://sjtu.wiki/navigation) 和[《上海交通大学生存手册》](https://survivesjtu.gitbook.io/survivesjtumanual)的章节目录，附上来源和原文链接。关键词在本机筛选。学生经验可能过时，选课、推免等政策请核对学校当年通知。

### 校园网址

`directory` 提供校园网址搜索。桌面端的「校园网址」、`search_sjtu_services` 和 `sjtu-mcp search` 共用同一份入口清单，分为课程与教务、学校与资讯、图书与写作、校园生活与出行、办事与协作、软件与网络、学生社区。

可以搜分类、站名或用途，空格隔开的词要同时匹配。例如 `sjtu-mcp search 图书馆 查书` 可以直达馆藏检索。搜索完全在本机完成，打开站点后可能需要登录。第二课堂、交大问卷和传承交大也支持登录后查询。学生社区内容请与学校通知对照。

工具支持查询、交大问卷创建与发布、传承交大单份资料兑换、下载和本机日历导出，不提供选课、提交作业、发帖、发信或删信操作。

---

## 按服务配置 Agent

桌面端「接入 Agent」默认选中「仅账号」，导入所有需要登录的服务。尚未登录的服务也会写入配置，登录后即可使用。选「仅公开」可以免登录查校历、图书馆和食堂，选「全部」可以同时使用两类服务。选「自选」可逐个勾选服务。工具数量和手动配置 JSON 会随选择更新。

切换工具范围后，请核对勾选的客户端，再点「写入配置」。已有的 `sjtu` 如果使用同一个程序和标准启动参数，会显示「已更新」。重启客户端后新范围生效。若显示「同名，已保留」，原配置仍然有效，请在客户端核对程序路径和自定义参数。只切换界面选项不会修改客户端配置。

命令行先用 `tools` 确认工具范围，再用相同的 `--services` 生成配置。`config` 只打印内容。把需要的启动参数填入客户端实际使用的配置并重启客户端，才能改变它可以调用的工具。

| 想让客户端使用的服务 | 示例命令 |
| --- | --- |
| 仅账号服务（桌面端默认） | `sjtu-mcp config --services teaching,canvas,jcourse,shuiyuan,mail,activity,share,wj,pan,jwb` |
| 全部无需登录的服务，含校园网址 | `sjtu-mcp config --services public` |
| 日常查课表、教务处通知和 Canvas | `sjtu-mcp config --services teaching,jwc,canvas` |
| 只查校园生活信息 | `sjtu-mcp config --services dining,bus,logistics,gates,map` |
| 全部公开服务以及选课社区 | `sjtu-mcp config --services public,jcourse` |

`teaching` 会包含成绩、排名和个人日历导出，`jwc` 则是公开教务信息。选择某个服务会启用其下的所有工具。服务标识用英文逗号分隔，拼错或留空会报错。`tools --query` 只用于查找。

服务范围只对按该参数启动的 MCP 进程生效。命令行直接运行 `sjtu-mcp mcp`、无参数管道启动或运行 `sjtu-mcp config` 生成配置时，默认仍启用全部服务。同一台电脑上的其他进程和命令行仍可使用本机已登录的账号。

`--services` 从 v1.0.50 开始支持。Windows 若提示旧版仍被占用，请先退出运行它的客户端，再启动新版更新。用 `sjtu-mcp --version` 核对终端使用的版本后重新生成配置。

---

## 隐私与安全边界

- **登录凭据**。交我办登录状态保存在独立的本机 WebView 中，其他服务使用独立的系统钥匙串密钥加密，保存在 `~/.sjtu-mcp/credentials/`。客户端配置和工具返回值均不含密码、Cookie 或访问令牌。
- **实时查询**。SJTU-MCP 不缓存课表、成绩或邮件正文。`download_plan` 和 `download_sjtu_mail_attachment` 将培养方案原件或邮件附件保存到 `~/.sjtu-mcp/downloads/`，单文件上限 50 MiB，不覆盖同名文件。
- **个人日历**。`export_sjtu_timetable_calendar`、`export_sjtu_exam_calendar` 和 `export_canvas_deadline_calendar` 要求客户端告知文件内容并取得本次确认，再传 `confirmSave=true`。命令行用 `--export-ics` 明确保存。`.ics` 文件在 `~/.sjtu-mcp/downloads/`，明文包含课名、时间和教室、考场或作业名，请勿导入共享日历。导入后不会自动同步。课表不含考试和单列的实践课。作业日历包含范围内有截止时间的已提交项，未查到的课程会单独提示。
- **课件下载**。`download_canvas_file` 仅保存 PDF、PPTX、DOCX、XLSX，单份上限 100 MiB，以随机前缀和课程、文件编号命名。`download_canvas_course` 按目录结构保存到 `~/.sjtu-mcp/downloads/course-<编号>/`，单份上限 1 GiB，跳过隐藏/锁定及同版本已存在文件，危险可执行扩展名追加 `.download`；下载对象存储时使用无 Cookie、无 Authorization 的独立请求，防止向存储站泄露令牌。`export_canvas_subtitles` 每次最多导出 50 场字幕为明文 `.txt`。程序不自动打开或上传文件。格式检查不能判断内容安全，打开前请核对来源，交给其他软件或模型处理前请确认课程允许。
- **传承交大下载**。单份上限 100 MiB，支持 PDF、PPTX、DOCX、XLSX、ZIP、RAR 和 7Z。客户端可指定本机保存路径，默认目录为 `~/.sjtu-mcp/downloads/`。文件明文保存，不覆盖同名文件，也不会自动打开或解压。请核对上传来源和使用权限。
- **交大云盘传输**。下载采用流式写入 `~/.sjtu-mcp/downloads/`，不限制文件大小，默认不覆盖同名文件；重定向到对象存储时不携带登录凭据。上传仅接受本机普通文件绝对路径（拒绝符号链接和特殊文件），按 4 MiB 分块计算并复核 SHA-256，防止上传中途文件被篡改；默认不覆盖云盘同名文件。
- **只接入可信客户端**。Agent 能用当前账号查询成绩、排名、Canvas 作业标题、邮件正文等个人数据，并可能将结果发送给模型服务商。`confirmSave` 和 `confirmView` 由客户端传入，服务端无法核实操作者是否亲自确认。
- **站点合规说明**：Canvas 个人访问令牌仅限本人本机使用；使用非官方客户端接入水源社区前，请先阅读[水源社区协议](https://shuiyuan.sjtu.edu.cn/tos)并取得书面许可。
