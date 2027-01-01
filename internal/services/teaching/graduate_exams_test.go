package teaching

import "testing"

func TestGraduateExamEnvelope(t *testing.T) {
	const ok = `{"code":"0","datas":{"wdksxxcx":{"totalSize":11,"pageNumber":2,"pageSize":10,"extParams":{"code":1,"totalPage":2},"rows":[{"KSLXDM_DISPLAY":"闭卷"}]}}}`
	g, err := graduateExamGrid([]byte(ok), 2)
	if err != nil || g.page != 2 || *g.Total != 11 || *g.Pages != 2 || len(g.Items) != 1 {
		t.Fatal("incorrect page", err)
	}
	const empty = `{"code":"0","datas":{"wdksxxcx":{"totalSize":0,"pageNumber":1,"pageSize":10,"extParams":{"code":1,"totalPage":0},"rows":[]}}}`
	g, err = graduateExamGrid([]byte(empty), 1)
	if err != nil || len(g.Items) != 0 || *g.Total != 0 {
		t.Fatal("empty page", err)
	}
	for _, raw := range []string{
		`{}`, `{"code":"0","datas":{"other":{"rows":[]}}}`,
		`{"code":"0","datas":{"wdksxxcx":{"totalSize":11,"pageNumber":2,"pageSize":10,"extParams":{"code":1,"totalPage":2},"rows":[]}}}`,
		`{"code":"0","datas":{"wdksxxcx":{"totalSize":0,"pageNumber":2,"pageSize":10,"extParams":{"code":1,"totalPage":1},"rows":[]}}}`,
		`{"code":"0","datas":{"wdksxxcx":{"totalSize":0,"pageNumber":1,"pageSize":10,"extParams":{"code":1,"totalPage":0},"rows":[]}}}`,
	} {
		if _, err := graduateExamGrid([]byte(raw), 2); err == nil {
			t.Fatal("accepted incomplete or wrong page")
		}
	}
}
