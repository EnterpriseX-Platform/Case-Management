package app

// The document itself: addresses, schemas, webhooks. See specgen.go.

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var specStates = []string{"running", "completed", "failed", "cancelled"}

var specUnsafe = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

func specID(x string) string { return strings.Trim(specUnsafe.ReplaceAllString(x, "_"), "_") }

func specRef(name string) specObj { return so("$ref", "#/components/schemas/"+name) }
func specList(of any) specObj     { return so("type", "array", "items", of) }
func specText(about string) specObj {
	if about == "" {
		return so("type", "string")
	}
	return so("type", "string", "description", about)
}
func specTime() specObj { return so("type", "string", "format", "date-time") }

func specJSON(schema any) specObj { return so("application/json", so("schema", schema)) }

func specBody(schema any) specObj { return so("required", true, "content", specJSON(schema)) }

func specErr(name string) specObj { return so("$ref", "#/components/responses/"+name) }

// answers are the replies of a call: its own, and what every call may say.
func specAnswers(ok string, schema any, more ...string) specObj {
	yes := so("description", ok)
	if schema != nil {
		yes.set("content", specJSON(schema))
	}
	out := so("200", yes)
	for _, x := range append(more, "401", "403", "429") {
		out.set(x, specErr(map[string]string{"400": "Invalid", "401": "NoSecret", "403": "NotAllowed", "404": "NotFound", "409": "Conflict", "429": "TooMany"}[x]))
	}
	return out
}

func specParam(name, in, about string, schema any) specObj {
	return so("name", name, "in", in, "required", in == "path", "description", about, "schema", schema)
}

func specID1(what string) []any {
	return []any{specParam("id", "path", "Id of the "+what, so("type", "string"))}
}

