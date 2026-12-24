package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// gen draws a flow of blocks, each with one way in and one way out.
type gen struct {
	r      *rand.Rand
	n      int
	joins  string // suffix of join ids
	loops  []string
	blocks []string // equal in/out
	loose  map[string]bool
	hs     string
	feat   map[string]bool
}

func (g *gen) id(s string) string   { g.n++; return fmt.Sprintf("%s%d", s, g.n) }
func (g *gen) f(a, b string) string { return flow(g.id("f"), a, b) }
func (g *gen) c(a, b string) string { // a condition by chance
	g.n++
	return cflow(fmt.Sprintf("f%d", g.n), a, b, fmt.Sprintf("(rnd + %d) %% 3 == 0", g.n%7))
}
func (g *gen) on(s string) bool { return g.feat[s] }

// block gives xml, first node, last node. ends: may a way end inside.
func (g *gen) block(d int, strict bool) (string, string, string) {
	in, out := g.id("in"), g.id("out")
	x, a, b := g.body(d, strict)
	if !strict {
		g.loose[in] = true
	}
	g.blocks = append(g.blocks, in+" "+out)
	return x + `<serviceTask id="` + in + `"/><serviceTask id="` + out + `"/>` + g.f(in, a) + g.f(b, out), in, out
}

func (g *gen) body(d int, strict bool) (string, string, string) {
	k := g.r.Intn(12)
	if g.on("more") {
		k = g.r.Intn(17)
	}
	if g.on("talk") && g.r.Intn(2) == 0 {
		k = 17 + g.r.Intn(9)
	}
	if d == 0 {
		k = g.r.Intn(2)
	}
	switch k {
	case 0:
		u := g.id("u")
		return `<userTask id="` + u + `"/>`, u, u
	case 1:
		if g.r.Intn(2) == 0 {
			u := g.id("u")
			return `<userTask id="` + u + `"/>`, u, u
		}
		u := g.id("p")
		return `<serviceTask id="k` + u + `"/>`, "k" + u, "k" + u
	case 2:
		x1, a1, b1 := g.block(d-1, strict)
		x2, a2, b2 := g.block(d-1, strict)
		return x1 + x2 + g.f(b1, a2), a1, b2
	case 3, 4, 5: // splits
		typ := []string{"exclusiveGateway", "parallelGateway", "inclusiveGateway"}[k-3]
		s, j := g.id("split"), g.id("join")+g.joins
		n := 2 + g.r.Intn(2)
		var xs, fl string
		def := ""
		for i := 0; i < n; i++ {
			var a, b string
			if k != 3 && g.r.Intn(6) == 0 && g.on("empty") {
				a, b = j, ""
			} else {
				var x string
				x, a, b = g.block(d-1, strict)
				xs += x
			}
			switch {
			case k == 4:
				fl += g.f(s, a)
			case i == 0:
				def = g.id("f")
				fl += flow(def, s, a)
			default:
				fl += g.c(s, a)
			}
			if b != "" {
				fl += g.f(b, j)
			}
		}
		if def != "" {
			def = ` default="` + def + `"`
		}
		return xs + `<` + typ + ` id="` + s + `"` + def + `/><` + typ + ` id="` + j + `"/>` + fl, s, j
	case 6: // loop
		m, e, l := g.id("merge"), g.id("again"), g.id("loop")
		x, a, b := g.block(d-1, strict)
		uu := g.id("u")
		x += `<userTask id="` + uu + `"/>` + g.f(b, uu)
		b = uu
		typ := "exclusiveGateway"
		if g.on("incmerge") && g.r.Intn(2) == 0 {
			typ = "inclusiveGateway"
			m += g.joins
		}
		g.loops = append(g.loops, l)
		df := g.id("f")
		return x + `<` + typ + ` id="` + m + `"/><exclusiveGateway id="` + e + `" default="` + df + `"/><serviceTask id="` + l + `"/>` +
			g.f(m, a) + g.f(b, e) + flow(df, e, l) + cflow(g.id("f"), e, m, "rnd % 3 == 0 and budget > 0"), m, l
	case 7, 8: // part, several times
		s, st, en := g.id("sub"), g.id("s"), g.id("e")
		mi := ""
		if k == 8 {
			mi = fmt.Sprintf(`<multiInstanceLoopCharacteristics isSequential="%v"><loopCardinality>%d</loopCardinality></multiInstanceLoopCharacteristics>`, g.r.Intn(2) == 0, g.r.Intn(4))
		}
		x, a, b := g.block(d-1, strict)
		return `<subProcess id="` + s + `">` + mi + `<startEvent id="` + st + `"/><endEvent id="` + en + `"/>` + x + g.f(st, a) + g.f(b, en) + `</subProcess>`, s, s
	case 9: // deadline
		u, b, m := g.id("u"), g.id("late"), g.id("merge")
		w9 := len(g.blocks)
		x, a, z := g.block(d-1, strict)
		act, end := "true", ""
		to := m
		if g.r.Intn(2) == 0 {
			g.aside(w9, x)
			act = "false"
			to = g.id("stop")
			end = `<endEvent id="` + to + `"/>`
		}
		return `<userTask id="` + u + `"/><exclusiveGateway id="` + m + `"/>` + end + x + `<boundaryEvent id="` + b + `" attachedToRef="` + u + `" cancelActivity="` + act + `"><timerEventDefinition><timeDuration>P1D</timeDuration></timerEventDefinition></boundaryEvent>` +
			g.f(u, m) + g.f(b, a) + g.f(z, to), u, m
	case 10: // conditions on a step
		u, j := g.id("u"), g.id("join")+g.joins
		x1, a1, b1 := g.block(d-1, strict)
		x2, a2, b2 := g.block(d-1, strict)
		df := g.id("f")
		return x1 + x2 + `<userTask id="` + u + `" default="` + df + `"/><inclusiveGateway id="` + j + `"/>` + flow(df, u, a1) + g.c(u, a2) + g.f(b1, j) + g.f(b2, j) +
			func() string { x3, a3, b3 := g.block(d-1, strict); return x3 + g.c(u, a3) + g.f(b3, j) }(), u, j
	case 12: // a call that may fail, go wrong or answer
		b, a := g.id("b"), g.id("err")
		x, p1, z := g.block(d-1, strict)
		m := g.id("merge")
		mi := ""
		if g.r.Intn(2) == 0 {
			mi = fmt.Sprintf(`<multiInstanceLoopCharacteristics isSequential="%v"><loopCardinality>%d</loopCardinality></multiInstanceLoopCharacteristics>`, g.r.Intn(2) == 0, g.r.Intn(4))
		}
		return x + `<serviceTask id="` + b + `" cm:url="http://x">` + mi + `</serviceTask><exclusiveGateway id="` + m + `"/><boundaryEvent id="` + a + `" attachedToRef="` + b + `"><errorEventDefinition/></boundaryEvent>` + g.f(b, m) + g.f(a, p1) + g.f(z, m), b, m
	case 13, 14, 15: // a part that may be ended from inside by error, escalation or terminate
		s, st, en := g.id("sub"), g.id("s"), g.id("e")
		mi := ""
		if g.r.Intn(2) == 0 {
			mi = fmt.Sprintf(`<multiInstanceLoopCharacteristics isSequential="%v"><loopCardinality>%d</loopCardinality></multiInstanceLoopCharacteristics>`, g.r.Intn(2) == 0, g.r.Intn(4))
		}
		sp, th, gw, df := g.id("split"), g.id("th"), g.id("g"), g.id("f")
		was := len(g.blocks)
		x, a, b := g.block(d-1, strict)
		y, a2, b2 := g.block(d-1, strict)
		for _, q := range g.blocks[was:] {
			in, _, _ := strings.Cut(q, " ")
			g.loose[in] = true
		}
		w9 := len(g.blocks)
		h, a3, b3 := g.block(d-1, strict)
		m, bd := g.id("merge"), g.id("bd")
		out := map[int]string{13: `<endEvent id="` + th + `"><errorEventDefinition errorRef="X"/></endEvent>`, 14: `<endEvent id="` + th + `"><escalationEventDefinition escalationRef="X"/></endEvent>`, 15: `<endEvent id="` + th + `"><terminateEventDefinition/></endEvent>`}[k]
		ev := map[int]string{13: `<errorEventDefinition errorRef="X"/>`, 14: `<escalationEventDefinition escalationRef="X"/>`}[k]
		act, to, end := "true", m, ""
		if k == 14 && g.r.Intn(2) == 0 {
			g.aside(w9, h)
			act = "false"
			to = g.id("stop")
			end = `<endEvent id="` + to + `"/>`
		}
		o := `<subProcess id="` + s + `">` + mi + `<startEvent id="` + st + `"/><endEvent id="` + en + `"/><parallelGateway id="` + sp + `"/><exclusiveGateway id="` + gw + `" default="` + df + `"/>` + out + x + y +
			g.f(st, sp) + g.f(sp, a) + g.f(sp, a2) + g.f(b, en) + g.f(b2, gw) + flow(df, gw, en) + g.c(gw, th) + `</subProcess><exclusiveGateway id="` + m + `"/>` + g.f(s, m)
		if ev != "" {
			o += end + h + `<boundaryEvent id="` + bd + `" attachedToRef="` + s + `" cancelActivity="` + act + `">` + ev + `</boundaryEvent>` + g.f(bd, a3) + g.f(b3, to)
		}
		return o, s, m
	case 16: // an inclusive split a way of which may end elsewhere
		s, j, en, gw, df, d0 := g.id("split"), g.id("join")+g.joins, g.id("stop"), g.id("g"), g.id("f"), g.id("f")
		x, a, b := g.block(d-1, strict)
		y, a2, b2 := g.block(d-1, strict)
		return x + y + `<inclusiveGateway id="` + s + `" default="` + d0 + `"/><inclusiveGateway id="` + j + `"/><endEvent id="` + en + `"/><exclusiveGateway id="` + gw + `" default="` + df + `"/>` +
			flow(d0, s, a) + g.f(b, j) + cflow(g.id("f"), s, a2, "true") + cflow(g.id("f"), s, a, "true") + g.f(b2, gw) + flow(df, gw, j) + g.c(gw, en), s, j
	case 17, 18, 19, 20, 21, 22, 23, 24, 25:
		return g.talk(k, d, strict)
	default: // link
		l := g.id("L")
		x1, a1, b1 := g.block(d-1, strict)
		return x1 + `<intermediateThrowEvent id="out` + l + `x"><linkEventDefinition name="` + l + `"/></intermediateThrowEvent><intermediateCatchEvent id="c` + l + `"><linkEventDefinition name="` + l + `"/></intermediateCatchEvent><serviceTask id="t` + l + `"/>` +
			g.f(b1, "out"+l+"x") + g.f("c"+l, "t"+l), a1, "t" + l
	}
}

