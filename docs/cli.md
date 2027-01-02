# 命令行速查

返回 [README](../README.md) · [能力清单](capabilities.md) · [按服务配置 Agent](capabilities.md#按服务配置-agent)

```sh
# 界面、MCP 与环境检查
sjtu-mcp                              # 在终端打开桌面控制台
sjtu-mcp --version                    # 查看版本
sjtu-mcp gui                          # 显式打开桌面控制台
sjtu-mcp install                      # 直接打开「接入 Agent」标签页
sjtu-mcp mcp                          # 显式启动 stdio MCP Server
sjtu-mcp tools                        # 分类列出服务标识和工具数量
sjtu-mcp tools --query 课表           # 本机检索工具名和说明，输入 --json 可读结构化结果
sjtu-mcp tools --query "日历 课表"    # 找到 export_sjtu_timetable_calendar
sjtu-mcp tools --services jwc,canvas  # 查看该组合下的完整工具清单
sjtu-mcp mcp --services public        # 供客户端启动，只提供无需登录的工具
sjtu-mcp config                       # 打印指向本机安装路径的 MCP JSON 配置
sjtu-mcp doctor                       # 检查本地目录、系统钥匙串与原生 WebView 状态

# 登录、状态与退出
sjtu-mcp login [服务]                  # 默认教务网，可选 activity / wj / share / pan / canvas / jcourse / shuiyuan / mail
sjtu-mcp login --role student         # 本科生，默认身份，也可写 --role undergraduate
sjtu-mcp login --role graduate        # 研究生，此后课表和考试默认使用研究生平台
sjtu-mcp login --role teacher         # 教师，验证教务主页
sjtu-mcp status teaching --json       # 核对连接状态和 role
sjtu-mcp status [服务]                 # 在线检查各服务连接状态（支持 --json）
sjtu-mcp logout [服务]                 # 清除单项或全部本机凭据（水源远端撤销加 --revoke）

# 日常查询
sjtu-mcp search 作业                   # 本地搜索校园网址（无需登录）
sjtu-mcp search 学生社区              # 整类浏览，留空列出全部分类
sjtu-mcp jwc week                      # 今天是第几周，有没有假期或调课
sjtu-mcp jwc week --date 2026-09-20    # 第 1 周周日按第 3 周周五课表执行
sjtu-mcp jwc calendar --year 2026-2027 # 整学年校历，省略 --year 查当前学年
sjtu-mcp curriculum list --cohort 2026 --query 计算机  # 公开主修计划，筛选条件发往学校
sjtu-mcp curriculum detail --id 4E34A4CBEA26FFC1E065F8163EE1DCCC  # 查各课程模块的学分与备注
sjtu-mcp curriculum courses --id 4E34A4CBEA26FFC1E065F8163EE1DCCC --query CS0501
sjtu-mcp curriculum courses --id 4E34A4CBEA26FFC1E065F8163EE1DCCC --scope group --query "人文学科（2022）"
sjtu-mcp curriculum minors --cohort 2025 --query 计算机  # 省略年级时取已公布的最新一届
sjtu-mcp curriculum minor --cohort 2025 --code FX073  # 代码可能随年级变化
sjtu-mcp jwc list --category calendar  # 查历年校历，也可用 notices 查教学通知
sjtu-mcp jwc read --id info/1252/127301  # 读教务处站内文章及附件链接
sjtu-mcp graduate list --category training --query 选课  # 在当前页的站内标题中筛选
sjtu-mcp graduate read --id Z3MzODU5    # 读研究生院选课通知与附件目录
sjtu-mcp graduate forms --query 缓考     # 在研究生院下载中心查表格，不下载
sjtu-mcp graduate forms --category degree --query "硕士 答辩"
sjtu-mcp templates search --category campus --query PPT
sjtu-mcp templates search --query "毕设 开题"      # 只查链接，版本请核对院系要求
sjtu-mcp templates search --category graduate --query LaTeX
sjtu-mcp lectures list --since today   # 当页今天及以后的讲座，省略日期可查往期
sjtu-mcp career events --when tomorrow # 明天的专场宣讲会，留意取消标记
sjtu-mcp career events --kind online   # 即将举办的空中宣讲会
sjtu-mcp career events --kind fair --when all --query 秋季  # 含往期的秋季双选会
sjtu-mcp career jobs --kind internship --major 计算机  # 实习公告，可能含专业不限的岗位
sjtu-mcp career jobs --role 编译器     # 按岗位名查招聘公告，留意截止日期
sjtu-mcp career job --id 276395848139673600  # 按公告字符串编号查看岗位要求
sjtu-mcp map search --query 陈瑞球 --category 教学楼  # 默认闵行，可用 --campus 徐汇 等
sjtu-mcp map place --id 99            # 选择对应设施的编号查看地址
sjtu-mcp library hours                # 常规开放表与考试季备注
sjtu-mcp library notices --query 开放   # 查节假日或临时调整
sjtu-mcp library counts               # 核对馆方统计时间，人数不能推算空座
sjtu-mcp library databases --query "工学 会议文献"  # 同时满足两个条件
sjtu-mcp study rooms --building 上院 --query 201  # 楼名精确匹配，不含东上院
sjtu-mcp bus stops --query 包玉刚       # 先确认方向和站点编号
sjtu-mcp bus route --from 包图 --to 四餐 # 查校内方向、乘坐站数和上车站编号
sjtu-mcp bus timetable --direction 顺时针 --id 59  # 核对执行日期，非实时到站
sjtu-mcp bus commute --from 徐汇      # 徐汇到闵行，按学期、寒暑假、节假日分表
sjtu-mcp bus guide                    # 徐汇、张江等校区班车指南和时刻表原图
sjtu-mcp dining list --campus 闵行 --query 二餐
sjtu-mcp dining guide --campus 闵行 --query 面馆   # 查后勤原文，留意指南发布日期
sjtu-mcp dining guide --query "二餐 二楼 陈香贵"  # 单独写二楼、2楼或 2F 可限定楼层
sjtu-mcp dining index --id 200        # 查看分区和供餐餐次，指数不能推算空座
# 至少两家有当前指数时，另列所选餐厅中指数最低的分区，保留并列及统计时间。
sjtu-mcp dining compare --ids 200,700 # 比较闵行二餐与七餐，缺数据不等于零
sjtu-mcp sports types --campus 徐汇    # 查平台项目名称
sjtu-mcp sports list --campus 徐汇 --sport 羽毛球
sjtu-mcp sports list --query 游泳      # 项目筛选无结果时试试馆名
sjtu-mcp sports list --mode event      # 查看专场活动目录
sjtu-mcp gates list --campus 闵行 --query 校医院  # 查看南三门进出方向
sjtu-mcp news info --section overview  # 学校简介
sjtu-mcp news info --section contacts  # 信息公开网列出的校区地址、邮编及总机
sjtu-mcp news recent --days 14 --query 寒假  # 汇总四个栏目首页，执行日期请看原文
sjtu-mcp news list --category notices --query 寒假  # 查学校通告
sjtu-mcp news logistics --query 巴士 --since 2026-09-01  # 当页从指定日期发布的后勤通知
sjtu-mcp news read --id tg/20261228/228852  # 用列表给出的完整 id 读正文
sjtu-mcp software list --query 科学计算  # 按用途查软件
sjtu-mcp software detail --id MATLAB/R2024  # 用目录返回的编号查当前说明
sjtu-mcp mirrors list --query pip    # 查 PyPI 镜像与对应帮助，不改本机软件源
sjtu-mcp it list                     # 查看服务标识，例如 wifi、vpn、account
sjtu-mcp it list --service wifi --query eduroam
sjtu-mcp it read --id wifi/1215/2711 # 用列表返回的编号查正文，图示请看原页
sjtu-mcp hpc search --query "Slurm 环境变量"   # 定位到手册小节
sjtu-mcp hpc search --topic faq --query 最长运行时间
sjtu-mcp guides search --query 保研    # 搜索两份学生社区目录，按原文链接阅读
sjtu-mcp guides notes --query 高数     # 本地查高等数学笔记，不下载文件
sjtu-mcp guides notes --category cs --query 数据结构
sjtu-mcp guides search --source wiki --query "本科生 选课"
sjtu-mcp timetable --today            # 按登录身份查今日课表，教师查本人本科授课安排
sjtu-mcp timetable --week next        # 查看下周课表，也可用 --week 2 指定教学周
sjtu-mcp timetable --graduate --week current  # 本周研究生课表（仅限学生）
sjtu-mcp timetable --graduate --free --tomorrow  # 明天研究生课表的空档
sjtu-mcp timetable --graduate --week all --export-ics  # 将研究生课表明文保存到本机
sjtu-mcp timetable --periods          # 离线查看上课时间，无需登录
sjtu-mcp timetable --free --tomorrow  # 按当前登录身份查看明天未排课的节次
sjtu-mcp timetable --week current --export-ics  # 按周课表日期导出，也支持 next 或教学周数
sjtu-mcp timetable --date 2026-09-20   # 当天原记录和第 3 周周五参考课表分开显示
sjtu-mcp timetable --semester 2026-2027-1 --week all --export-ics  # 按周次展开常规课表
sjtu-mcp exams --semester 2026-2027-1    # 先核对已公布的考试，支持 --page
sjtu-mcp exams --graduate --semester 2026-2027-1  # 研究生本人考试
sjtu-mcp exams --semester 2026-2027-1 --export-ics  # 含明确起止时间的考试
sjtu-mcp canvas courses               # Canvas 课程列表
sjtu-mcp canvas todo                  # 本人 Canvas 待办事项
sjtu-mcp canvas syllabus --course 123 # 查看对应课程的大纲和原页链接
sjtu-mcp canvas groups --course 123   # 分组权重和舍弃规则，不推算总评
sjtu-mcp canvas assignments --course 123   # 作业编号、要求摘要和提交状态
sjtu-mcp canvas assignment --course 123 --assignment 456 --json  # 查看要求、评分标准和 linkedFiles
sjtu-mcp canvas download --course 123 --assignment 456 --file 789 --confirm-save  # 确认后保存该作业链接的文件
sjtu-mcp canvas grades --course 123 --query 期中  # 仅查本人已公布作业评分
sjtu-mcp canvas course-grades --course 123  # 仅查已公布的课程汇总成绩
sjtu-mcp canvas feedback --course 123 --assignment 456  # 本人提交和评语
sjtu-mcp canvas videos --course 123   # 查录播编号
sjtu-mcp canvas video-views --course 123 --recording 789  # 查可用机位与时长，不返回视频链接
sjtu-mcp canvas subtitles --course 123 --recording 789 --query 线性变换
sjtu-mcp canvas export-subtitles --course 123 --recordings 789,790 --confirm-save  # 批量导出字幕
sjtu-mcp canvas video-summary --course 123 --recording 789
sjtu-mcp canvas summary               # 按状态统计，不列出作业名和分数。可加 --course 123
sjtu-mcp canvas deadlines --days 7    # 从上海今天起查 7 天内到期的作业
sjtu-mcp canvas deadlines --days 14 --export-ics  # 保存两周作业日历，含已提交项
sjtu-mcp canvas missing --submittable # 只查 Canvas 仍允许提交的缺交项
sjtu-mcp canvas quizzes --course 123 # 经典测验的开放、截止、关闭和限时
sjtu-mcp canvas discussions --course 123 --unread
sjtu-mcp canvas discussion --course 123 --topic 77 --page 1 --limit 30  # 读取单个讨论主帖和嵌套回复
sjtu-mcp canvas messages --scope unread --page 1  # 列出站内信，保留未读状态
sjtu-mcp canvas messages --conversation 501  # 读取单条站内信会话
sjtu-mcp canvas recent --days 3 --query 考试       # 按上海日期查近三天的公告标题
sjtu-mcp canvas announcements --course 123 --query 考试
sjtu-mcp canvas folders --course 123 --query 复习
sjtu-mcp canvas files --course 123 --folder 456  # 文件夹编号来自 folders
sjtu-mcp canvas download --course 123 --file 789 --confirm-save  # 用 files 列出的编号，确认保存和进度影响
sjtu-mcp canvas download-course --course 123 --confirm-save  # 确认后按目录批量下载可见课件
sjtu-mcp canvas modules --course 123  # 用 courses 返回的课程编号查看章节
sjtu-mcp canvas items --course 123 --module 456  # 章节编号来自 modules
sjtu-mcp canvas events --course 123 --days 14  # 课程日历事件，不含作业
sjtu-mcp canvas pages --course 123 --query 复习
sjtu-mcp canvas page --course 123 --slug review --confirm-view  # 接受可能更新进度后再读正文
sjtu-mcp jcourse mine --kind enrolled --semester 2025-2026-1
sjtu-mcp jcourse mine --kind followed  # 只看本人关注的课程
sjtu-mcp jcourse my-reviews --rating 5 --order-by updated_at
sjtu-mcp jcourse points --limit 5
sjtu-mcp jcourse courses --query 数学  # 选课社区搜索
sjtu-mcp jcourse filters --query 学分 # 先确认可用的学分值
sjtu-mcp jcourse courses --credit 2.5 --has-review true --order-by rating_count
sjtu-mcp jcourse filters --scope teachers --query 职称
sjtu-mcp jcourse hot --period month --limit 5  # 活跃榜和五星评分分别展示
sjtu-mcp jcourse trend --course 123   # 使用选课社区课程编号
sjtu-mcp jcourse filters --scope reviews --course 123  # 查有点评的学期与星级
sjtu-mcp jcourse reviews --course 123 --rating 4 --order-by like_count
sjtu-mcp jcourse feed --query 小组项目 --order-by created_at
sjtu-mcp jcourse review --id 456       # 用点评编号阅读较长的正文
sjtu-mcp jcourse teacher --teacher 17  # 查看教师姓名、院系和职称
sjtu-mcp jcourse announcements         # 查看选课社区公告
sjtu-mcp shuiyuan search --query 图书馆 # 水源社区搜索
sjtu-mcp shuiyuan tags --query 经验
sjtu-mcp shuiyuan topics --tag 经验分享
sjtu-mcp shuiyuan bookmarks --page 1
sjtu-mcp shuiyuan notifications --unread
sjtu-mcp activity types
sjtu-mcp activity list --type 1 --available
sjtu-mcp activity detail --id 123
sjtu-mcp share points
sjtu-mcp share mine --kind purchases
sjtu-mcp share mine --kind uploads --page 2
sjtu-mcp share mine --kind point_logs --type materials --limit 5
sjtu-mcp share courses --query 高等数学
sjtu-mcp share materials --course 123 --query 试卷
sjtu-mcp share feedback --id 资料编号                     # 查看赞踩和主评论
sjtu-mcp share feedback --id 资料编号 --comment-id 主评论编号 --page 1
sjtu-mcp share purchase --id 资料编号                     # 直接按标价兑换，可用 --points 限定标价
sjtu-mcp share download --id 资料编号 --output "~/Downloads/期末复习/"
sjtu-mcp wj preview --stdin           # 本机检查 JSON 问卷草稿，无需登录
sjtu-mcp wj create --stdin            # 新建线上草稿，不发布
sjtu-mcp wj list --query 报名
sjtu-mcp wj get --id 123
sjtu-mcp wj review --id 123           # 核对题目、填写设置与版本
sjtu-mcp wj publish --id 123 --revision 版本号
sjtu-mcp wj stats --id 123            # 前 20 道基础选择题选项统计
sjtu-mcp pan list --path /            # 浏览交大云盘根目录
sjtu-mcp pan info --path /课程/讲义.pdf
sjtu-mcp pan download --path /课程/讲义.pdf --confirm-save  # 流式下载，不限大小
sjtu-mcp pan mkdir --path /课程/笔记
sjtu-mcp pan upload --path /课程/作业.pdf --file ./作业.pdf [--overwrite]
sjtu-mcp mail count --unread --flagged  # 只返回同时未读和星标的邮件数量
sjtu-mcp mail count --subject 考试 --since 2026-12-01 --before 2027-01-01
sjtu-mcp mail search --unread         # 查看未读邮件摘要，可加 --flagged 筛选星标
```

每个服务都支持 `<服务> --help` 查看完整子命令和参数，例如 `sjtu-mcp mail --help`。查询命令统一支持 `--json` 输出结构化结果。教务网、第二课堂、交大问卷、传承交大、交大云盘需要分别登录，日常使用无需手动复制令牌。除教务网外，已有脚本仍可通过 `login <服务> --stdin` 从标准输入读入各站凭据。切勿传入 jAccount 密码。