// AppSpec writes the document.
func AppSpec(a SpecApp) any {
	w := &specWriter{lists: a.Lists, hidden: func(string) bool { return false }}
	schemas := specBase()
	var types []any
	var opens, answers, datas []any
	var steps []string
	mapping := specObj{}
	keys, manage, back := []any{}, false, false
	add := func(l *[]any, name string) { *l = append(*l, specRef(name)) }
	put := func(name string, s any) string { schemas.set(name, s); return name }
	examples, answerExamples := specObj{}, specObj{}
	for _, t := range a.Types {
		w.pages = nil
		if !slices.Contains(keys, any(t.Key)) {
			keys = append(keys, t.Key)
		}
		manage = manage || t.Manage
		data := put("Data_"+t.ID, w.data(t.Data, t.Masked))
		add(&datas, data)
		x := so("key", t.Key, "name", t.Name, "version", t.Version, "canOpen", t.Create, "data", "#/components/schemas/"+data)
		var stages []any
		for _, st := range t.Stages {
			stages = append(stages, so("key", st.Key, "name", st.Name))
		}
		if stages != nil {
			x.set("stages", stages)
		}
		if t.Create {
			open := w.opening(t)
			name := put("Open_"+t.ID, open)
			add(&opens, name)
			if mapping.get(t.Key) == nil {
				mapping.set(t.Key, "#/components/schemas/"+name)
			}
			x.set("open", "#/components/schemas/"+name)
			if ex, ok := openingSample(t, open); ok {
				examples.set(t.ID, so("summary", t.Name, "value", ex))
			}
		}
		var ss []any
		for _, st := range t.Steps {
			y := so("node", st.Node, "name", st.Name)
			if st.Role != "" {
				y.set("role", st.Role)
			}
			if st.Node == t.First {
				y.set("first", true)
			}
			if st.Closed != "" {
				y.set("closed", st.Closed)
			}
			if a.System && st.Closed != "" {
				ss = append(ss, y)
				continue
			}
			body, outcomes := w.answer(t, st)
			name := put("Answer_"+t.ID+"_"+specID(st.Node), body)
			add(&answers, name)
			y.set("answer", "#/components/schemas/"+name)
			if len(outcomes) > 0 {
				y.set("outcomes", outcomes)
			}
			if ex, ok := w.sample(st, body); ok {
				answerExamples.set(t.ID+"_"+specID(st.Node), so("summary", t.Name+": "+st.Name, "value", ex))
			}
			line := fmt.Sprintf("- `%s`, step `%s` (%s): `%s`", t.Key, st.Node, st.Name, name)
			if t.ID != specID(t.Key) {
				line += fmt.Sprintf(" on version %d", t.Version)
			}
			steps = append(steps, line)
			if len(st.Back) > 0 {
				back = true
				var bs []any
				for _, b := range st.Back {
					bs = append(bs, so("node", b.Node, "name", b.Name))
				}
				y.set("sendBack", bs)
			}
			ss = append(ss, y)
		}
		x.set("steps", ss)
		var ms []any
		for _, m := range t.Messages {
			ms = append(ms, so("name", m.Name, "step", m.Step))
		}
		if ms != nil {
			x.set("messages", ms)
		}
		types = append(types, x)
	}
	schemas.set("CaseData", specAny(datas, "The data of a case; which fields it has depends on its case type."))

	paths := specObj{}
	caseType := so("type", "string")
	if len(keys) > 0 {
		caseType.set("enum", keys)
	}
	cases := so("get", so("tags", []string{"Cases"}, "operationId", "listCases", "summary", "List cases, the newest first",
		"description", "Only cases of this app that the roles of the account may see. At most 500 in one answer; when there are older ones the answer has the header `X-More: 1`: ask again with `before` = the id of the last case.",
		"parameters", []any{specParam("process", "query", "Only this case type", caseType),
			specParam("status", "query", "", so("type", "string", "enum", specStates)),
			specParam("stage", "query", "Key of a stage", so("type", "string")), specParam("fiscalYear", "query", "Budget year (CE)", so("type", "integer")),
			specParam("mine", "query", "1 = only cases this account opened", so("type", "string", "enum", []string{"1"})),
			specParam("limit", "query", "", so("type", "integer", "minimum", 1, "maximum", MaxCasePage)), specParam("before", "query", "Id of a case: only older ones", so("type", "string"))},
		"responses", specAnswers("Cases", specList(specRef("CaseRow")), "404")))
	if len(opens) > 0 {
		one := so("oneOf", opens)
		if len(mapping) == len(opens) && len(opens) > 1 { // one version each: the case type tells them apart
			one.set("discriminator", so("propertyName", "processKey", "mapping", mapping))
		}
		body := specBody(one)
		if len(examples) > 0 {
			body.get("content").(specObj)[0].v = so("schema", one, "examples", examples)
		}
		cases.set("post", so("tags", []string{"Cases"}, "operationId", "openCase", "summary", "Open a case",
			"description", "`vars` holds what is known already, by the keys of the first form. It is a head start: the first step of the case is then waiting (see `work` of `GET /cases/{id}`, or `GET /work`), and its form is checked in full when that step is sent with `POST /work/{id}/complete`.",
			"requestBody", body, "responses", specAnswers("The new case", specRef("Case"), "400")))
	}
	paths.set("/cases", cases)
	paths.set("/cases/{id}", so("parameters", specID1("case"), "get", so("tags", []string{"Cases"}, "operationId", "readCase", "summary", "Read a case with its data and its work",
		"responses", specAnswers("The case", specRef("CasePage"), "404"))))
	paths.set("/cases/{id}/files", so("parameters", specID1("case"), "get", so("tags", []string{"Files"}, "operationId", "listCaseFiles", "summary", "Files of a case",
		"responses", specAnswers("Files", so("type", "object", "properties", so("files", specList(specRef("File")))), "404"))))
	if manage {
		paths.set("/cases/{id}/cancel", so("parameters", specID1("case"), "post", so("tags", []string{"Cases"}, "operationId", "cancelCase", "summary", "Cancel a running case",
			"requestBody", specBody(so("type", "object", "properties", so("reason", so("type", "string")))), "responses", specAnswers("The case", specRef("Case"), "404", "409"))))
	}
	paths.set("/work", so("get", so("tags", []string{"Work"}, "operationId", "listWork", "summary", "Work that waits for this account",
		"description", "What its roles are offered and what it holds, the most urgent first, at most 200.", "responses", specAnswers("Work", specList(specRef("Work"))))))
	paths.set("/work/{id}", so("parameters", specID1("piece of work"), "get", so("tags", []string{"Work"}, "operationId", "readWork", "summary", "Read a piece of work with its form and the data of the case",
		"description", "`form.schema.fields` is the form exactly as this case has it: a case that was opened under an earlier release keeps the forms of that release.",
		"responses", specAnswers("The work", specRef("WorkPage"), "404"))))
	if len(answers) > 0 {
		one := specAny(answers, "")
		media := so("schema", one)
		if len(answerExamples) > 0 {
			media.set("examples", answerExamples)
		}
		complete := so("tags", []string{"Work"}, "operationId", "completeWork", "summary", "Send the form of a step and finish it",
			"description", "The body is the answers by their keys. Which form is asked follows from the case type of the case (`processKey`) and the step of the work (`node`):\n\n"+strings.Join(steps, "\n")+"\n\nThe server checks everything that is described here and refuses the whole answer when something does not fit; `error` says which question and why. Values of fields that are only shown, worked out or not asked are not taken from the request.",
			"requestBody", so("required", true, "content", so("application/json", media)), "responses", specAnswers("The case after the step", specRef("Case"), "400", "404", "409"))
		paths.set("/work/{id}/complete", so("parameters", specID1("piece of work"), "post", complete))
		paths.set("/work/{id}/draft", so("parameters", specID1("piece of work"), "put", so("tags", []string{"Work"}, "operationId", "saveDraft", "summary", "Keep unfinished answers",
			"description", "Nothing is checked yet. The step stays open.", "requestBody", specBody(so("type", "object")), "responses", specAnswers("The work", specRef("Work"), "404", "409"))))
		paths.set("/work/{id}/claim", so("parameters", specID1("piece of work"), "post", so("tags", []string{"Work"}, "operationId", "claimWork", "summary", "Take work that is offered to a role",
			"description", "So that nobody else does it at the same time. Not needed before `complete`.", "responses", specAnswers("The work", specRef("Work"), "404", "409"))))
		paths.set("/work/{id}/release", so("parameters", specID1("piece of work"), "post", so("tags", []string{"Work"}, "operationId", "releaseWork", "summary", "Give taken work back", "responses", specAnswers("The work", specRef("Work"), "404", "409"))))
	}
	if back {
		paths.set("/work/{id}/send-back", so("parameters", specID1("piece of work"), "post", so("tags", []string{"Work"}, "operationId", "sendBack", "summary", "Send the case back to an earlier step",
			"description", "Where a step can send back to stands with the step in `x-case-types`.",
			"requestBody", specBody(so("type", "object", "properties", so("to", specText("The step (`node`) it goes back to"), "reason", so("type", "string", "minLength", 1, "description", "What has to be changed")), "required", []string{"to", "reason"})),
			"responses", specAnswers("The case", specRef("Case"), "400", "404", "409"))))
	}
	size := fmt.Sprintf("At most %d MB each", a.MaxBytes>>20)
	if len(a.FileTypes) > 0 {
		size += "; kinds: " + strings.Join(a.FileTypes, ", ")
	}
	paths.set("/files", so("post", so("tags", []string{"Files"}, "operationId", "uploadFiles", "summary", "Send files",
		"description", size+". What it answers goes into the field of the form as it is. With `caseId` the files belong to that case at once; `field` is the key of the question they are for.",
		"requestBody", so("required", true, "content", so("multipart/form-data", so("schema", so("type", "object", "properties", so("file", specList(so("type", "string", "contentMediaType", "application/octet-stream")),
			"caseId", so("type", "string"), "field", so("type", "string")), "required", []string{"file"})))),
		"responses", specAnswers("The stored files", specList(specRef("File")), "400"))))
	paths.set("/files/{id}", so("parameters", specID1("file"), "get", so("tags", []string{"Files"}, "operationId", "readFile", "summary", "The content of a file",
		"parameters", []any{specParam("case", "query", "The case it was seen in, for a file that was sent without one", so("type", "string"))},
		"responses", specFile(specAnswers("The file", nil, "404"), so("application/octet-stream", so())))))
	for _, d := range a.Datasets {
		row, names := specObj{}, []string{}
		for _, c := range d.Cols {
			s := map[string]specObj{"number": so("type", []string{"number", "null"}), "int": so("type", []string{"integer", "null"}), "bool": so("type", []string{"boolean", "null"}),
				"date": so("type", []string{"string", "null"}, "format", "date"), "time": so("type", []string{"string", "null"}, "format", "date-time")}[c.Kind]
			if s == nil {
				s = so("type", []string{"string", "null"})
			}
			row.set(c.Name, append(so("title", c.Label), s...))
			names = append(names, c.Name)
		}
		name := put("Row_"+specID(d.Key), so("type", "object", "properties", row))
		filter := []any{specParam("$filter", "query", "For example `"+names[len(names)-1]+" ne null`", so("type", "string")), specParam("$select", "query", "Columns, with commas", so("type", "string")),
			specParam("$orderby", "query", "", so("type", "string")), specParam("$top", "query", "", so("type", "integer")), specParam("$skip", "query", "", so("type", "integer"))}
		about := sentences(d.About, "A table of cases as the roles of the account may see them")
		paths.set("/odata/"+d.Key, so("get", so("tags", []string{"Data sets"}, "operationId", "odata_"+specID(d.Key), "summary", "Data set: "+d.Name, "description", about+" OData 4, by pages: follow `@odata.nextLink`.", "parameters", append(slices.Clone(filter), specParam("$count", "query", "", so("type", "boolean"))),
			"responses", specAnswers("Rows", so("type", "object", "properties", so("value", specList(specRef(name)), "@odata.nextLink", so("type", "string"), "@odata.count", so("type", "integer")))))))
		paths.set("/data/"+d.Key+".json", so("get", so("tags", []string{"Data sets"}, "operationId", "json_"+specID(d.Key), "summary", "Data set as a file (JSON): "+d.Name, "description", about, "parameters", filter, "responses", specAnswers("Rows", specList(specRef(name))))))
		paths.set("/data/"+d.Key+".csv", so("get", so("tags", []string{"Data sets"}, "operationId", "csv_"+specID(d.Key), "summary", "Data set as a file (CSV): "+d.Name, "description", about, "parameters", filter,
			"responses", specFile(specAnswers("Rows, for Excel", nil), so("text/csv", so("schema", so("type", "string")))))))
	}
	paths.set("/apps/"+a.Key+"/openapi.json", so("get", so("tags", []string{"This description"}, "operationId", "readDescription", "summary", "This document, as it is now",
		"description", "Made from the release in use for each reader: it says only what the roles of the account reach.", "responses", specAnswers("OpenAPI 3.1", so("type", "object")))))
	for _, m := range specMessages(a.Types) {
		paths.set("/inbound/"+url.PathEscape(m.name), so("post", so("tags", []string{"Messages"}, "operationId", "inbound_"+specID(m.name), "summary", "Message a case waits for: "+m.name,
			"description", "Waited for in "+strings.Join(m.at, "; ")+". No account is needed: the call is signed. Without `caseId` it reaches every waiting case, or those whose `correlationKey` is the one given. `vars` becomes data of the case. Older than 5 minutes it is refused.",
			"security", []any{so("signature", []string{}, "signatureTime", []string{})},
			"requestBody", specBody(so("type", "object", "properties", so("caseId", specText("The case, by its id"), "correlationKey", specText("What the case has in its field correlationKey"), "vars", so("type", "object", "description", "Values by the keys of the data of the case")))),
			"responses", so("200", so("description", "How many waiting places it reached", "content", specJSON(so("type", "object", "properties", so("matched", so("type", "integer"))))), "400", specErr("Invalid"), "401", specErr("BadSignature"), "429", specErr("TooMany")))))
	}

	version := fmt.Sprint("release ", a.Release)
	if a.Draft {
		version = "draft"
	}
	info := so("title", a.Name, "version", version, "description", specIntro(a))
	doc := so("openapi", "3.1.0", "info", info, "servers", []any{so("url", a.Server)}, "security", []any{so("secret", []string{})},
		"tags", specTags(len(a.Datasets) > 0, len(specMessages(a.Types)) > 0),
		"paths", paths, "webhooks", specHooks(keys),
		"components", so("schemas", schemas, "responses", specResponses(), "securitySchemes", so(
			"secret", so("type", "http", "scheme", "bearer", "description", "The secret of the account of the other system. The owner of the app makes it under \"Other systems\". Data sets take it as the password of Basic sign-in too."),
			"signature", so("type", "apiKey", "in", "header", "name", "X-CM-Signature", "description", "`sha256=` and the hex HMAC-SHA256 of `timestamp + \".\" + body`, made with the secret agreed for this message."),
			"signatureTime", so("type", "apiKey", "in", "header", "name", "X-CM-Timestamp", "description", "Unix time in seconds, the one that was signed."))),
		"x-app", a.Key, "x-case-types", types)
	if types == nil {
		doc.set("x-case-types", []any{})
	}
	return doc
}

