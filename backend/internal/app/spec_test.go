package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/starters"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type jmap = map[string]any

const specAskForm = `[{"key":"name","label":"Full name","type":"text","required":true,"minLen":3,"maxLen":40},
 {"key":"kind","label":"Kind","type":"select","required":true,"help":"What it is about","options":[{"value":"new","label":"New one"},{"value":"old","label":"Renewal"}]},
 {"key":"oldno","label":"Old number","type":"text","required":true,"pattern":"[0-9]{5}","visibleIf":"kind == \"old\""},
 {"key":"sum","label":"Amount","type":"money","required":true,"min":10,"max":500,"unit":"baht"},
 {"key":"day","label":"Day","type":"date","required":true},
 {"key":"agree","label":"Agree","type":"checkbox"},
 {"key":"proof","label":"Proof","type":"file"},
 {"key":"items","label":"Items","type":"table","required":true,"columns":[{"key":"what","label":"What","type":"text","required":true},{"key":"n","label":"How many","type":"number","min":1}]},
 {"key":"twice","label":"Twice","type":"number","calc":"sum * 2"},
 {"key":"inside","label":"Inside word","type":"text","required":true,"hiddenFor":["applicant"]}]`

// specKit is one app with one case type: an application a system sends, and a
// decision of an officer; then the flow waits for a message.
func specKit(t *testing.T) (*kit, app.Actor, func(name string)) {
	k := newKit(t, map[string][]string{"amy": {"clerk"}})
	k.form("ask", specAskForm)
	k.form("say", `[{"key":"ok","label":"Good","type":"checkbox"},{"key":"secret_note","label":"Secret note","type":"text"}]`)
	xml := flow(`<userTask id="apply" name="Apply" cm:role="applicant" cm:form="ask"/>`, `<userTask id="judge" name="Judge" cm:role="officer" cm:form="say" cm:outcome="ok"/>`,
		`<receiveTask id="hold" name="Payment arrived"/>`)
	v := k.publish("permit", xml, nil)
	c := store.AppContent{Name: store.Text{Th: "Permits"}, Roles: []store.AppRole{{Key: "applicant", Name: store.Text{Th: "Applicant"}, Roles: []string{"x1"}}, {Key: "officer", Name: store.Text{Th: "Officer"}, Roles: []string{"x2"}}},
		Parts: []store.AppPart{{Process: "permit", VersionID: v.ID, Rules: []store.AppPartRule{{Role: "applicant", Create: true, See: "all"}, {Role: "officer", See: "all"}}}},
		Menu:  []store.AppMenu{{Key: "w", Label: store.Text{Th: "Work"}, Kind: "work"}}, Notice: &store.AppNotice{Body: store.Text{Th: "Notice"}}}
	a, err := k.s.CreateApp(k.ctx, designer, "permits", store.Text{Th: "Permits"})
	k.ok(err)
	a, err = k.s.SaveApp(k.ctx, designer, "permits", app.AppEdit{Rev: a.Rev, Draft: &c, Access: &store.AppAccess{Roles: []string{"x1", "x2"}}})
	k.ok(err)
	r := &appRun{wm: &wm{s: k.s, ctx: k.ctx}, t: t}
	r.release("permits")
	// again publishes the case type and the app with the forms as they are now
	again := func(form string) {
		k.form("ask", form)
		v := k.publish("permit", xml, nil)
		a, err := k.s.S.GetApp(k.ctx, "permits")
		k.ok(err)
		d := a.Draft
		d.Parts[0].VersionID = v.ID
		_, err = k.s.SaveApp(k.ctx, designer, "permits", app.AppEdit{Rev: a.Rev, Draft: &d})
		k.ok(err)
	}
	sa, err := k.s.AddServiceAccount(k.ctx, sysAdmin, "permits", app.ServiceAccount{Name: "Portal", Roles: []string{"applicant"}}, 10)
	k.ok(err)
	sys, _, err := k.s.VerifyService(k.ctx, sa.Secret)
	k.ok(err)
	return k, sys, again
}

