package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

type watch struct{ open map[string]int }

// see: work, tokens and parts belong together.
func (z *watch) see(in *Instance, fx *Effects) string {
	for _, k := range fx.CancelWork {
		delete(z.open, k)
	}
	for _, w := range fx.NewWork {
		z.open[w.TokenID]++
	}
	ids := map[string]*Token{}
	for _, t := range in.Tokens {
		if ids[t.ID] != nil {
			return "two tokens " + t.ID
		}
		ids[t.ID] = t
	}
	for _, t := range in.Tokens {
		if t.Wait == WaitNone {
			return "a token waits for nothing at " + t.Node
		}
		if t.Scope != "" && ids[t.Scope] == nil {
			return "part is gone around " + t.Node
		}
		if t.Wait == WaitUser && z.open[t.ID] != 1 {
			return fmt.Sprintf("%s has %d works", t.Node, z.open[t.ID])
		}
	}
	for k := range z.open {
		if ids[k] == nil || ids[k].Wait != WaitUser {
			return "work of a token that is gone " + k
		}
	}
	return ""
}

func (g *gen) mi() string {
	if g.r.Intn(2) == 0 {
		return ""
	}
	return fmt.Sprintf(`<multiInstanceLoopCharacteristics isSequential="%v"><loopCardinality>%d</loopCardinality></multiInstanceLoopCharacteristics>`, g.r.Intn(2) == 0, g.r.Intn(4))
}

func (g *gen) loosen(was int) {
	for _, q := range g.blocks[was:] {
		in := q[:len(q)]
		for i := range q {
			if q[i] == ' ' {
				in = q[:i]
				break
			}
		}
		g.loose[in] = true
	}
}

func sg(n string) string { return `<signalEventDefinition signalRef="` + n + `"/>` }
func ms(n string) string { return `<messageEventDefinition messageRef="` + n + `"/>` }