// specAny is one of several schemas, or the only one there is.
func specAny(of []any, about string) specObj {
	switch len(of) {
	case 0:
		return so("type", "object")
	case 1:
		if about == "" {
			return of[0].(specObj)
		}
	}
	if about == "" {
		return so("anyOf", of)
	}
	return so("description", about, "anyOf", of)
}

func specFile(answers, content specObj) specObj {
	ok := answers.get("200").(specObj)
	ok.set("content", content)
	answers.set("200", ok)
	return answers
}

// opening is the body that opens a case of a type.
func (w *specWriter) opening(t SpecType) specObj {
	vars := w.object(t.Open, t.Open)
	need := []string{}
	if t.Asks != nil {
		for _, q := range []*PickQuestion{t.Asks.Kind, t.Asks.Amount} {
			if q != nil {
				need = append(need, q.Key)
			}
		}
	}
	// nothing else has to be known yet
	props, _ := vars.get("properties").(specObj)
	for i := range props {
		s := slices.Clone(props[i].v.(specObj))
		s = slices.DeleteFunc(s, func(x specKV) bool { return x.k == "minItems" || x.k == "x-required" })
		props[i].v = s
	}
	vars = so("type", "object", "description", "What is known already, by the keys of the first form.", "properties", props)
	title := so("type", "string", "description", "How the case is called. Left out, it gets the name of its case type and the day.")
	if t.Titled {
		title.set("description", "Not needed: an answer of the form names the case.")
	}
	out := so("title", t.Name, "type", "object", "properties", so("processKey", so("const", t.Key, "type", "string"), "title", title,
		"fiscalYear", so("type", "integer", "description", "Budget year (CE), when it is not the one of today."), "vars", vars), "required", []string{"processKey"})
	if len(need) > 0 {
		vars.set("required", need)
		p := out.get("properties").(specObj)
		p.set("vars", vars)
		out.set("properties", p)
		out.set("required", []string{"processKey", "vars"})
		out.set("description", "These answers decide which version of the case type is used, so they are asked at once: "+strings.Join(need, ", ")+".")
	}
	return out
}

