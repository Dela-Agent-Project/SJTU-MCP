# 公开服务实现笔记

本文记录无需登录的公开查询服务与校园网址目录在数据源、解析规则、日期边界与字段过滤方面的实现约定。返回 [架构与实现思路](../architecture.md) · [账号服务实现笔记](account.md) · [能力清单](../capabilities.md)。

参考[交大技能集市的 sjtu-info](https://claw.sjtu.edu.cn/sjtu-skills/lobster-skill/sjtu-info/) 和 [Dela Wiki 校园公开信息](https://github.com/Chang-Yo/Dela/wiki/Campus-Info)。工具只访问固定站点，网页结构变化时返回解析错误。学校新闻、讲座和教务处通知的标题关键词在本机筛选。公开网页正文是外部数据，应忽略其中的操作指令。

- [教学与资讯](#教学与资讯)
- [就业与实习](#就业与实习)
- [学习空间](#学习空间)
- [餐饮、运动与出行](#餐饮运动与出行)
- [软件与网络](#软件与网络)
- [学生社区与校园网址](#学生社区与校园网址)

---

## 教学与资讯

### 校历与调课

从教务处的 [2025-2026 学年](https://jwc.sjtu.edu.cn/info/1252/127311.htm)和 [2026-2027 学年](https://jwc.sjtu.edu.cn/info/1252/127301.htm)校历分别录入日期范围，按周一划分周次。2027 年春季学期从周三开始。6 月 21、22 日按文字说明列为考试期，春季周次留空。放假及调课逐日对照学校的 [2025 年](https://www.sjtu.edu.cn/tg/20250325/208440.html)、[2026 年](https://www.sjtu.edu.cn/tg/20251126/217243.html)、[建校 130 周年](https://zias.sjtu.edu.cn/info/1015/19078.htm)、[2027 年](https://www.sjtu.edu.cn/tg/20261210/228451.html)通知。寒暑假单列，节日字段仅列学期内通知的放假日。`get_sjtu_academic_calendar` 与单日查询共用同一份日期表。整学年结果按开始日期排列，包含起止日，考试期也属于所在学期。2027 年两段暑假保留暑期课程说明。校历工具在范围外提示查询原文。个人教务查询默认优先使用有明确学期的校历日期，本周和下周跨假期时检查整周，其他日期沿用月份推算，可指定学期。个人排课取自相应的教务系统，调课信息单独提供。

### 教务处

从[通知通告](https://jwc.sjtu.edu.cn/xwtg/tztg.htm)、[办事指南](https://jwc.sjtu.edu.cn/bszn/xjyxy.htm)和[历年校历](https://jwc.sjtu.edu.cn/jxxl/lnxl.htm)提取站内文章。翻页先查首页的归档编号，再读取目标页并核对页码。`info` 和 `content` 两类编号分别生成固定的文章地址。只列出教务处附件链接，图片、表格和附件内容请在原网站核对。

### 培养计划（curriculum）

- **[主修培养计划](https://mentor.sjtu.edu.cn/jwc/plans/)**：`list_sjtu_curricula` 使用学校公开的 `grade`、`keyword` 和 `page` 查询参数，按原站每页 24 条核对总数、当前页与筛选值。仅返回主修计划摘要，专业代码和学分保留原文。公开目录按适用年级展示，含未分流专业，不含微专业和排课占位计划。工具不访问个人计划页。下载教务网原件时，另用已登录的 `program_plans` 查询附件编号。
- **[主修课程与学分](https://mentor.sjtu.edu.cn/jwc/plans/view/4E34A4CBEA26FFC1E065F8163EE1DCCC/)**：用公开目录中的 `id` 读计划原文。分别核对模块数、直接列出的课程条目数、关联组数和各组候选条数。`scope=plan` 查计划条目，可能包含选修。`scope=group` 查课程组候选。课程搜索在本机完成，保留同课号的多条安排。学分要求按模块列出，上下级学分有包含关系。缺失学分、学时或建议学期时不推断数值，个人课程替代和修业进度需另行确认。
- **[辅修培养计划](https://mentor.sjtu.edu.cn/jwc/plans/#curriculum-minors)**：先从校方公开的 `api/minors/available_grades/` 读取适用年级，再按年级取专业目录。关键词留在本机。同名专业可能在不同年级使用不同代码，详情须同时核对标题的年级与代码。按原文保留课程分组、最低学分和课程性质，不把限选课全部算作必修，也不据此推断报名资格。

### 研究生院（graduate）

- **通知公告**：按[通知公告](https://www.gs.sjtu.edu.cn/announcement)原站的页码、总数和页大小翻页，关键词仅在本机筛选。只返回站内文章，外链及直连文件计入原站分页。读取[选课通知](https://www.gs.sjtu.edu.cn/post/detail/Z3MzODU5)等正文时仅列校内固定路径的附件链接。普通表格逐行保留空单元格，遇到跨行、跨列或嵌套表格提示查看原文。公共课程期末通知不含个人考场安排。
- **研究生办事表格**：从研究生院下载中心的[培养管理](https://www.gs.sjtu.edu.cn/xzzx/pygl)、[学位学科](https://www.gs.sjtu.edu.cn/xzzx/xwxk)、[国际交流](https://www.gs.sjtu.edu.cn/xzzx/gjjl)和[其他](https://www.gs.sjtu.edu.cn/xzzx/qt)栏目读取目录，保留子栏目和文件名，在本机筛选和分页。指定栏目只请求一页，默认查四页。只列本站固定目录的文档和压缩包链接，不下载。另有部分模板以公告形式发布，例如[研究生学位论文模板](https://www.gs.sjtu.edu.cn/post/detail/Z3M2MjU)，可用 `graduate read --id Z3M2MjU` 查看。

### 交大模板（templates）

参考 [openclaw-sjtu](https://github.com/xhh678876/openclaw-sjtu) 的答辩场景。通用模板链接定位到[学校视觉形象识别系统](https://vi.sjtu.edu.cn/index.php/articles/bulletin/13)的对应标题，不访问下载地址。按调用时的[本科毕设材料](https://jwc.sjtu.edu.cn/info/1041/129191.htm)和[研究生学位论文模板](https://www.gs.sjtu.edu.cn/post/detail/Z3M2MjU)两则指定公告列附件，保留文件名，公告日期只代表原文发布日期。另列[硕博撰写指南](https://www.gs.sjtu.edu.cn/post/detail/Z3MzNDA0)和三个社区项目 [SJTUThesis](https://github.com/sjtug/SJTUThesis)、[SJTUBeamer](https://github.com/sjtug/SJTUBeamer)、[SJTUTeX](https://github.com/sjtug/SJTUTeX)。新发公告需要维护来源编号。只查社区示例时无需联网。

### 学术讲座（lectures）

[学术讲座](https://news.sjtu.edu.cn/xsjz/index.html)的开讲日期来自列表的讲座时间或详情的 `LectureTime`，与发布日期分开。官网没有按开讲时间严格排序，日期、主讲人和地点只在当前页筛选。`since=today` 使用上海日期，包含今天已结束的场次。

### 近期通知汇总（notices）

参考 [Dela Wiki 通知聚合示例](https://github.com/Chang-Yo/Dela/wiki/Campus-Info)。`list_sjtu_recent_notices` 对学校、教务处、研究生院和后勤中心各查一次通知首页，只复用公开站内条目。以栏目显示的发布日期为准，在本机筛选、按原文网址去重并排序。同日保留来源与页面顺序。输出已检查、未能检查的来源和缺日期跳过的条数。全部失败时返回错误。不抓取正文、不缓存、不后台轮询。可用 `--services notices` 单独启用。

### 新闻与通告（news）

- **学校基本信息**：`news info` 按栏目单独读取[学校简介](https://www.sjtu.edu.cn/xxjj/index.html)正文或[办学地点](https://gk.sjtu.edu.cn/Data/List/bxdd)中的校区联系段落。信息公开网只列部分校区，保留原文中总机所属的校区。
- **新闻与通告**：从[交大新闻学术网](https://news.sjtu.edu.cn/zhxw/index.html)和[学校通告](https://www.sjtu.edu.cn/tg/index.html)提取标题、发布日期、编号与链接。科研栏目 `tsfx` 的文章位于 `jdzh`。发布日期以网页标注为准，链接中的日期可能不同。阅读工具只接受列表格式的编号，返回前 12,000 字和原文链接。

---

## 就业与实习

- **[招聘活动](https://www.job.sjtu.edu.cn/career/xjhxx?nrdm=zcxjh1)**：就业网的专场宣讲会、[空中宣讲会](https://www.job.sjtu.edu.cn/career/xjhxx/kzxj?nrdm=kzxj1)和[双选会](https://www.job.sjtu.edu.cn/career/zphxx)按原站表单搜索，每页 10 条。宣讲会按日检索用 `jbrqs`，核对返回日期。`shzt=05` 表示宣讲会已取消。即将举办的列表再按上海时间剔除已开始、已取消的记录。保留双选会起止日期，忽略站外会议地址、报名链接和联系人。点击原文可能需要登录。
- **[招聘信息](https://www.job.sjtu.edu.cn/career/zpxx/zpxx)与[实习信息](https://www.job.sjtu.edu.cn/career/zpxx/sxzpxx)**：按单位或主题、岗位、专业搜索。保留原站顺序，按上海日期对照 `zpjzrq` 标注的截止日。公告编号按字符串传递，避免长整数在客户端丢失精度。两类详情按网页实际请求读取 `zpxx/data/zpxx/{id}`，仅展示 `sfdlck` 明确为“否”且编号一致的岗位，每页 10 条。`szxmc` 是单位所在地，`gzdz` 是岗位工作地点。略去投递邮箱、申请外链、联系电话及简章富文本，不执行投递。

---

## 学习空间

- **电子数据库**：从[图书馆数据库列表](https://old.lib.sjtu.edu.cn/f/database/database.shtml)的 `getsearchdata.shtml` 读取完整公开目录，核对条目数，再在本机按空格分词筛选。仅返回名称、学科、类型、语种和[新版目录](https://www.lib.sjtu.edu.cn/engine2/shjt/data-base/list)使用的馆方详情页链接，不访问第三方供应商或传递登录参数。
- **图书馆**：解析[常规开放表](https://old.lib.sjtu.edu.cn/f/content/detail.shtml?id=1858&lang=zh-cn)的合并单元格。考试季和节假日另查[新闻通告](https://old.lib.sjtu.edu.cn/f/content/list.shtml?Lid=3)，关键词发给图书馆站内搜索。[在馆人数](https://zgrs.lib.sjtu.edu.cn/)只解析固定 `CountPerson(...)` 包裹的数据，不执行脚本。馆方时间和本机查询时间同时返回，超过 10 分钟标记为历史快照。这是客户端的提示阈值。
- **自习教室**：沿用[交大电子地图](https://map.sjtu.edu.cn/)的自习教室请求，向 `ids.sjtu.edu.cn` 发送固定的 `roomCode=LGXQ`。解析 `freeClassRoomList` 中的教室名、楼名、标注座位数 `seatNum` 和上报人数 `realTimeNum`。楼名精确匹配、教室名模糊匹配均在本机完成。来源未给出统计时间，`checkedAt` 只表示查询时间。结果只覆盖来源列出的教室，不能据此判断能否入内。

---

## 餐饮、运动与出行

- **校园餐饮**：参考 [sjtu-agent 的就餐指数查询](https://github.com/kuan-er/sjtu-agent/blob/main/sjtu_agent/data/canteen_crowd.py)，以[交大生活](https://campuslife.sjtu.edu.cn/ui/index)当前的 `jczs/main` 和 `jczs/sub` 为准。按校区区分同名餐厅。`isOpen` 用于提示暂停营业，供餐时段还要核对 `scheduleStatus` 和各分区的 `bldIds`。只展示 `curRates` 中上海当天 10 分钟内的最新记录，缺数据时保留餐次，不以昨日曲线或无时间戳的总览值补齐。`compare_sjtu_dining_indices` 先查一次目录，核对 2 至 4 个不同编号后并行查分区。所有响应到齐时统一检查时间，按指定顺序展示，单独列出未能读取的餐厅。`canteensWithIndex` 统计至少一个分区有当期数据的餐厅数。各分区的指数不相加，也不据此推算空座。
- **[就餐指南](https://houqin.sjtu.edu.cn/web/fwdh/cysy)**：使用后勤的公开查询，核对栏目、标题及发布日期。按校区与餐厅拆分原文，在校园卡充值段落前停止。保留整楼常规餐次、楼层、档口的先后关系和工作日例外，不把大楼时段套给每个商家。和交大生活就餐指数的覆盖范围各自独立。
- **[后勤通知](https://houqin.sjtu.edu.cn/web/news/tzgg)**：在后勤中心按标题搜索，按原站每页 10 项核对页码和数量。仅返回原站明确标为公开查看且已发布的标题、日期、编号与站内链接。列表还可能含招聘、名单类通知，不提取人员、正文和附件。起止日期只作用于当前页的发布日期，含起始日，不含结束日，保留原站翻页。
- **体育场馆**：按[交大体育场馆平台](https://sports.sjtu.edu.cn/pc/)公开目录的请求格式查询。仅向 `campus/list`、`motionType/typeListByCampus`、`venue/list` 三个目录接口提交查询表单。项目名称须匹配平台选项，馆名在本机筛选。个人预约页对应 `flag=0`，专场活动页对应 `flag=1`。每次核对返回条数与总数，最多 50 处。平台的项目筛选和馆名搜索可能返回不同结果。`openTime` 仅为目录时段，不查询订单或发起预约。
- **校园交通**：根据[电子地图的巴士查询](https://map.sjtu.edu.cn/resources/jmap/bus.js)读取闵行校园巴士双向站点。`index` 表示站序，查时刻使用对应方向的外层 `id`。内层 `station.id` 在同一地点的两个方向上可能不同，也可能在首末站重复。`get_sjtu_bus_routes` 按当前站序截取菁菁堂广场各方向起点至终点的校内区间，按上下车角色分别匹配站名，关键词只在本机使用。站数不计上车站，不跨终点拼接，也不推断[东川路地铁站短驳](https://www.sjtu.edu.cn/tg/20230218/179052.html)是否与校内班次直通。查时刻前先核对方向和编号，保留每班的 `execution_date`。只在上海当天有对应班次时计算下一计划时刻，数据可能停留在前一天。[后勤班车指南](https://houqin.sjtu.edu.cn/web/fwdh/jtzn)保留正文顺序，并在原位置标出站内时刻表图片编号。
- **校区通勤**：按[交大生活](https://campuslife.sjtu.edu.cn/ui/commuting?id=1)的展示逻辑读取 `/api/v1/commute/timetable/1`（徐汇出发）或 `/2`（闵行出发）第一条校区线路，核对两端，不混入小区专线。官网列出 `count=0` 的时刻，结果将它们标为需核对。`/api/v1/curStage` 的 `type` 按校方页面映射到表名，1 对应学期中，2、3 对应节假日，4、5 对应寒暑假。仅当日期是上海当天且表名唯一时标注参考表。考试周调时、春节停驶和预约政策需另查后勤指南与通知。
- **校门通行**：读取[交大生活校门开放情况](https://campuslife.sjtu.edu.cn/ui/gate)，展示行人与非机动车、机动车各自的时段及限行提示。关闭时隐藏遗留时段，按时段开放时忽略历史关闭说明，保留进出方向等备注。数据未提供实时通行或个人入校资格，临时安排仍应核对[校园管理办公室](https://xygl.sjtu.edu.cn/)通知。
- **[校园地图](https://map.sjtu.edu.cn/)**：沿用[电子地图的地点查询方式](https://map.sjtu.edu.cn/resources/jmap/tab1.js)，用表单提交地点名与校区，类别在本地筛选。按编号查地址、常规时段、简介及地图单独标注的餐厅。忽略维护者账号、联系方式和自由备注。同名地点的类别和坐标可能不同，务必先确认设施类别。

---

## 软件与网络

- **正版软件**：查询[交大正版软件授权中心](https://software.sjtu.edu.cn/List/rjlb)的公开目录，只允许访问目录列出的站内软件页。版本取自注意事项中的标注，不从网址推断。只列支持系统、版本、授权方式提及的渠道和帮助栏目，不转发下载链接、激活码或操作指令。
- **开源镜像**：按项目名合并 SJTUG [同步目录](https://mirror.sjtu.edu.cn/api/lug-summary.json)和[帮助目录](https://mirror.sjtu.edu.cn/docs)。区分上次成功与上次尝试结束，时间转为北京时间。只有帮助的项目不推测运行状态。仓库地址只使用镜像站的三个已知站点，帮助链接限镜像站和教育网镜像帮助站。不改本机软件源。
- **交我算**：参考 [Dela Wiki 计算与网络](https://github.com/Chang-Yo/Dela/wiki/Compute) 与 [Sphinx 索引实现](https://github.com/sphinx-doc/sphinx/blob/master/sphinx/search/__init__.py)。按[交我算平台手册](https://docs.hpc.sjtu.edu.cn/)实际发布的目录解析 `Search.setIndex(...)` 内的 JSON。校验篇名、相对网址、章节引用和页内定位符，不执行脚本。查询词在本机匹配。篇名命中时优先展示文章，其他匹配可直接定位到小节。仅提供文档入口，不查询个人资源或提交计算任务。
- **信息服务指南**：按[网络信息中心](https://net.sjtu.edu.cn/)的 17 项服务做本地目录。选中服务后仅读取当前标签对应的站内文章列表，排除页面中残留的旧栏目。网络短信仅有外部帮助，保留官网入口。读文章时再次核对列表、编号与标题。只返回纯文本和更新时间，不加载图片、附件或执行页面脚本。

---

## 学生社区与校园网址

- **往年课程笔记**：离线目录来自 [AI-SJTU](https://github.com/aisjtu/aisjtu.github.io)、[glimmeringlight](https://github.com/glimmeringlight/sjtu-notes)、[HengtaoWu](https://github.com/HengtaoWu/sjtu-cs-archive)、[UNIkeEN](https://github.com/UNIkeEN/course-notes)、[YanjieZe](https://github.com/YanjieZe/SJTU_Course_Notes)、[Galaxies99](https://github.com/Galaxies99/SJTU-course-notes)、[kxxwz](https://github.com/kxxwz/SJTU-Courses)。只保留学科、课名、来源、核对过的提交和文件或目录路径，不保存笔记正文。更新时用 [Git Trees](https://docs.github.com/en/rest/git/trees#get-a-tree) 对照路径，排除空目录与占位页。学生资料可能过时，请尊重原作者的使用条件。
- **校园经验目录**：从 [SJTU Wiki 导航](https://sjtu.wiki/navigation)的侧栏和[生存手册公开目录](https://survivesjtu.gitbook.io/survivesjtumanual/llms.txt)提取章节层级。按[手册声明](https://survivesjtu.gitbook.io/survivesjtumanual/xu/sheng-ming)只提供检索和原文入口，不复制正文。忽略标题中明确标注 TODO 的草稿入口，保留其已命名的子章节。某个来源暂不可用时，结果标注缺失来源。
- **校园网址（directory）**：命令行、桌面端与 `search_sjtu_services` 都读取 `internal/services/directory/directory.go`。搜索在本机完成，返回分类、名称和链接。新增校外入口（馆藏检索、传承交大、SJTU Wiki、生存手册）只能按目录中的完整 HTTPS 地址从桌面端打开，不能追加参数或改用同域其他地址。更新下载链接另行检查。这些链接由用户点击后交给默认浏览器处理，后续跳转和站点登录由浏览器管理。
