package cli

import "testing"

func TestBusRejectsInvalidFlagsWithoutLeakingSecrets(t *testing.T) {
	checkInvalidFlags(t, [][]string{
		{"bus", "commute"},
		{"bus", "commute", "--from", "secret-marker"},
		{"bus", "commute", "--from", "闵行", "--id", "1"},
		{"bus", "stops", "--direction", "secret-marker"},
		{"bus", "route", "--from", "secret-marker"},
		{"bus", "route", "--from", "四餐", "--to", "第四餐饮大楼"},
		{"bus", "route", "--direction", "顺时针", "--from", "包玉刚", "--to", "东上院"},
		{"bus", "timetable", "--direction", "逆时针"},
		{"bus", "timetable", "--id", "59"},
		{"bus", "guide", "--id", "1"},
	})
}