func openingSample(t SpecType, open specObj) (any, bool) {
	vars := open.get("properties").(specObj).get("vars").(specObj)
	v, ok := SpecSample(vars)
	out := so("processKey", t.Key)
	if !t.Titled {
		out.set("title", t.Name)
	}
	if o, _ := v.(specObj); len(o) > 0 {
		out.set("vars", o)
	}
	return out, ok
}

// answer is the body that finishes a step, and what can be decided with it.
func (w *specWriter) answer(t SpecType, st SpecStep) (specObj, []any) {
	w.pages = st.Pages
	body := w.object(st.Fields, st.Fields)
	w.pages = nil
	props, _ := body.get("properties").(specObj)
	need, _ := body.get("required").([]string)
	var outcomes []any
	outcome := func(field string, value any, name string) {
		outcomes = append(outcomes, so("field", field, "value", value, "name", name))
	}
	if d := st.Decision; d != "" {
		s, _ := props.get(d).(specObj)
		title := "Decision"
		if s != nil {
			title = firstNonEmpty(strOf(s.get("title")), title)
		}
		props.set(d, so("title", title, "type", "boolean", "description", "The decision of this step: true = approve, false = reject.", "x-kind", "decision"))
		if !contains(need, d) {
			need = append(need, d)
		}
		outcome(d, true, "Approve")
		outcome(d, false, "Reject")
	}
	if p := st.Panel; p != nil {
		points, ks := specObj{}, []string{}
		most := p.Scale
		if most <= 0 {
			most = 100
		}
		for _, c := range p.Criteria {
			points.set(c.Key, so("title", c.Name, "type", "number", "minimum", 0.0, "maximum", most))
			ks = append(ks, c.Key)
		}
		props.set("_scores", so("title", "Points", "type", "object", "properties", points, "required", ks, "x-kind", "points", "description", "Points for each criterion."))
		need = append(need, "_scores")
	}
	out := so("title", t.Name+": "+st.Name, "type", "object")
	if len(st.Rules) > 0 {
		out.set("description", "Also checked: "+strings.Join(st.Rules, "; "))
	}
	out.set("properties", props)
	if len(need) > 0 {
		out.set("required", need)
	}
	return out, outcomes
}