func (k *kit) spec(ctx context.Context, by app.Actor, key string, ask app.SpecAsk) jmap {
	k.t.Helper()
	d, err := k.s.AppSpecFor(ctx, by, key, ask)
	k.ok(err)
	b, err := json.Marshal(d)
	k.ok(err)
	var out jmap
	k.ok(json.Unmarshal(b, &out))
	return out
}

func dig(v any, path ...string) any {
	for _, p := range path {
		m, _ := v.(jmap)
		v = m[p]
	}
	return v
}

func schema(d jmap, name string) jmap { m, _ := dig(d, "components", "schemas", name).(jmap); return m }

func props(s jmap) jmap { m, _ := s["properties"].(jmap); return m }

func needs(s jmap) []string {
	var out []string
	l, _ := s["required"].([]any)
	for _, x := range l {
		out = append(out, x.(string))
	}
	slices.Sort(out)
	return out
}

// specFaults is a small check of the structure of an OpenAPI 3.1 document.
func specFaults(d jmap) (bad []string) {
	fault := func(at, f string, a ...any) { bad = append(bad, at+": "+fmt.Sprintf(f, a...)) }
	if !strings.HasPrefix(fmt.Sprint(d["openapi"]), "3.1.") || dig(d, "info", "title") == nil || dig(d, "info", "version") == nil {
		fault("document", "no openapi, title or version")
	}
	types := []string{"string", "number", "integer", "boolean", "array", "object", "null"}
	var walk func(where string, v any)
	walk = func(where string, v any) {
		switch x := v.(type) {
		case []any:
			for i, y := range x {
				walk(fmt.Sprint(where, "/", i), y)
			}
		case jmap:
			if r, ok := x["$ref"].(string); ok {
				if dig(d, strings.Split(strings.TrimPrefix(r, "#/"), "/")...) == nil {
					fault(where, "%s leads nowhere", r)
				}
			}
			if t, ok := x["type"].(string); ok && !strings.HasSuffix(where, "/properties") && !strings.Contains(where, "securitySchemes") && !strings.Contains(where, "/value") && !slices.Contains(types, t) {
				fault(where, "type %q", t)
			}
			if p, ok := x["properties"].(jmap); ok && !strings.HasSuffix(where, "/properties") {
				for _, n := range needs(x) {
					if p[n] == nil {
						fault(where, "%s is required and not described", n)
					}
				}
			}
			for k, y := range x {
				walk(where+"/"+k, y)
			}
		}
	}
	walk("", d)
	ids := map[string]bool{}
	for _, part := range []string{"paths", "webhooks"} {
		ps, _ := d[part].(jmap)
		for path, item := range ps {
			for m, o := range item.(jmap) {
				if m == "parameters" {
					continue
				}
				op, where := o.(jmap), m+" "+path
				id, _ := op["operationId"].(string)
				if id == "" || ids[id] {
					fault(where, "operationId %q is missing or twice", id)
				}
				ids[id] = true
				rs, _ := op["responses"].(jmap)
				if len(rs) == 0 || op["summary"] == nil {
					fault(where, "no summary or answers")
				}
				for c, r := range rs {
					if dig(r, "description") == nil && dig(r, "$ref") == nil {
						fault(where, "answer %s without words", c)
					}
				}
				have, _ := json.Marshal([]any{item.(jmap)["parameters"], op["parameters"]})
				for _, seg := range strings.Split(path, "/") {
					if strings.HasPrefix(seg, "{") && !strings.Contains(string(have), `"name":"`+strings.Trim(seg, "{}")+`"`) {
						fault(where, "%s is not described", seg)
					}
				}
			}
		}
	}
	return bad
}

