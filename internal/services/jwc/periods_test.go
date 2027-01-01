package jwc

import "testing"

func TestClassPeriodRanges(t *testing.T) {
	for raw, want := range map[string]PeriodBlock{"1": {1, 1, "08:00", "08:45"}, "第３－４节": {3, 4, "10:00", "11:40"}, "11-12节": {11, 12, "18:00", "19:40"}, "11 - 13": {11, 13, "18:00", "20:20"}} {
		if got, ok := ParsePeriods(raw); !ok || got != want {
			t.Errorf("%s = %+v", raw, got)
		}
	}
	for _, raw := range []string{"", "0", "13", "12-13", "11-14", "10-13", "2-1", "1 2", "1,4", "1-2节 另排课"} {
		if _, ok := ParsePeriods(raw); ok {
			t.Errorf("unexpected range %s", raw)
		}
	}
}
