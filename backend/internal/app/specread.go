package app

// Reading the API description another system gives out: OpenAPI 3.0 and 3.1,
// Swagger 2.0, as JSON. It comes from outside, so nothing in it is followed to
// another address, and a description made to grow without end is cut off:
// every step costs from a purse that runs empty.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	MaxSpec  = 5 << 20
	rdDeep   = 100     // brackets inside each other in the file
	rdParts  = 1 << 20 // values in the file
	rdOps    = 1000
	rdFields = 300     // of one operation
	rdAll    = 20000   // of all operations told at once
	rdSteps  = 3000    // schemas looked at for one operation
	rdLevels = 8       // groups inside each other
	rdChain  = 50      // references that lead to references
	rdWork   = 300_000 // things looked at for the whole file
)

// Spec is what a builder chooses from.
type Spec struct {
	Title      string   `json:"title"`
	Version    string   `json:"version,omitempty"`
	Format     string   `json:"format"`
	Checksum   string   `json:"checksum"` // SHA-256 of the file
	Operations []SpecOp `json:"operations"`
	LeftOut    int      `json:"leftOut,omitempty"` // operations that cannot be called or are too many
}

type SpecOp struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Group      string      `json:"group,omitempty"`
	Method     string      `json:"method"`
	Path       string      `json:"path"`
	Server     string      `json:"server"` // "" when the description does not say it
	Old        bool        `json:"old,omitempty"`
	Params     []SpecField `json:"params"`
	Form       bool        `json:"form,omitempty"`   // the body goes as a web form
	Cannot     string      `json:"cannot,omitempty"` // the kind of body that cannot be sent
	Body       []SpecField `json:"body"`
	Answer     []SpecField `json:"answer"`
	ErrorCodes []int       `json:"errorCodes,omitempty"`
	Errors     []SpecField `json:"errors,omitempty"`
	Auth       []SpecAuth  `json:"auth"`
	Cut        bool        `json:"cut,omitempty"` // not all fields are told
}

// SpecField is a value that is sent or answered. Path leads to it with dots.
type SpecField struct {
	Path     string      `json:"path"`
	In       string      `json:"in,omitempty"` // path | query | header
	Label    string      `json:"label,omitempty"`
	Type     string      `json:"type"` // string | number | integer | boolean | object | list
	Format   string      `json:"format,omitempty"`
	Joined   bool        `json:"joined,omitempty"` // a list written in one value, with commas
	Required bool        `json:"required,omitempty"`
	Enum     []string    `json:"enum,omitempty"`
	Items    []SpecField `json:"items,omitempty"` // the columns of a list
}

// SpecAuth is one thing needed to sign in.
type SpecAuth struct {
	Kind     string   `json:"kind"` // key | bearer | basic | oauth2 | other
	In       string   `json:"in,omitempty"`
	Name     string   `json:"name,omitempty"`
	TokenURL string   `json:"tokenUrl,omitempty"`
	Scopes   []string `json:"scopes,omitempty"`
}

type rdDoc struct {
	root   map[string]any
	v2     bool
	steps  int // for this operation
	work   int // for all of them
	fields int
	cut    bool
}

// spend pays for looking at n things; false when the purse is empty.
func (d *rdDoc) spend(n int) bool {
	d.steps += n
	d.work += n
	if d.steps > rdSteps || d.work > rdWork {
		d.cut = true
	}
	return !d.cut
}

