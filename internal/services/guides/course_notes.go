package guides

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/core"
	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

var numberedNoteSubject = regexp.MustCompile(`(数学分析|高等数学|大学物理)\s*(i{1,3})\b`)

type CourseNotesQuery struct {
	Category string `json:"category,omitempty" jsonschema:"all 全部（默认）、math 数学、cs 计算机、ai 人工智能、ee 电子信息、physics 物理与力学、general 经济与通识。"`
	Query    string `json:"query,omitempty" jsonschema:"按课程号、课程名或学科搜索，空格分隔的词均需匹配。可用高数、线代、计组等简称。"`
	Page     *int   `json:"page,omitempty" jsonschema:"从 1 开始，每页 15 条。"`
}

type courseNote struct {
	category, title, path string
}

// Pin the reviewed directories and individual notes. The catalog contains no file contents.
var courseNoteSources = []struct {
	repo, revision string
	notes          []courseNote
}{
	{"HengtaoWu/sjtu-cs-archive", "cd7cdede56f7ef6a5e8be1f7bdb2c0636328f8d3", []courseNote{
		{"math", "MATH1201 高等数学（I）、MATH1202 高等数学（II）", "MATH1201(1202)/高数_WHT.pdf"},
		{"math", "MATH1207 概率统计", "MATH1207/概统笔记.pdf"},
		{"math", "CS2501 离散数学", "CS2501/离散数学笔记.pdf"},
		{"math", "CS2304 计算机科学中的数学基础", "CS2304/CS2304手写笔记.pdf"},
		{"cs", "CS2307 计算机组成", "CS2307/ComputerOrgnization.pdf"},
		{"cs", "CS2311 现代操作系统（进阶）", "CS2311/操作系统笔记.pdf"},
		{"cs", "CS2312 算法与复杂性（进阶）", "CS2312/算法与复杂性.pdf"},
	}},
	{"UNIkeEN/course-notes", "e20070d71b0dabebe36767497781cac0230fb9f6", []courseNote{
		{"cs", "CS0501 数据结构", "CS0501_Data Structure/速通整理.pdf"},
		{"cs", "CS2305 计算机系统结构", "CS2305_Computer System Architecture/CS2305 笔记整理.pdf"},
		{"ai", "CS3308 机器学习", "CS3308_Machine Learning/简要笔记.pdf"},
		{"ai", "CS7304H 统计学习理论与方法", "CS7304H_Statistical Learning Theory and Methods/notes.pdf"},
		{"ai", "CS7345 人工智能计算系统", "CS7345_AI Computing Systems/notes.pdf"},
		{"ee", "EST2501 数字电子技术", "EST2501_Digital Electronics/数电笔记.pdf"},
		{"physics", "PHY1252 大学物理（II）（A 类）", "PHY1252_University Physics (A) II/大雾2笔记.pdf"},
	}},
	{"kxxwz/SJTU-Courses", "3cf550bf6e5c422a921cb4dedbe01e9c2f40204b", []courseNote{
		{"math", "MA357 数理统计 · 期末复习", "MA357 数理统计/期末复习笔记.pdf"},
		{"math", "X071571 最优化方法 · 部分课堂笔记", "X071571 最优化方法/课堂笔记(手写)(不完整).pdf"},
	}},
	{"glimmeringlight/sjtu-notes", "a7d588acbddc4d3a66cf61547d0847db2e92eb3e", []courseNote{
		{"ee", "EE0501 电路理论", "docs/notes/grade2/EE0501"},
		{"ee", "EST2501 数字电子技术", "docs/notes/grade2/EST2501"},
		{"math", "MATH1206 数理方法", "docs/notes/grade2/MATH1206"},
		{"physics", "MECH2508 理论力学", "docs/notes/grade2/MECH2508"},
		{"physics", "PHY1252 大学物理（II）", "docs/notes/grade2/PHY1252"},
		{"general", "ECON2402 计量经济学", "docs/notes/grade2-2/ECON2402"},
		{"ee", "ICE2501 信号与系统（B 类）", "docs/notes/grade2-2/ICE2501"},
		{"math", "NIS2333 近世代数", "docs/notes/grade2-2/NIS2333"},
		{"cs", "NIS2336 编译原理", "docs/notes/grade2-2/NIS2336"},
		{"ee", "NIS2337 信息论基础", "docs/notes/grade2-2/NIS2337"},
		{"physics", "PHY1253 大学物理（III）", "docs/notes/grade2-2/PHY1253"},
	}},
	{"aisjtu/aisjtu.github.io", "658fd4fc400738e33dea9e4192030ccf0e3c44e1", []courseNote{
		{"cs", "C++ 程序设计复习", "Resource/11/C++"},
		{"math", "数学分析（I）", "Resource/11/数学分析"},
		{"math", "离散数学", "Resource/11/离散数学"},
		{"math", "线性代数", "Resource/11/线性代数"},
		{"ai", "AI1602 人工智能问题求解与实践", "Resource/12/AI1602人工智能问题求解与实践"},
		{"cs", "CS1652 数据结构（AI）", "Resource/12/CS1652数据结构（AI）"},
		{"ee", "EE0501H 电路理论（荣誉）", "Resource/12/EE0501H电路理论（荣誉）"},
		{"ee", "EST2501 数字电子技术", "Resource/12/EST2501数字电子技术"},
		{"math", "MA1204 数学分析（II）", "Resource/12/MA1204数学分析II"},
		{"physics", "PHY1251 大学物理（A 类）", "Resource/12/PHY1251大学物理(A类)"},
		{"math", "CS2601 线性优化与凸优化", "Resource/21/CS2601线性优化与凸优化"},
		{"cs", "CS2651 计算机体系结构", "Resource/21/CS2651计算机体系结构"},
		{"ee", "ICE2501 信号与系统", "Resource/21/ICE2501信号与系统"},
		{"math", "MA1207 概率统计", "Resource/21/MA1207概率统计"},
		{"general", "MARX1204 马克思主义基本原理", "Resource/21/MARX1204马克思主义原理"},
	}},
	{"Galaxies99/SJTU-course-notes", "8a84b829ffc63d50e639d495cc12575f2fc65c11", []courseNote{
		{"cs", "CS157 程序设计思想与方法 C++（荣誉）", "CS157 the Methods of Programming (C++) (Honor)"},
		{"cs", "CS158 数据结构（荣誉）", "CS158 Data Structure (Honor)"},
		{"cs", "CS214 算法与复杂性", "CS214 Algorithm and Complexity"},
		{"cs", "CS307 操作系统（D 类）", "CS307 Operating System (D)"},
		{"cs", "CS359 计算机系统结构（A 类）", "CS359 Computer Architecture (A)"},
		{"ai", "CS385 机器学习", "CS385 Machine Learning"},
		{"ai", "CS386 数字图像处理", "CS386 Digital Image Processing"},
		{"cs", "CS467 计算理论", "CS467 Theory of Computation"},
		{"math", "CS499 计算机科学中的数学基础", "CS499 Mathmatical Foundation of Computer Science"},
		{"general", "EC109 经济学原理", "EC109 Principles of Economics"},
		{"cs", "EI209 计算机组成", "EI209 Computer Organization"},
		{"physics", "EM219 工程力学（荣誉）", "EM219 Engineering Mechanics (Honor)"},
		{"math", "MA239 离散数学（荣誉）", "MA239 Discrete Mathematics (Honor)"},
		{"math", "MA263 概率统计（荣誉）", "MA263 Probability and Statistics (Honor)"},
		{"physics", "PH070 大学物理（I）（荣誉）", "PH070 University Physics (I) (Honor)"},
		{"physics", "PH071 大学物理（II）（荣誉）", "PH071 University Physics (II) (Honor)"},
		{"cs", "SE305 数据库技术", "SE305 Database techniques"},
		{"general", "TH007 马克思主义基本原理", "TH007 Marxism Basic Principle"},
	}},
	{"YanjieZe/SJTU_Course_Notes", "b5e3b2061f763c8e55d91fc767ce1dfa09a4d611", []courseNote{
		{"cs", "CS339 计算机网络", "CS339-计算机网络"},
		{"math", "MA238 离散数学", "da-er/ma238-li-san-shu-xue/notes.md"},
		{"general", "TH029 毛概 · 复习要点", "da-er/th029-mao-gai/fu-xi-yao-dian-yu-bian-xi-ti-yu-wen-da-ti.md"},
		{"general", "CS240 计算机伦理学", "da-san/cs240-ji-suan-ji-lun-li-xue/review.md"},
		{"ai", "CS410 人工智能", "da-san/cs410-ren-gong-zhi-neng/ai-review.md"},
	}},
}