func TestSpecTellsWhatASystemReaches(t *testing.T) {
	k, sys, _ := specKit(t)
	d := k.spec(k.ctx, sys, "permits", app.SpecAsk{Base: "https://cases.example"})
	if bad := specFaults(d); len(bad) > 0 {
		t.Fatalf("not a sound document:\n%s", strings.Join(bad, "\n"))
	}
	if u := dig(d["servers"].([]any)[0], "url"); !strings.HasPrefix(fmt.Sprint(u), "https://cases.example/") || !strings.HasSuffix(fmt.Sprint(u), "/api/v1") {
		t.Fatalf("address %v", u)
	}
	s := schema(d, "Answer_permit_apply")
	if n := needs(s); !slices.Equal(n, []string{"day", "items", "kind", "name", "sum"}) {
		t.Fatalf("required: %v", n)
	}
	p := props(s)
	if e := dig(p, "kind", "enum"); fmt.Sprint(e) != "[new old]" || !strings.Contains(fmt.Sprint(dig(p, "kind", "description")), "old = Renewal") {
		t.Fatalf("choices: %v", p["kind"])
	}
	if dig(p, "sum", "minimum") != 10.0 || dig(p, "sum", "maximum") != 500.0 || !strings.Contains(fmt.Sprint(dig(p, "sum", "description")), "baht") || dig(p, "day", "format") != "date" || dig(p, "items", "type") != "array" || dig(p, "items", "items", "properties", "what") == nil {
		t.Fatalf("limits: %v %v %v", p["sum"], p["day"], p["items"])
	}
	if dig(p, "oldno", "x-required") != "sometimes" || !strings.Contains(fmt.Sprint(dig(p, "oldno", "description")), "Required, but only asked when") {
		t.Fatalf("a question that is asked sometimes: %v", p["oldno"])
	}
	if p["twice"] != nil {
		t.Fatal("a value worked out by the server is asked for")
	}
	// nothing of what the roles of the system do not reach, not even its name
	b, _ := json.Marshal(d)
	for _, x := range []string{"Inside word", `"inside"`, "Answer_permit_judge"} {
		if strings.Contains(string(b), x) {
			t.Fatalf("a system is told of %s", x)
		}
	}
	if dig(d, "paths", "/inbound/Payment%20arrived", "post") == nil {
		t.Fatalf("the message the flow waits for is missing: %v", dig(d, "paths"))
	}
	hook := dig(d, "webhooks", "work.created", "post", "parameters")
	if h, _ := json.Marshal(hook); !strings.Contains(string(h), "X-CM-Signature") || len(d["webhooks"].(jmap)) != len(app.EventTypes) {
		t.Fatalf("webhooks: %s", h)
	}
	// who builds the app reads everything
	all := k.spec(k.ctx, designer, "permits", app.SpecAsk{})
	if bad := specFaults(all); len(bad) > 0 {
		t.Fatalf("for the builder:\n%s", strings.Join(bad, "\n"))
	}
	if props(schema(all, "Answer_permit_apply"))["inside"] == nil || !slices.Contains(needs(schema(all, "Answer_permit_judge")), "ok") {
		t.Fatal("the builder does not read everything")
	}
	as := k.spec(k.ctx, designer, "permits", app.SpecAsk{Roles: []string{"applicant"}})
	if schema(as, "Answer_permit_judge") != nil || props(schema(as, "Answer_permit_apply"))["inside"] != nil {
		t.Fatal("as a system with a role is not what that system reads")
	}
}

// fill makes a value from a schema and knows nothing else.
func fill(d jmap, s jmap, file any) any {
	if r, _ := s["$ref"].(string); r == "#/components/schemas/FileRef" {
		return file
	}
	if e, ok := s["enum"].([]any); ok {
		return e[0]
	}
	switch s["type"] {
	case "boolean":
		return true
	case "number":
		if m, ok := s["minimum"].(float64); ok {
			return m
		}
		return 7.0
	case "array":
		return []any{fill(d, s["items"].(jmap), file)}
	case "object":
		out := jmap{}
		for k, p := range props(s) {
			if dig(p, "x-required") != "sometimes" {
				out[k] = fill(d, p.(jmap), file)
			}
		}
		return out
	}
	if s["format"] == "date" {
		return "2027-03-04"
	}
	return "some text"
}