// ReadSpec lists the operations of a description; with one, only that
// operation is told, and with all it can have.
func ReadSpec(raw []byte, one string) (*Spec, error) {
	if len(raw) > MaxSpec {
		return nil, invalid("the description is larger than 5 MB")
	}
	raw = []byte(strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff")))
	if len(raw) == 0 {
		return nil, invalid("paste the description or choose its file")
	}
	if err := rdSize(raw); err != nil {
		return nil, err
	}
	d := &rdDoc{}
	if json.Unmarshal(raw, &d.root) != nil {
		return nil, invalid("the description is not JSON; ask for it as JSON, or save the YAML file as JSON first")
	}
	v3, v2 := rdText(d.root["openapi"]), rdText(d.root["swagger"])
	out := &Spec{Operations: []SpecOp{}}
	switch {
	case strings.HasPrefix(v3, "3."):
		out.Format = "OpenAPI " + rdShort(v3, 20)
	case v2 == "2.0":
		out.Format, d.v2 = "Swagger 2.0", true
	default:
		return nil, invalid("this is not a description of an API (OpenAPI 3 or Swagger 2.0)")
	}
	sum := sha256.Sum256(raw)
	out.Checksum = hex.EncodeToString(sum[:])
	info := rdMap(d.root["info"])
	out.Title, out.Version = rdShort(rdText(info["title"]), 200), rdShort(rdText(info["version"]), 50)
	total, seen := 0, map[string]bool{}
	paths := rdMap(d.root["paths"])
	for _, p := range rdKeys(paths) {
		item := d.follow(paths[p])
		for _, method := range []string{"get", "post", "put", "patch", "delete"} {
			o := rdMap(item[method])
			if o == nil {
				continue
			}
			id := rdShort(rdText(o["operationId"]), 200)
			if id == "" || seen[id] {
				id = strings.ToUpper(method) + " " + p
			}
			seen[id] = true
			if one != "" && one != id {
				continue
			}
			if len(out.Operations) >= rdOps || !strings.HasPrefix(p, "/") || len(p) > 500 {
				out.LeftOut++
				continue
			}
			op := SpecOp{ID: id, Method: strings.ToUpper(method), Path: p, Name: rdShort(firstNonEmpty(rdText(o["summary"]), rdText(o["operationId"]), id), 200), Old: o["deprecated"] == true,
				Params: []SpecField{}, Body: []SpecField{}, Answer: []SpecField{}, Auth: []SpecAuth{}}
			if tags, _ := o["tags"].([]any); len(tags) > 0 {
				op.Group = rdShort(rdText(tags[0]), 100)
			}
			op.Server = d.server(o, item)
			d.steps, d.fields, d.cut = 0, 0, total >= rdAll || d.work > rdWork
			if !d.cut {
				d.operation(&op, o, item)
			}
			op.Cut = d.cut
			total += d.fields
			if op.template() { // it would be read as our own words when called, and could ask for a secret
				out.LeftOut++
				continue
			}
			out.Operations = append(out.Operations, op)
		}
	}
	if len(out.Operations) == 0 {
		return nil, invalid("the description has no operation that can be called")
	}
	return out, nil
}

// rdSize looks at the brackets before anything is built from the file.
func rdSize(raw []byte) error {
	deep, parts, quoted := 0, 0, false
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case quoted:
			if c == '\\' {
				i++
			} else if c == '"' {
				quoted = false
			}
		case c == '"':
			quoted = true
		case c == '{' || c == '[':
			if deep++; deep > rdDeep {
				return invalid("the description goes too deep to be read")
			}
			parts++
		case c == '}' || c == ']':
			deep--
		case c == ',':
			parts++
		}
		if parts > rdParts {
			return invalid("the description has too many parts to be read")
		}
	}
	return nil
}

func (op *SpecOp) template() bool {
	bad := func(x string) bool { return strings.Contains(x, "${") || strings.Contains(x, "#{") }
	if bad(op.Path) || bad(op.Server) {
		return true
	}
	for _, p := range op.Params {
		if bad(p.Path) {
			return true
		}
	}
	return slices.ContainsFunc(op.Auth, func(a SpecAuth) bool {
		return bad(a.Name) || bad(a.TokenURL) || slices.ContainsFunc(a.Scopes, bad)
	})
}

// follow resolves a reference inside the file; others lead nowhere.
func (d *rdDoc) follow(v any) map[string]any {
	m := rdMap(v)
	for range rdChain {
		ref, ok := m["$ref"].(string)
		if !ok {
			return m
		}
		rest, ok := strings.CutPrefix(ref, "#/")
		if !ok || len(rest) > 1000 {
			return nil
		}
		var at any = d.root
		for p := range strings.SplitSeq(rest, "/") {
			if x, err := url.PathUnescape(p); err == nil {
				p = x
			}
			at = rdMap(at)[strings.NewReplacer("~1", "/", "~0", "~").Replace(p)]
		}
		m = rdMap(at)
	}
	return nil // references in a circle
}

var serverVar = regexp.MustCompile(`\{([^{}]+)\}`)

func (d *rdDoc) server(o, item map[string]any) string {
	if d.v2 {
		host := rdText(d.root["host"])
		if host == "" {
			return ""
		}
		return rdAddress(schemeOf(o["schemes"], d.root["schemes"]) + "://" + host + strings.TrimRight(rdText(d.root["basePath"]), "/"))
	}
	for _, from := range []any{o["servers"], item["servers"], d.root["servers"]} {
		l, _ := from.([]any)
		if len(l) == 0 {
			continue
		}
		s := rdMap(l[0])
		if len(rdText(s["url"])) > 500 {
			return ""
		}
		vars := rdMap(s["variables"])
		return rdAddress(serverVar.ReplaceAllStringFunc(rdText(s["url"]), func(m string) string {
			return rdText(rdMap(vars[m[1:len(m)-1]])["default"])
		}))
	}
	return ""
}