type specMsg struct {
	name string
	at   []string
}

func specMessages(ts []SpecType) []specMsg {
	var out []specMsg
	for _, t := range ts {
		for _, m := range t.Messages {
			at := t.Name + ": " + firstNonEmpty(m.Step, m.Name)
			i := slices.IndexFunc(out, func(x specMsg) bool { return x.name == m.Name })
			if i < 0 {
				out, i = append(out, specMsg{name: m.Name}), len(out)
			}
			if !contains(out[i].at, at) {
				out[i].at = append(out[i].at, at)
			}
		}
	}
	return out
}

func specTags(sets, messages bool) []any {
	out := []any{so("name", "Cases"), so("name", "Work"), so("name", "Files")}
	if sets {
		out = append(out, so("name", "Data sets"))
	}
	if messages {
		out = append(out, so("name", "Messages"))
	}
	return append(out, so("name", "This description"))
}

func specIntro(a SpecApp) string {
	x := a.About
	if x != "" {
		x += "\n\n"
	}
	x += "Made from the app itself; it changes when a new release changes a form or a flow.\n\n" +
		"Every call carries `Authorization: Bearer <secret>`. The secret belongs to one system in this one app and works with the roles it was given there: a case, a step or a field these roles do not reach is refused or left out.\n\n" +
		"A case usually goes like this: open it (`POST /cases`), find its first step in `work` of `GET /cases/{id}`, send the form of the step (`POST /work/{id}/complete`), and hear of what follows by webhook or by reading the case again."
	if a.System {
		x += "\n\nThis copy says only what the roles of the reading account reach."
	}
	if a.Draft {
		x += "\n\nThis is the DRAFT of the app: it describes what will be, not what answers now."
	}
	return x
}

