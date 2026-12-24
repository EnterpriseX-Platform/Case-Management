package engine

import (
	"context"
	"testing"
	"time"
)

// Two conditions are true at once: the case goes the way drawn first, whichever
// server it is on and however often the drawing is read.
func TestFirstTrueConditionWins(t *testing.T) {
	for range 30 {
		p := proc(t, `<startEvent id="s"/><exclusiveGateway id="g" default="z"/><userTask id="low"/><userTask id="mid"/><userTask id="high"/><userTask id="none"/><endEvent id="e"/>`+
			flow("1", "s", "g")+cflow("c", "g", "high", "amount &gt; 1000")+cflow("b", "g", "mid", "amount &gt; 100")+cflow("a", "g", "low", "amount &gt; 10")+flow("z", "g", "none")+
			flow("2", "low", "e")+flow("3", "mid", "e")+flow("4", "high", "e")+flow("5", "none", "e"))
		in, _ := begin(t, eng(), p, map[string]any{"amount": 5000})
		if waiting(in, "high") == nil {
			t.Fatalf("went to %s", in.Tokens[0].Node)
		}
	}
}

// A deadline taken from the data of the case: a date there has no time, and the
// deadline was left out without a word. It is that day where the office is.
func TestDeadlineOnADateOfTheCase(t *testing.T) {
	office := time.FixedZone("office", 7*3600)
	p := proc(t, `<startEvent id="s"/><userTask id="a"/><boundaryEvent id="late" attachedToRef="a"><timerEventDefinition><timeDate>${until}</timeDate></timerEventDefinition></boundaryEvent><endEvent id="e"/>`+
		flow("1", "s", "a")+flow("2", "a", "e")+flow("3", "late", "e"))
	for until, want := range map[string]time.Time{
		"2026-11-30":                time.Date(2026, 11, 30, 0, 0, 0, 0, office),
		"2026-11-30T16:30":          time.Date(2026, 11, 30, 16, 30, 0, 0, office),
		"2026-11-30T16:30:00Z":      time.Date(2026, 11, 30, 16, 30, 0, 0, time.UTC),
		"2026-11-30T16:30:00+02:00": time.Date(2026, 11, 30, 14, 30, 0, 0, time.UTC),
	} {
		e := eng()
		e.Zone = func(context.Context) *time.Location { return office }
		_, fx := begin(t, e, p, map[string]any{"until": until})
		if len(fx.NewTimers) != 1 || !fx.NewTimers[0].DueAt.Equal(want) {
			t.Errorf("%s: %+v, want %s", until, fx.NewTimers, want)
		}
	}
	if CheckTimer("timeDate:2026-11-30") != nil || CheckTimer("timeDate:next week") == nil {
		t.Error("the check before publishing sees it differently")
	}
}