func (g *gen) talk(k, d int, strict bool) (string, string, string) {
	switch k {
	case 17: // wait for a message
		c := g.id("msg")
		if g.r.Intn(2) == 0 {
			return `<receiveTask id="` + c + `" cm:message="` + c + `">` + g.mi() + `</receiveTask>`, c, c
		}
		return `<intermediateCatchEvent id="` + c + `">` + ms(c) + `</intermediateCatchEvent>`, c, c
	case 18: // message or time
		w, a, b, m := g.id("evg"), g.id("ca"), g.id("cb"), g.id("merge")
		x, a1, z1 := g.block(d-1, strict)
		return x + `<eventBasedGateway id="` + w + `"/><exclusiveGateway id="` + m + `"/><intermediateCatchEvent id="` + a + `">` + ms(a) + `</intermediateCatchEvent><intermediateCatchEvent id="` + b + `"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></intermediateCatchEvent>` +
			g.f(w, a) + g.f(w, b) + g.f(a, a1) + g.f(z1, m) + g.f(b, m), w, m
	case 19: // a sub-case
		c, b, m := g.id("call"), g.id("cerr"), g.id("merge")
		x, a1, z1 := g.block(d-1, strict)
		return x + `<callActivity id="` + c + `" calledElement="k">` + g.mi() + `</callActivity><exclusiveGateway id="` + m + `"/><boundaryEvent id="` + b + `" attachedToRef="` + c + `"><errorEventDefinition/></boundaryEvent>` +
			g.f(c, m) + g.f(b, a1) + g.f(z1, m), c, m
	case 20, 21: // one way sends a signal, the part beside it listens on its edge
		sp, j, s, st, en, b, m, th, sn := g.id("split"), g.id("join")+g.joins, g.id("sub"), g.id("s"), g.id("e"), g.id("sb"), g.id("merge"), g.id("th"), g.id("S")
		x1, a1, z1 := g.block(d-1, strict)
		x2, a2, z2 := g.block(d-1, strict)
		was := len(g.blocks)
		x3, a3, z3 := g.block(d-1, strict)
		if k == 20 {
			g.loosen(was)
		}
		was = len(g.blocks)
		x4, a4, z4 := g.block(d-1, strict)
		act, to, end := "true", m, ""
		if k == 21 {
			g.aside(was, x4)
			act, to = "false", g.id("stop")
			end = `<endEvent id="` + to + `"/>`
		}
		g.follow(th, a2, strict)
		typ := []string{"parallelGateway", "inclusiveGateway"}[g.r.Intn(2)]
		return x1 + x2 + x4 + end + `<parallelGateway id="` + sp + `"/><` + typ + ` id="` + j + `"/><exclusiveGateway id="` + m + `"/><intermediateThrowEvent id="` + th + `">` + sg(sn) + `</intermediateThrowEvent>` +
			`<subProcess id="` + s + `">` + g.mi() + `<startEvent id="` + st + `"/><endEvent id="` + en + `"/>` + x3 + g.f(st, a3) + g.f(z3, en) + `</subProcess><boundaryEvent id="` + b + `" attachedToRef="` + s + `" cancelActivity="` + act + `">` + sg(sn) + `</boundaryEvent>` +
			g.f(sp, a1) + g.f(z1, th) + g.f(th, a2) + g.f(z2, j) + g.f(sp, s) + g.f(s, m) + g.f(b, a4) + g.f(z4, to) + g.f(m, j), sp, j
	case 22, 23: // a part that ends itself by a signal; its other ways are over (22), a message from outside does the same (23)
		s, st, en, sp, th, b, m, sn := g.id("sub"), g.id("s"), g.id("e"), g.id("split"), g.id("th"), g.id("sb"), g.id("merge"), g.id("S")
		was := len(g.blocks)
		x, a, z := g.block(d-1, strict)
		y, a2, z2 := g.block(d-1, strict)
		g.loosen(was)
		h, a3, z3 := g.block(d-1, strict)
		throw, ev := `<endEvent id="`+th+`">`+sg(sn)+`</endEvent>`, sg(sn)
		if k == 23 {
			throw, ev = `<endEvent id="`+th+`"/>`, ms(sn)
		} else if g.r.Intn(2) == 0 {
			throw = `<intermediateThrowEvent id="` + th + `">` + sg(sn) + `</intermediateThrowEvent>` + g.f(th, en)
		}
		return `<subProcess id="` + s + `">` + g.mi() + `<startEvent id="` + st + `"/><endEvent id="` + en + `"/><parallelGateway id="` + sp + `"/>` + throw + x + y + g.f(st, sp) + g.f(sp, a) + g.f(sp, a2) + g.f(z, en) + g.f(z2, th) +
			`</subProcess><exclusiveGateway id="` + m + `"/>` + h + `<boundaryEvent id="` + b + `" attachedToRef="` + s + `">` + ev + `</boundaryEvent>` + g.f(s, m) + g.f(b, a3) + g.f(z3, m), s, m
	case 24: // a wait for what the way beside it writes
		sp, j, w, c := g.id("split"), g.id("join")+g.joins, g.id("w"), g.id("cond")
		x, a, z := g.block(d-1, strict)
		y, a2, z2 := g.block(d-1, strict)
		typ := []string{"parallelGateway", "inclusiveGateway"}[g.r.Intn(2)]
		return x + y + `<parallelGateway id="` + sp + `"/><` + typ + ` id="` + j + `"/><scriptTask id="` + w + `"><script>v` + c + ` = true</script></scriptTask><intermediateCatchEvent id="` + c + `"><conditionalEventDefinition><condition>v` + c + ` == true</condition></conditionalEventDefinition></intermediateCatchEvent>` +
			g.f(sp, a) + g.f(z, w) + g.f(w, j) + g.f(sp, c) + g.f(c, a2) + g.f(z2, j), sp, j
	default: // ways of a part beside each other: one stops the last other, whose edge leads nowhere
		s, st, en, sp, th, b, u, sn := g.id("sub"), g.id("s"), g.id("e"), g.id("split"), g.id("th"), g.id("sb"), g.id("u"), g.id("S")
		x, a, z := g.block(d-1, strict)
		y, a2, z2 := g.block(d-1, strict)
		g.follow(th, a2, strict)
		return `<subProcess id="` + s + `">` + g.mi() + `<startEvent id="` + st + `"/><endEvent id="` + en + `"/><parallelGateway id="` + sp + `"/><userTask id="` + u + `"/><boundaryEvent id="` + b + `" attachedToRef="` + u + `">` + sg(sn) + `</boundaryEvent><intermediateThrowEvent id="` + th + `">` + sg(sn) + `</intermediateThrowEvent>` + x + y +
			g.f(st, sp) + g.f(sp, u) + g.f(u, en) + g.f(sp, a) + g.f(z, th) + g.f(th, a2) + g.f(z2, en) + `</subProcess>`, s, s
	}
}

// follow: who sent a signal goes on.
func (g *gen) follow(th, next string, strict bool) {
	if !strict {
		g.loose[th] = true
	}
	g.blocks = append(g.blocks, th+" "+next)
}