// specHooks are the messages the platform can send for cases of the app.
func specHooks(types []any) specObj {
	about := map[string]string{"case.started": "A case was opened", "case.stage_changed": "A case came to another stage", "case.completed": "A case is finished",
		"case.cancelled": "A case was cancelled", "case.reopened": "A closed case was opened again", "work.created": "A step waits for somebody", "work.completed": "A step was finished", "incident.raised": "Something in a flow failed and waits to be looked at"}
	headers := []any{
		specParam("X-CM-Event", "header", "Name of the event", so("type", "string")),
		specParam("X-CM-Delivery", "header", "Id of the delivery. It can come again: drop ids that were handled", so("type", "string")),
		specParam("X-CM-Timestamp", "header", "Unix time in seconds", so("type", "string")),
		specParam("X-CM-Signature", "header", "`sha256=` and the hex HMAC-SHA256 of `timestamp + \".\" + body`, made with the secret of the webhook. Compare it before trusting the body, and refuse old times", so("type", "string")),
	}
	out := specObj{}
	for _, e := range EventTypes {
		c := so("type", "object", "properties", so("id", so("type", "string"), "number", so("type", "string"),
			"processKey", so("type", "string"), "processId", so("type", "string", "description", "The id of the case type. It never changes; the key is what a designer named it"),
			"app", so("type", "string"), "appId", so("type", "string", "description", "The id of the app the case was opened in"),
			"title", so("type", "string"), "status", so("type", "string"), "stage", so("type", "string"), "fiscalYear", so("type", "integer")))
		if len(types) > 0 {
			p := c.get("properties").(specObj)
			p.set("processKey", so("type", "string", "enum", types))
			c.set("properties", p)
		}
		props := so("event", so("const", e, "type", "string"), "at", specTime(), "id", so("type", "string"), "case", c)
		if strings.HasPrefix(e, "work.") {
			props.set("work", so("type", "object", "properties", so("id", so("type", "string"), "step", so("type", "string"), "name", so("type", "string"))))
			props.set("extra", so("type", "boolean", "description", "True for a task somebody added to the case: it is no step of the flow, and `step` is empty"))
		}
		props.set("data", so("description", "The data of the case, when the administrator switched it on for this webhook", "allOf", []any{specRef("CaseData")}))
		out.set(e, so("post", so("tags", []string{"Cases"}, "operationId", "on_"+specID(e), "summary", about[e],
			"description", "Sent to the address an administrator enters under Integrations. Answer with 2xx; anything else is tried again, 8 times. The order is not certain: go by `at` and `case.status`.",
			"parameters", headers, "requestBody", specBody(so("type", "object", "properties", props, "required", []string{"event", "at", "id", "case"})),
			"responses", so("200", so("description", "Received")))))
	}
	return out
}