// aside: what a deadline that does not interrupt leads to may run twice at once.
func (g *gen) aside(from int, x string) {
	g.hs += x
	for _, q := range g.blocks[from:] {
		in, _, _ := strings.Cut(q, " ")
		g.loose[in] = true
	}
}

func build(seed int64, joins string, feat map[string]bool) (string, *gen) {
	g := &gen{r: rand.New(rand.NewSource(seed)), joins: joins, loose: map[string]bool{}, feat: feat}
	x, a, b := g.block(3, true)
	return `<startEvent id="s"/><endEvent id="e"/>` + x + g.f("s", a) + g.f(b, "e"), g
}

func runOne(seed int64, feat map[string]bool, migrate bool) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint("panic ", r)
		}
	}()
	body, g := build(seed, "", feat)
	ps, err := bpmn.ParseString(hdr + body + ftr)
	if err != nil {
		return err.Error()
	}
	p := ps[0]
	r := rand.New(rand.NewSource(seed * 31))
	e, ctx := eng(), context.Background()
	timers := map[string][]Timer{}
	budget := 4
	work := map[string]int{}
	z := &watch{open: map[string]int{}}
	see := func(in *Instance, fx *Effects) string {
		for _, i := range fx.Incidents {
			if i.Message == "down" {
				continue
			}
			return "incident at " + i.Node + ": " + i.Message
		}
		if m := z.see(in, fx); m != "" {
			return m
		}
		for _, k := range fx.CancelTimers {
			delete(timers, k)
		}
		for _, tm := range fx.NewTimers {
			timers[tm.TokenID] = append(timers[tm.TokenID], tm)
		}
		for _, w := range fx.NewWork {
			work[w.TokenID+w.Node]++
		}
		live := map[string]bool{}
		for _, t := range in.Tokens {
			if t.Came != 0 || t.Done || t.Key != "" {
				return "marks left on " + t.Node
			}
			if t.Wait == WaitUser {
				if work[t.ID+t.Node] == 0 {
					return "no work for " + t.Node
				}
				k := t.Scope + "/" + t.Node
				if live[k] && !strings.Contains(g.hs, `"`+t.Node+`"`) {
					return "asked twice at once " + t.Node
				}
				live[k] = true
			}
		}
		return ""
	}
	in, fx, err := e.Start(ctx, p, "i", "v", "", map[string]any{"rnd": r.Intn(100), "budget": budget})
	if err != nil {
		return err.Error()
	}
	if m := see(in, fx); m != "" {
		return m
	}
	for step := 0; in.Status == Running; step++ {
		if step > 3000 {
			return "no end"
		}
		bs, _ := json.Marshal(in)
		in = &Instance{}
		json.Unmarshal(bs, in)
		if migrate && r.Intn(4) == 0 {
			suf := map[string]string{"": "z", "z": ""}[g.joins]
			b2, g2 := build(seed, suf, feat)
			ps, err := bpmn.ParseString(hdr + b2 + ftr)
			if err != nil {
				return err.Error()
			}
			to := map[string]string{}
			for _, t := range in.Tokens {
				if ps[0].Nodes[t.Node] == nil {
					if suf == "" {
						to[t.ID] = strings.TrimSuffix(t.Node, "z")
					} else {
						to[t.ID] = t.Node + "z"
					}
				}
			}
			was := p
			p, g = ps[0], g2
			fx, err := e.MoveTokens(ctx, was, p, in, to, "op")
			if err != nil {
				return err.Error()
			}
			if m := see(in, fx); m != "" {
				return "after migration: " + m
			}
			continue
		}
		var us []*Token
		for _, t := range in.Tokens {
			if t.Wait == WaitUser || t.Wait == WaitJob || t.Wait == WaitIncident || t.Wait == WaitCall || t.Wait == WaitMessage || t.Wait == WaitEventGW {
				us = append(us, t)
			}
		}
		if len(us) == 0 {
			var w []string
			for _, t := range in.Tokens {
				w = append(w, t.Node+":"+string(t.Wait))
			}
			return "hangs " + strings.Join(w, " ")
		}
		t := us[r.Intn(len(us))]
		in.Vars["rnd"], in.Vars["budget"] = r.Intn(100), budget
		if feat["talk"] && r.Intn(12) == 0 { // somebody sends a message a part may listen to
			var ns []string
			for _, x := range in.Tokens {
				for _, b := range p.Boundaries(x.Node) {
					if b.Event == bpmn.EvMessage {
						ns = append(ns, b.MessageRef)
					}
				}
			}
			if len(ns) > 0 {
				fx, _, err = e.Message(ctx, p, in, ns[r.Intn(len(ns))], map[string]any{"rnd": r.Intn(100)})
				if err != nil {
					return err.Error()
				}
				if m := see(in, fx); m != "" {
					return m
				}
				continue
			}
		}
		if t.Wait == WaitCall {
			switch r.Intn(4) {
			case 0:
				fx, err = e.ChildStopped(ctx, p, in, t.ID, "Y", fmt.Errorf("down"))
			case 1:
				fx, err = e.ChildStopped(ctx, p, in, t.ID, "", fmt.Errorf("down"))
			default:
				fx, err = e.ChildCompleted(ctx, p, in, t.ID, map[string]any{})
			}
		} else if t.Wait == WaitMessage {
			fx, _, err = e.Message(ctx, p, in, t.Message, map[string]any{"rnd": r.Intn(100)})
		} else if t.Wait == WaitEventGW {
			if tms := timers[t.ID]; len(tms) > 0 && r.Intn(2) == 0 {
				fx, err = e.FireTimer(ctx, p, in, tms[0])
			} else {
				var n int
				for _, fid := range p.Nodes[t.Node].Outgoing {
					if x := p.Nodes[p.Flows[fid].Target]; x.Event == bpmn.EvMessage {
						fx, n, err = e.Message(ctx, p, in, x.MessageRef, nil)
						break
					}
				}
				if n != 1 {
					return "event gateway not reached"
				}
			}
		} else if t.Wait == WaitIncident {
			fx, err = e.Retry(ctx, p, in, t.ID, "op")
		} else if t.Wait == WaitJob && r.Intn(2) == 0 {
			var bad error = fmt.Errorf("down")
			if r.Intn(2) == 0 {
				bad = &BPMNError{Code: "Y"}
			}
			fx, err = e.FailJob(ctx, p, in, t.ID, bad)
		} else if t.Wait == WaitJob {
			fx, err = e.CompleteJob(ctx, p, in, t.ID, nil)
		} else if tms := timers[t.ID]; len(tms) > 0 && r.Intn(2) == 0 {
			timers[t.ID] = tms[1:]
			in.Vars["rnd"] = r.Intn(100)
			fx, err = e.FireTimer(ctx, p, in, tms[0])
		} else {
			if budget > 0 {
				budget--
			}
			fx, err = e.CompleteTask(ctx, p, in, t.ID, "u", map[string]any{"rnd": r.Intn(100), "budget": budget})
		}
		if err != nil {
			return err.Error()
		}
		if m := see(in, fx); m != "" {
			return m
		}
	}
	cnt := map[string]int{}
	for _, h := range in.History {
		if h.Event == "enter" {
			cnt[h.Node]++
		}
	}
	for _, b := range g.blocks {
		a, z, _ := strings.Cut(b, " ")
		if cnt[a] != cnt[z] && !g.loose[a] || cnt[a] < cnt[z] {
			return fmt.Sprintf("block %s begun %d, ended %d", b, cnt[a], cnt[z])
		}
	}
	if in.Status != Completed {
		return string(in.Status) + in.Error
	}
	return ""
}