func schemeOf(from ...any) string {
	for _, x := range from {
		if l, _ := x.([]any); len(l) > 0 {
			if slices.Contains(l, any("https")) {
				return "https"
			}
			return rdText(l[0])
		}
	}
	return "https"
}

// rdAddress is "" for what is not a whole address of the web: the builder is asked for it then.
func rdAddress(x string) string {
	if len(x) > 1000 {
		return ""
	}
	u, err := url.Parse(x)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return strings.TrimRight(x, "/")
}

func (d *rdDoc) operation(op *SpecOp, o, item map[string]any) {
	own := map[string]int{}
	var body map[string]any
	for _, from := range []any{item["parameters"], o["parameters"]} {
		for _, x := range rdList(from) {
			if !d.spend(1) {
				return
			}
			p := d.follow(x)
			in, name := rdText(p["in"]), rdText(p["name"])
			schema := p["schema"]
			if schema == nil {
				if _, kind, c := pickContent(p["content"]); kind != "" {
					schema = c["schema"]
				} else {
					schema = p // Swagger 2.0 says the type beside the name
				}
			}
			switch in {
			case "body":
				body = map[string]any{"schema": schema}
				continue
			case "formData":
				if rdText(p["type"]) == "file" {
					op.Cannot = "multipart/form-data"
				}
				op.Form = true
				if f, ok := d.field(name, schema, p["required"] == true); ok {
					f.Label = firstNonEmpty(f.Label, rdWords(p["description"]))
					op.Body = append(op.Body, f)
				}
				continue
			case "path", "query", "header":
			default:
				continue // cookies are of browsers
			}
			if in == "header" && slices.Contains([]string{"accept", "content-type", "authorization"}, strings.ToLower(name)) || name == "" {
				continue
			}
			f, ok := d.field(name, schema, p["required"] == true || in == "path")
			if !ok {
				continue
			}
			f.Path, f.In, f.Label = name, in, firstNonEmpty(rdWords(p["description"]), f.Label)
			f.Joined = f.Type == "list" && (d.v2 && rdText(p["collectionFormat"]) != "multi" || !d.v2 && p["explode"] == false)
			if i, again := own[in+" "+name]; again {
				op.Params[i] = f
				continue
			}
			own[in+" "+name] = len(op.Params)
			op.Params = append(op.Params, f)
		}
	}
	if d.v2 && op.Form && op.Cannot == "" && slices.Contains(rdTexts(firstOf(o["consumes"], d.root["consumes"])), "multipart/form-data") &&
		!slices.Contains(rdTexts(firstOf(o["consumes"], d.root["consumes"])), "application/x-www-form-urlencoded") {
		op.Cannot = "multipart/form-data"
	}
	if rb := d.follow(o["requestBody"]); rb != nil {
		name, kind, c := pickContent(rb["content"])
		switch kind {
		case "json", "form":
			body, op.Form = c, kind == "form"
		default:
			op.Cannot = rdShort(name, 100)
		}
	}
	if body != nil {
		op.Body = append(op.Body, d.whole(body["schema"], true)...)
		if len(op.Body) == 1 && op.Body[0].Path == "$" { // a bare list or value: our body is always an object
			op.Cannot, op.Body = "application/json: "+op.Body[0].Type, []SpecField{}
		}
	}
	d.answers(op, rdMap(o["responses"]))
	d.auth(op, o)
}

func (d *rdDoc) answers(op *SpecOp, all map[string]any) {
	schemaOf := func(v any) any {
		r := d.follow(v)
		if d.v2 {
			return r["schema"]
		}
		if _, kind, c := pickContent(r["content"]); kind == "json" {
			return c["schema"]
		}
		return nil
	}
	if !d.spend(len(all)) {
		return
	}
	good, bad := "", ""
	for _, k := range rdKeys(all) {
		switch {
		case strings.HasPrefix(k, "2") && (good == "" || schemaOf(all[good]) == nil):
			good = k
		case strings.HasPrefix(k, "4"):
			if n, err := strconv.Atoi(k); err == nil && n < 500 {
				op.ErrorCodes = append(op.ErrorCodes, n)
			}
			if (bad == "" || k != "401" && k != "403" && (bad == "401" || bad == "403")) && schemaOf(all[k]) != nil {
				bad = k
			}
		}
	}
	if good == "" {
		good = "default"
	} else if bad == "" {
		bad = "default"
	}
	op.Answer = append(op.Answer, d.whole(schemaOf(all[good]), false)...)
	op.Errors = d.whole(schemaOf(all[bad]), false)
}

