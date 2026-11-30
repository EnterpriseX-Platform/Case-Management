package logql

import (
	"context"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var t0 = time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

func sample() *store.Memory {
	m := store.NewMemory()
	var ls []*store.LogLine
	add := func(min int, lv, ct, line string) {
		ls = append(ls, &store.LogLine{At: t0.Add(time.Duration(min) * time.Minute), Labels: map[string]string{"level": lv, "case_type": ct}, Line: line})
	}
	add(1, "info", "claim", `{"msg":"started","case":"C-1","duration_ms":12}`)
	add(2, "error", "claim", `{"msg":"connector erp failed","case":"C-1","connector":"erp","duration_ms":1200,"http":{"status":503}}`)
	add(3, "warn", "claim", `{"msg":"goal passed","case":"C-2","step":"assess","duration_ms":640}`)
	add(4, "error", "leave", `{"msg":"connector dms failed","case":"L-1","connector":"dms","duration_ms":900}`)
	add(12, "info", "claim", `msg="stage changed" case=C-2 from=intake to=assess`)
	_ = m.AddLogs(context.Background(), ls)
	return m
}

func run(t *testing.T, q string) *Result {
	t.Helper()
	pq, err := Parse(q)
	if err != nil {
		t.Fatalf("parse %s: %v", q, err)
	}
	r, err := Run(context.Background(), pq, sample().QueryLogs, Params{From: t0, To: t0.Add(15 * time.Minute), Step: 5 * time.Minute})
	if err != nil {
		t.Fatalf("run %s: %v", q, err)
	}
	return r
}

func TestLogQueries(t *testing.T) {
	cases := map[string]int{
		`{case_type="claim"}`:                                                    4,
		`{case_type=~"claim|leave", level!="info"}`:                              3,
		`{level=~".+"} |= "connector"`:                                           2,
		`{level=~".+"} |= "connector" != "dms"`:                                  1,
		`{level=~".+"} |~ "goal|stage"`:                                          2,
		`{level=~".+"} | json | duration_ms > 800`:                               2,
		`{level=~".+"} | json | duration_ms >= 1000`:                             1,
		`{level=~".+"} | json | http_status = "503"`:                             1,
		`{level=~".+"} | json | connector=~"e.*" and duration_ms < 2000`:         1,
		`{case_type="claim"} | logfmt | to="assess"`:                             1,
		`{case_type="claim"} | pattern "<_>msg\":\"<m>\"<_>" | m="goal passed"`:  1,
		`{case_type="claim"} | regexp "case\":\"(?P<cid>[A-Z]-\\d)" | cid="C-1"`: 2,
	}
	for q, want := range cases {
		if got := run(t, q).Matched; got != want {
			t.Errorf("%s: got %d lines, want %d", q, got, want)
		}
	}
	r := run(t, `{case_type="claim"} | json | line_format "{{.case}} {{.msg | upper}}"`)
	if r.Rows[len(r.Rows)-1].Line != "C-1 STARTED" {
		t.Errorf("line_format: %q", r.Rows[len(r.Rows)-1].Line)
	}
	r = run(t, `{case_type="claim"} | json | label_format who=case | keep who`)
	if r.Rows[len(r.Rows)-1].Fields["who"] != "C-1" || len(r.Rows[len(r.Rows)-1].Fields) != 1 {
		t.Errorf("label_format/keep: %v", r.Rows[len(r.Rows)-1].Fields)
	}
	if len(r.Volume) == 0 {
		t.Error("no volume")
	}
}

func TestMetricQueries(t *testing.T) {
	r := run(t, `sum by (level) (count_over_time({case_type=~".+"}[5m]))`)
	got := map[string]float64{}
	for _, s := range r.Series {
		for _, p := range s.Points {
			got[s.Labels["level"]] += p.V
		}
	}
	if got["error"] != 2 || got["info"] != 2 || got["warn"] != 1 {
		t.Errorf("sum by level: %v", got)
	}
	r = run(t, `sum(rate({case_type="claim"}[5m]))`)
	if len(r.Series) != 1 || r.Series[0].Points[0].V != 3.0/300 {
		t.Errorf("rate: %+v", r.Series)
	}
	r = run(t, `max_over_time({level="error"} | json | unwrap duration_ms [15m]) by (case_type)`)
	if len(r.Series) != 2 {
		t.Errorf("unwrap by: %+v", r.Series)
	}
	r = run(t, `topk(1, sum by (case_type) (count_over_time({level=~".+"}[15m])))`)
	for _, s := range r.Series {
		if s.Labels["case_type"] != "claim" {
			t.Errorf("topk kept %v", s.Labels)
		}
	}
	r = run(t, `sum(count_over_time({level="error"}[5m])) / sum(count_over_time({level=~".+"}[5m])) * 100`)
	if len(r.Series) != 1 || r.Series[0].Points[0].V != 50 {
		t.Errorf("ratio: %+v", r.Series)
	}
	r = run(t, `sum(count_over_time({level=~".+"}[5m])) > 2`)
	if len(r.Series) != 1 || len(r.Series[0].Points) != 1 {
		t.Errorf("comparison filter: %+v", r.Series)
	}
	r = run(t, `absent_over_time({case_type="nothing"}[5m])`)
	if len(r.Series) != 1 {
		t.Errorf("absent: %+v", r.Series)
	}
}

func TestParseErrors(t *testing.T) {
	for _, q := range []string{`{}`, `{a="b"`, `count_over_time({a="b"})`, `sum_over_time({a="b"}[5m])`, `{a="b"} | nope`, `{a=~"("}`} {
		if _, err := Parse(q); err == nil {
			t.Errorf("%s: want an error", q)
		}
	}
}
