package jwc

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Dela-Agent-Project/sjtu-mcp/internal/services/shared"
)

const ClassTimesURL = "https://jwc.sjtu.edu.cn/info/1041/1110.htm"

type PeriodBlock struct {
	First int    `json:"firstPeriod"`
	Last  int    `json:"lastPeriod"`
	Start string `json:"startTime"`
	End   string `json:"endTime"`
}

func (p PeriodBlock) Text() string {
	label := strconv.Itoa(p.First)
	if p.Last != p.First {
		label += "–" + strconv.Itoa(p.Last)
	}
	return "第" + label + "节  " + p.Start + "–" + p.End
}

// The registrar lists only a combined evening block for periods 11–13.
var classTimes = [...]PeriodBlock{
	{1, 1, "08:00", "08:45"}, {2, 2, "08:55", "09:40"},
	{3, 3, "10:00", "10:45"}, {4, 4, "10:55", "11:40"},
	{5, 5, "12:00", "12:45"}, {6, 6, "12:55", "13:40"},
	{7, 7, "14:00", "14:45"}, {8, 8, "14:55", "15:40"},
	{9, 9, "16:00", "16:45"}, {10, 10, "16:55", "17:40"},
	{11, 11, "18:00", "18:45"}, {12, 12, "18:55", "19:40"},
	{11, 13, "18:00", "20:20"},
}

var periodPattern = regexp.MustCompile(`^第? *([0-9]{1,2})(?: *[-~—–至] *([0-9]{1,2}))? *节?$`)

func ParsePeriods(raw string) (PeriodBlock, bool) {
	m := periodPattern.FindStringSubmatch(shared.NormalizeSearch(strings.TrimSpace(raw)))
	if m == nil {
		return PeriodBlock{}, false
	}
	first, _ := strconv.Atoi(m[1])
	last := first
	if m[2] != "" {
		last, _ = strconv.Atoi(m[2])
	}
	if first < 1 || last < first || last > 13 || last == 13 && first != 11 {
		return PeriodBlock{}, false
	}
	return PeriodRange(first, last), true
}

type ClassTimesResult struct {
	Items []PeriodBlock `json:"items"`
	URL   string        `json:"url"`
	Note  string        `json:"note"`
}

func ClassTimes() (ClassTimesResult, string) {
	out := ClassTimesResult{
		Items: classTimes[:], URL: ClassTimesURL,
		Note: "上海时间，按教务处公布的常规上课时间整理。第 13 节仅见于晚间三节连上。特殊安排以课程通知为准。",
	}
	return out, shared.FormatRows(out.Items, nil, PeriodBlock.Text) + "\n" + out.Note + "\n" + out.URL
}

func PeriodRange(first, last int) PeriodBlock {
	return PeriodBlock{first, last, classTimes[first-1].Start, classTimes[last-1].End}
}