func specResponses() specObj {
	one := func(about string) specObj { return so("description", about, "content", specJSON(specRef("Error"))) }
	return so("Invalid", one("Something in the request does not fit; `error` says what"), "NoSecret", one("No secret, or one that is wrong, ended, paused or sent from an address that is not allowed"),
		"NotAllowed", one("The roles of the account do not reach this"), "NotFound", one("There is no such thing here"), "Conflict", one("Somebody else was faster: read it again"),
		"TooMany", one("Too many calls; wait as many seconds as the header Retry-After says"), "BadSignature", one("The signature is missing, wrong or older than 5 minutes"))
}

// specBase are the schemas every app has.
func specBase() specObj {
	text := so("type", "string")
	c := so("id", text, "number", specText("The number people know the case by"), "processKey", specText("Its case type"), "title", text, "fiscalYear", so("type", "integer"),
		"status", so("type", "string", "enum", specStates), "stage", specText("Key of its stage"), "createdBy", text, "createdAt", specTime(), "updatedAt", specTime(),
		"instance", so("type", "object", "description", "Where the case is in its flow, and its data", "properties", so("vars", specRef("CaseData"))))
	work := so("id", text, "caseId", text, "caseNumber", text, "caseTitle", text, "node", specText("The step"), "name", specText("The step, as people read it"),
		"status", so("type", "string", "enum", []string{"open", "claimed", "done", "cancelled"}), "assignee", text, "role", text, "formKey", text, "dueAt", specTime())
	return so("Error", so("type", "object", "properties", so("error", so("type", "string")), "required", []string{"error"}),
		"FileRef", so("type", "object", "description", "A stored file, as `POST /files` answers it", "properties", so("id", text, "name", text, "size", so("type", "integer")), "required", []string{"id", "name", "size"}),
		"File", so("type", "object", "properties", so("id", text, "name", text, "size", so("type", "integer"), "contentType", text, "sha256", text, "caseId", text, "uploadedAt", specTime()), "required", []string{"id", "name", "size"}),
		"Case", so("type", "object", "properties", c),
		"CaseRow", so("allOf", []any{specRef("Case"), so("type", "object", "properties", so("stageName", text, "now", specList(so("type", "object", "properties", so("name", specText("The step it waits at"), "who", text, "role", text, "dueAt", specTime())))))}),
		"CasePage", so("type", "object", "properties", so("case", specRef("Case"), "work", specList(specRef("Work")))),
		"Work", so("type", "object", "properties", work),
		"WorkPage", so("type", "object", "properties", so("work", specRef("Work"), "form", so("type", "object", "description", "The form with its questions"), "vars", specRef("CaseData"),
			"can", so("type", "object", "description", "What the account may do"), "sendBack", specList(so("type", "object", "properties", so("node", text, "name", text))))),
		"CaseData", so("type", "object"))
}