// A supervisor moves things about while people work: whatever comes of it,
// nothing breaks, nobody waits for ever untold.
func movedAbout(seed int64, feat map[string]bool, together bool) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint("panic ", r)
		}
	}()
	body, _ := build(seed, "", feat)
	ps, err := bpmn.ParseString(hdr + body + ftr)
	if err != nil {
		return err.Error()
	}
	p, r, e, ctx := ps[0], rand.New(rand.NewSource(seed*7)), eng(), context.Background()
	var users []string
	for i := 1; i < 400; i++ {
		for _, k := range []string{"u", "join", "msg", "sub", "call", "evg", "again", "merge"} {
			if id := fmt.Sprint(k, i); p.Nodes[id] != nil {
				users = append(users, id)
			}
		}
	}
	z := &watch{open: map[string]int{}}
	timers := map[string][]Timer{}
	see := func(in *Instance, fx *Effects) string {
		for _, k := range fx.CancelTimers {
			delete(timers, k)
		}
		for _, tm := range fx.NewTimers {
			timers[tm.TokenID] = append(timers[tm.TokenID], tm)
		}
		return z.see(in, fx)
	}
	budget, moves := 4, 6
	in, fx, err := e.Start(ctx, p, "i", "v", "", map[string]any{"rnd": r.Intn(100), "budget": budget})
	if err != nil {
		return err.Error()
	}
	for step := 0; ; step++ {
		if m := see(in, fx); m != "" {
			return m
		}
		if in.Status != Running {
			return ""
		}
		if step > 3000 {
			return "no end"
		}
		bs, _ := json.Marshal(in)
		in = &Instance{}
		json.Unmarshal(bs, in)
		in.Vars["rnd"], in.Vars["budget"] = r.Intn(100), budget
		if len(users) > 0 && moves > 0 && r.Intn(4) == 0 {
			moves--
			if together {
				to := map[string]string{}
				for _, t := range in.Tokens {
					if r.Intn(2) == 0 {
						to[t.ID] = users[r.Intn(len(users))]
					}
				}
				fx, err = e.MoveTokens(ctx, p, p, in, to, "op")
			} else {
				fx, err = e.MoveToken(ctx, p, in, in.Tokens[r.Intn(len(in.Tokens))].ID, users[r.Intn(len(users))], "op")
			}
			if _, ok := err.(*PartError); ok {
				fx, err = &Effects{}, nil
			}
			if err != nil {
				return err.Error()
			}
			continue
		}
		if budget > 0 {
			budget--
		}
		var us []*Token
		stuck := false
		for _, t := range in.Tokens {
			switch t.Wait {
			case WaitUser, WaitJob, WaitCall, WaitMessage, WaitEventGW:
				us = append(us, t)
			case WaitIncident:
				stuck = true
			}
		}
		if len(us) == 0 {
			if stuck { // somebody was told
				return ""
			}
			for _, t := range in.Tokens {
				if t.Wait == WaitCondition {
					return ""
				}
			}
			return "hangs " + fmt.Sprint(toks(in))
		}
		t := us[r.Intn(len(us))]
		if tms := timers[t.ID]; len(tms) > 0 && (t.Wait == WaitEventGW || r.Intn(3) == 0) {
			timers[t.ID] = tms[1:]
			fx, err = e.FireTimer(ctx, p, in, tms[0])
			if err != nil {
				return err.Error()
			}
			continue
		}
		switch t.Wait {
		case WaitUser:
			fx, err = e.CompleteTask(ctx, p, in, t.ID, "u", nil)
		case WaitJob:
			fx, err = e.CompleteJob(ctx, p, in, t.ID, nil)
		case WaitCall:
			fx, err = e.ChildCompleted(ctx, p, in, t.ID, nil)
		case WaitMessage:
			fx, _, err = e.Message(ctx, p, in, t.Message, nil)
		default:
			fx = &Effects{}
		}
		if err != nil {
			return err.Error()
		}
	}
}

func manyFlows(t *testing.T, kinds []string, one func(seed int64, feat map[string]bool) string) {
	n := 300
	if x, err := strconv.Atoi(os.Getenv("RANDOM_FLOWS")); err == nil {
		n = x
	}
	for _, kind := range kinds {
		feat := map[string]bool{}
		for _, f := range strings.Split(kind, ",") {
			feat[f] = true
		}
		bad := 0
		for seed := int64(1); seed <= int64(n) && bad < 5; seed++ {
			if m := one(seed, feat); m != "" {
				bad++
				t.Errorf("[%s] flow %d: %s", kind, seed, m)
			}
		}
	}
}

// Flows of every kind made at random, with people answering in any order:
// each ends, nothing is asked twice, and what began has ended. RANDOM_FLOWS
// says how many of each kind to try.
func TestRandomFlows(t *testing.T) {
	manyFlows(t, []string{"", "more,empty", "more,empty,migrate", "talk", "talk,more,empty", "talk,more,empty,migrate", "talk,more,incmerge", "talk,more,incmerge,migrate"}, func(seed int64, feat map[string]bool) string {
		return runOne(seed, feat, feat["migrate"])
	})
}

// A supervisor moves things about while people work: whatever comes of it,
// nothing breaks, and nobody waits for ever untold.
func TestRandomMoves(t *testing.T) {
	for _, together := range []bool{false, true} {
		manyFlows(t, []string{"talk,more,empty", "talk,more,incmerge"}, func(seed int64, feat map[string]bool) string { return movedAbout(seed, feat, together) })
	}
}