func SearchCourseNotes(q CourseNotesQuery) (*shared.StudentGuidesPage, string, error) {
	page := 1
	if q.Page != nil {
		page = *q.Page
	}
	subjects := map[string]string{"math": "数学", "cs": "计算机", "ai": "人工智能", "ee": "电子信息", "physics": "物理与力学", "general": "经济与通识"}
	all := q.Category == "" || q.Category == "all"
	if page < 1 || !all && subjects[q.Category] == "" {
		return nil, "", core.NewFailure(core.ErrUsage)
	}
	page, filter, err := shared.PageFilter(q.Query, page)
	if err != nil {
		return nil, "", err
	}
	filter = strings.NewReplacer("高数", "高等数学", "数分", "数学分析", "线代", "线性代数", "概统", "概率统计", "计组", "计算机组成", "计网", "计算机网络", "数电", "数字电子技术").Replace(filter)
	filter = numberedNoteSubject.ReplaceAllString(filter, "$1($2)")
	out := &shared.StudentGuidesPage{Items: []shared.StudentGuide{}, Page: page, Note: "离线索引仅列学生公开分享的笔记或资料目录。课号、考核内容可能已变，请以本学期大纲为准。打开链接将访问 GitHub。"}
	var items []shared.StudentGuide
	for _, src := range courseNoteSources {
		for _, entry := range src.notes {
			if !all && entry.category != q.Category {
				continue
			}
			view := "tree"
			if strings.HasSuffix(entry.path, ".pdf") || strings.HasSuffix(entry.path, ".md") {
				view = "blob"
			}
			link := url.URL{Scheme: "https", Host: "github.com", Path: "/" + src.repo + "/" + view + "/" + src.revision + "/" + entry.path}
			items = append(items, shared.StudentGuide{Source: src.repo, Section: subjects[entry.category], Title: entry.title, URL: link.String()})
		}
	}
	return out.FilterGuides(items, strings.Fields(filter))
}