func (d *rdDoc) auth(op *SpecOp, o map[string]any) {
	from, said := o["security"].([]any)
	if !said {
		from, _ = d.root["security"].([]any)
	}
	defs := rdMap(d.root["securityDefinitions"])
	if !d.v2 {
		defs = rdMap(rdMap(d.root["components"])["securitySchemes"])
	}
	// each entry is a way to sign in, and all of it is needed: the first one that can be done
	for _, way := range from {
		if !d.spend(1 + len(rdMap(way))) {
			return
		}
		need, can := []SpecAuth{}, true
		for _, name := range rdKeys(rdMap(way)) {
			a := d.scheme(d.follow(defs[name]), rdTexts(rdMap(way)[name]))
			can = can && a.Kind != "other"
			need = append(need, a)
		}
		if len(op.Auth) == 0 || can {
			op.Auth = need
		}
		if can {
			return
		}
	}
}

func (d *rdDoc) scheme(m map[string]any, scopes []string) SpecAuth {
	switch rdText(m["type"]) {
	case "basic":
		return SpecAuth{Kind: "basic"}
	case "http":
		if k := strings.ToLower(rdText(m["scheme"])); k == "basic" || k == "bearer" {
			return SpecAuth{Kind: k}
		}
	case "apiKey":
		if in, name := rdText(m["in"]), rdText(m["name"]); (in == "header" || in == "query") && name != "" {
			return SpecAuth{Kind: "key", In: in, Name: name}
		}
	case "oauth2":
		flow := rdMap(rdMap(m["flows"])["clientCredentials"])
		if d.v2 && rdText(m["flow"]) == "application" {
			flow = m
		}
		if flow != nil {
			if len(scopes) == 0 { // the operation names none: ask for nothing special
				scopes = nil
			}
			return SpecAuth{Kind: "oauth2", TokenURL: rdAddress(rdText(flow["tokenUrl"])), Scopes: scopes}
		}
	}
	return SpecAuth{Kind: "other", Name: rdShort(firstNonEmpty(rdText(m["scheme"]), rdText(m["type"])), 50)}
}

// whole takes a body or an answer apart: the fields of a group, or "$" for a
// list or a value that stands alone.
func (d *rdDoc) whole(schema any, sent bool) []SpecField {
	if schema == nil {
		return nil
	}
	f, ok := d.shape(schema, "", sent, 0, nil)
	if !ok {
		return nil
	}
	if f.Type == "object" {
		return f.Items
	}
	f.Path = "$"
	return []SpecField{f}
}

// field is one parameter.
func (d *rdDoc) field(name string, schema any, required bool) (SpecField, bool) {
	if name == "" || len(name) > 200 {
		return SpecField{}, false
	}
	was := d.cut
	f, ok := d.shape(schema, name, true, rdLevels, nil)
	if ok { // what is inside a parameter does not matter, it is sent as one value
		d.cut, f.Items = was, nil
	}
	f.Path, f.Required = name, required
	return f, ok
}