func TestSpecAndServerAgree(t *testing.T) {
	k, sys, _ := specKit(t)
	d := k.spec(k.ctx, sys, "permits", app.SpecAsk{})
	ctx, err := k.s.EnterApp(k.ctx, sys, "permits", false)
	k.ok(err)
	body := schema(d, "Answer_permit_apply")
	c, err := k.s.StartCase(ctx, sys, app.StartInput{ProcessKey: "permit", Title: "By a system"})
	k.ok(err)
	f, err := k.s.UploadFor(ctx, sys, c.ID, "proof", "a.txt", []byte("hello"))
	k.ok(err)
	ref := jmap{"id": f.ID, "name": f.Name, "size": float64(f.Size)}
	send := func(change jmap) error {
		data := fill(d, body, ref).(jmap)
		for key, v := range change {
			if v == nil {
				delete(data, key)
			} else {
				data[key] = v
			}
		}
		_, err := k.s.Complete(ctx, sys, k.work(c.ID, "apply")[0].ID, data)
		return err
	}
	// what breaks the description is refused, each for its own reason
	for want, change := range map[string]jmap{
		"Full name":  {"name": "ab"},
		"Kind":       {"kind": "third"},
		"Amount":     {"sum": 501.0},
		"Day":        {"day": "next week"},
		"Agree":      {"agree": "yes"},
		"Proof":      {"proof": "a.txt"},
		"What":       {"items": []any{jmap{"n": 1.0}}},
		"How many":   {"items": []any{jmap{"what": "x", "n": 0.0}}},
		"Old number": {"kind": "old", "oldno": "12"},
		"Items":      {"items": nil},
	} {
		if err := send(change); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), want) {
			t.Fatalf("%v was not refused for %s: %v", change, want, err)
		}
	}
	k.ok(send(jmap{}))
	got, err := k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	if v := got.Instance.Vars; v["name"] != "some text" || v["sum"] != 10.0 || v["twice"] != 20.0 || len(k.work(c.ID, "judge")) != 1 {
		t.Fatalf("the case after the step: %v", v)
	}
	// the ready example works as it stands
	ex, _ := dig(d, "paths", "/work/{id}/complete", "post", "requestBody", "content", "application/json", "examples", "permit_apply", "value").(jmap)
	open, _ := dig(d, "paths", "/cases", "post", "requestBody", "content", "application/json", "examples", "permit", "value").(jmap)
	raw, _ := json.Marshal(open)
	var in app.StartInput
	k.ok(json.Unmarshal(raw, &in))
	c, err = k.s.StartCase(ctx, sys, in)
	k.ok(err)
	if _, err := k.s.Complete(ctx, sys, k.work(c.ID, "apply")[0].ID, ex); err != nil {
		t.Fatalf("the example %v: %v", ex, err)
	}
}

func TestSpecFollowsTheRelease(t *testing.T) {
	k, sys, again := specKit(t)
	has := func(d jmap) bool { return props(schema(d, "Answer_permit_apply"))["phone"] != nil }
	again(strings.Replace(specAskForm, `[{"key":"name"`, `[{"key":"phone","label":"Telephone","type":"text","required":true},{"key":"name"`, 1))
	if has(k.spec(k.ctx, sys, "permits", app.SpecAsk{})) {
		t.Fatal("a system reads of a form nobody has released")
	}
	if !has(k.spec(k.ctx, designer, "permits", app.SpecAsk{Draft: true})) {
		t.Fatal("the builder does not see the draft")
	}
	(&appRun{wm: &wm{s: k.s, ctx: k.ctx}, t: t}).release("permits")
	d := k.spec(k.ctx, sys, "permits", app.SpecAsk{})
	if !has(d) || !slices.Contains(needs(schema(d, "Answer_permit_apply")), "phone") || dig(d, "info", "version") != "release 2" {
		t.Fatalf("the new release does not change the description: %v", d["info"])
	}
}

func TestSpecIsForItsOwnOnly(t *testing.T) {
	k, sys, _ := specKit(t)
	_, err := k.s.CreateApp(k.ctx, designer, "other", store.Text{Th: "Other"})
	k.ok(err)
	for what, x := range map[string]struct {
		by  app.Actor
		key string
		ask app.SpecAsk
	}{
		"another app":             {sys, "other", app.SpecAsk{}},
		"the draft":               {sys, "permits", app.SpecAsk{Draft: true}},
		"the eyes of other roles": {sys, "permits", app.SpecAsk{Roles: []string{"officer"}}},
		"no builder":              {clerk, "permits", app.SpecAsk{}},
	} {
		if _, err := k.s.AppSpecFor(k.ctx, x.by, x.key, x.ask); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("%s: %v", what, err)
		}
	}
	if _, err := k.s.AppSpecFor(store.WithTenant(k.ctx, "elsewhere"), designer, "permits", app.SpecAsk{}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another organisation: %v", err)
	}
}

