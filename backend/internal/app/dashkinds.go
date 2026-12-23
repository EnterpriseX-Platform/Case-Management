package app

import "github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"

// chartKinds are the ways a chart is drawn.
var chartKinds = map[string]bool{"": true, "bars": true, "lines": true, "table": true, "stacked": true, "full": true, "area": true, "combo": true,
	"donut": true, "gauge": true, "heat": true, "treemap": true, "radar": true, "flow": true}

func checkKind(w *store.Widget) error {
	if w.Type == "chart" && !chartKinds[w.Chart] {
		return invalid("%s: unknown kind of chart %q", firstNonEmpty(w.Title, w.Type), w.Chart)
	}
	return nil
}

// drawnAs is the kind a chart is printed as: bars where what is counted does
// not fit the chosen one, as on screen (lacks in dashboards/kinds.ts).
func drawnAs(w store.Widget, rows int) string {
	see := shown(w.Measures)
	n, whole := len(see), true
	if n > 0 {
		m := w.Measures[see[0]]
		whole = m.Agg == "" || m.Agg == "count" || m.Agg == "sum"
	}
	ok := true
	switch w.Chart {
	case "heat":
		ok = w.GroupBy != "" && w.SplitBy != ""
	case "flow":
		ok = w.GroupBy != "" && w.SplitBy != "" && whole
	case "stacked", "full":
		ok = whole && (w.SplitBy != "" || n > 1)
	case "area":
		ok = w.GroupBy != "" && (whole || w.SplitBy == "" && n == 1)
	case "lines":
		ok = w.GroupBy != ""
	case "donut", "treemap":
		ok = whole && w.SplitBy == ""
	case "combo":
		ok = w.SplitBy == "" && n > 1
	case "radar":
		ok = rows > 2
	}
	if !ok || w.Chart == "" {
		return "bars"
	}
	return w.Chart
}