// shape describes a schema. The fields of an object are its Items, those of
// groups inside it stand among them with dots in their path. within are the
// references that lead here: one of them again would never end.
func (d *rdDoc) shape(schema any, path string, sent bool, level int, within []string) (SpecField, bool) {
	m := rdMap(schema)
	if d.fields >= rdFields {
		d.cut = true
	}
	if !d.spend(1) {
		return SpecField{}, false
	}
	if ref, ok := m["$ref"].(string); ok {
		if slices.Contains(within, ref) {
			return SpecField{Path: path, Type: "object"}, true
		}
		within = append(slices.Clip(within), ref)
		label := rdWords(m["description"])
		if m = d.follow(m); m == nil {
			return SpecField{Path: path, Type: "string", Label: label}, true
		}
	}
	props := rdMap(m["properties"])
	if !d.spend(len(props) + len(rdList(m["enum"])) + len(rdList(m["required"]))) {
		return SpecField{}, false
	}
	f := SpecField{Path: path, Type: rdKind(m), Label: firstNonEmpty(rdWords(m["title"]), rdWords(m["description"])), Format: rdShort(rdText(m["format"]), 40)}
	for _, x := range rdList(m["enum"]) {
		if v := rdValue(x); v != "" && len(v) <= 200 && len(f.Enum) < 200 {
			f.Enum = append(f.Enum, v)
		}
	}
	if x := rdValue(m["const"]); x != "" && len(x) <= 200 {
		f.Enum = []string{x}
	}
	need := rdTexts(m["required"])
	var parts []any
	parts = append(parts, rdList(m["allOf"])...)
	for _, k := range []string{"oneOf", "anyOf"} { // the first possibility stands for all
		for _, x := range rdList(m[k]) {
			if rdKind(d.follow(x)) != "null" {
				parts = append(parts, x)
				break
			}
		}
	}
	for _, x := range parts {
		in, ok := d.shape(x, path, sent, level, within)
		if !ok {
			break
		}
		if f.Type == "" || in.Type != "object" && f.Type == "object" && len(props) == 0 {
			f.Type = in.Type
		}
		f.Label, f.Format = firstNonEmpty(f.Label, in.Label), firstNonEmpty(f.Format, in.Format)
		if len(f.Enum) == 0 {
			f.Enum = in.Enum
		}
		for _, y := range in.Items {
			if !slices.ContainsFunc(f.Items, func(z SpecField) bool { return z.Path == y.Path }) {
				f.Items = append(f.Items, y)
			}
		}
	}
	switch f.Type {
	case "":
		f.Type = "string"
	case "list":
		if level < rdLevels && len(f.Items) == 0 {
			if in, ok := d.shape(m["items"], "", sent, level+1, within); ok && in.Type == "object" {
				f.Items = in.Items // the paths of the columns begin at the row
			}
		}
	case "object":
		for _, name := range rdKeys(props) {
			if name == "" || len(name) > 200 || strings.Contains(name, ".") { // a dot leads one level down
				continue
			}
			p := rdMap(props[name])
			if sent && p["readOnly"] == true || !sent && p["writeOnly"] == true {
				continue
			}
			full := name
			if path != "" {
				full = path + "." + name
			}
			if level >= rdLevels {
				d.cut = true
				break
			}
			x, ok := d.shape(p, full, sent, level+1, within)
			if !ok {
				break
			}
			x.Required = slices.Contains(need, name)
			if x.Type == "object" && len(x.Items) > 0 { // a group is told by what is in it
				for _, y := range x.Items {
					y.Required = y.Required && x.Required
					f.Items = append(f.Items, y)
				}
				continue
			}
			d.fields++
			f.Items = append(f.Items, x)
		}
	}
	for i := range f.Items { // what another part of allOf insists on
		if slices.Contains(need, f.Items[i].Path) {
			f.Items[i].Required = true
		}
	}
	return f, true
}

func rdKind(m map[string]any) string {
	k := rdText(m["type"])
	if l, ok := m["type"].([]any); ok { // 3.1: ["string", "null"]
		for _, x := range l {
			if k = rdText(x); k != "null" {
				break
			}
		}
	}
	switch k {
	case "array":
		return "list"
	case "string", "number", "integer", "boolean", "object", "null":
		return k
	}
	if m["properties"] != nil || m["additionalProperties"] != nil {
		return "object"
	}
	if m["items"] != nil {
		return "list"
	}
	return ""
}

// pickContent chooses what can be sent and read, JSON before a web form.
func pickContent(v any) (name, kind string, c map[string]any) {
	all := rdMap(v)
	for _, want := range []string{"json", "form", ""} {
		for _, k := range rdKeys(all) {
			t, _, _ := strings.Cut(strings.ToLower(k), ";")
			is := ""
			switch {
			case t == "application/json", strings.HasSuffix(t, "+json"), t == "*/*", t == "application/*":
				is = "json"
			case t == "application/x-www-form-urlencoded":
				is = "form"
			}
			if want == "" || is == want {
				return k, firstNonEmpty(is, "other"), rdMap(all[k])
			}
		}
	}
	return "", "", nil
}

func rdMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func rdText(v any) string        { s, _ := v.(string); return s }
func rdList(v any) []any         { l, _ := v.([]any); return l }

// rdValue is a value to choose; groups and lists cannot be chosen.
func rdValue(v any) string {
	switch v.(type) {
	case string, float64, bool:
		return spelled(v)
	}
	return ""
}

func rdTexts(v any) []string {
	var out []string
	for _, x := range rdList(v) {
		if s := rdText(x); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func firstOf(from ...any) any {
	for _, x := range from {
		if x != nil {
			return x
		}
	}
	return nil
}

func rdKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// rdWords is the first line of a description, as the name of a field.
func rdWords(v any) string {
	x := rdText(v)
	x, _, _ = strings.Cut(strings.TrimSpace(x[:min(len(x), 4000)]), "\n")
	return rdShort(x, 120)
}

func rdShort(x string, most int) string {
	if len(x) > 8*most {
		x = strings.ToValidUTF8(x[:8*most], "")
	}
	x = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, x))
	if r := []rune(x); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return x
}