// The modules an organisation begins with are ordinary data, and nothing in
// the description knows them: it is sound for each, and a system that sends
// the ready examples as they stand gets through the first step.
func TestSpecOfEveryModule(t *testing.T) {
	var keys []string
	for _, in := range starters.Default.List() {
		keys = append(keys, in.Key)
	}
	s := platform(t)
	o, _ := newOrg(t, s, starters.Default, keys...)
	k := &kit{t, s, o.ctx}
	as, err := s.S.ListApps(o.ctx)
	k.ok(err)
	tried, ruled := 0, 0
	for _, a := range as {
		d := k.spec(o.ctx, o.adm, a.Key, app.SpecAsk{Base: "https://cases.example"})
		if bad := specFaults(d); len(bad) > 0 {
			t.Errorf("%s:\n%s", a.Key, strings.Join(bad, "\n"))
		}
		if u := dig(d["servers"].([]any)[0], "url"); u != "https://cases.example/"+o.key+"/api/v1" {
			t.Errorf("the address of %s does not name the organisation: %v", a.Key, u)
		}
		for _, r := range a.Draft.Roles {
			sa, err := s.AddServiceAccount(o.ctx, o.adm, a.Key, app.ServiceAccount{Name: "Sys " + r.Key, Roles: []string{r.Key}}, 10)
			k.ok(err)
			sys, _, err := s.VerifyService(o.ctx, sa.Secret)
			k.ok(err)
			d := k.spec(o.ctx, sys, a.Key, app.SpecAsk{})
			if bad := specFaults(d); len(bad) > 0 {
				t.Errorf("%s as %s:\n%s", a.Key, r.Key, strings.Join(bad, "\n"))
			}
			ctx, err := s.EnterApp(o.ctx, sys, a.Key, false)
			k.ok(err)
			for _, x := range d["x-case-types"].([]any) {
				id := strings.TrimPrefix(fmt.Sprint(dig(x, "open")), "#/components/schemas/Open_")
				open, _ := dig(d, "paths", "/cases", "post", "requestBody", "content", "application/json", "examples", id, "value").(jmap)
				if open == nil {
					continue
				}
				var in app.StartInput
				b, _ := json.Marshal(open)
				k.ok(json.Unmarshal(b, &in))
				c, err := s.StartCase(ctx, sys, in)
				if err != nil {
					t.Errorf("%s as %s: opening %s with %s: %v", a.Key, r.Key, id, b, err)
					continue
				}
				for _, y := range x.(jmap)["steps"].([]any) {
					node := fmt.Sprint(dig(y, "node"))
					ws := k.work(c.ID, node)
					ex := dig(d, "paths", "/work/{id}/complete", "post", "requestBody", "content", "application/json", "examples", id+"_"+node, "value")
					if dig(y, "first") != true || len(ws) == 0 || ex == nil {
						continue
					}
					f, err := s.UploadFor(ctx, sys, c.ID, "", "document.pdf", []byte("%PDF-1.4 x"))
					k.ok(err)
					b, _ := json.Marshal(ex)
					var data jmap
					k.ok(json.Unmarshal([]byte(strings.ReplaceAll(strings.ReplaceAll(string(b), "id-from-POST-files", f.ID), `"size":1024`, fmt.Sprintf(`"size":%d`, f.Size))), &data))
					if strings.Contains(string(b), "number-of-a-case") {
						continue // there is no earlier case here to name
					}
					tried++
					if _, err := s.Complete(ctx, sys, ws[0].ID, data); err != nil {
						// a rule across the answers is told in words, and is all that may be in the way
						_, said, _ := strings.Cut(err.Error(), "invalid request: ")
						if about := fmt.Sprint(schema(d, "Answer_"+id+"_"+node)["description"]); said == "" || !strings.Contains(about, said) {
							t.Errorf("%s as %s: %s of %s with %s: %v\n(told: %s)", a.Key, r.Key, node, id, b, err, about)
						}
						ruled++
					}
				}
			}
		}
	}
	t.Log(len(as), "apps,", tried, "first steps sent by a system,", ruled, "of them held by a rule the description tells")
}
