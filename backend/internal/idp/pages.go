package idp

import (
	"html/template"
	"net/http"
)

type pageData struct {
	Product string
	Title   string
	App     string
	Action  string
	Token   string
	Email   string
	Problem string
	Done    string
	Code    bool
	Change  bool
	Forgot  bool
	Reset   string // where to go with a forgotten password
	Methods []string
	Orgs    []Org
}

// The provider's pages: server-rendered, no script, the system's sign-in look.
var pageTpl = template.Must(template.New("p").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}} · {{.Product}}</title>
<style>
:root{--bg:#f4f4f4;--layer:#fff;--text:#161616;--muted:#525252;--field:#f4f4f4;--line:#8d8d8d;--blue:#0f62fe;--blue-h:#0050e6;--err:#da1e28;--ok:#24a148}
@media (prefers-color-scheme:dark){:root{--bg:#161616;--layer:#262626;--text:#f4f4f4;--muted:#c6c6c6;--field:#393939;--line:#6f6f6f;--blue:#4589ff;--blue-h:#78a9ff}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font:400 14px/20px "IBM Plex Sans",system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:400px;margin:0 auto;min-height:100vh;display:flex;flex-direction:column;justify-content:center;padding:48px 16px}
.brand{font-size:18px;line-height:28px;margin:0 0 20px;display:flex;align-items:center;gap:10px;font-weight:600}.app{color:var(--muted);margin:0 0 24px}
.card{background:var(--layer);padding:24px 24px 28px}
h1{font-size:20px;font-weight:400;line-height:28px;margin:0 0 20px}
label{display:block;font-size:12px;letter-spacing:.32px;color:var(--muted);margin:0 0 6px}
input,select{width:100%;height:40px;border:0;border-bottom:1px solid var(--line);background:var(--field);color:var(--text);padding:0 12px;font:inherit;margin:0 0 20px;border-radius:0}
input:focus{outline:2px solid var(--blue);outline-offset:-2px}
button{width:100%;height:48px;border:0;background:var(--blue);color:#fff;font:inherit;text-align:left;padding:0 16px;cursor:pointer}
button:hover{background:var(--blue-h)}
.more{margin:20px 0 0}.more a{color:var(--blue)}
.err{color:var(--err);margin:0 0 16px}.done{margin:0}
.alt{display:flex;gap:16px;flex-wrap:wrap;margin:0 0 20px}.alt label{display:flex;gap:6px;align-items:center;font-size:14px;color:var(--text);letter-spacing:0;margin:0}
.alt input{width:auto;height:auto;margin:0}
</style></head><body><main>
<p class="brand"><svg width="32" height="32" viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" rx="6" fill="#0f62fe"/><path d="M6 10h7l4 6-4 6H6l4-6z" fill="#fff"/><path d="M16 10h6l4 6-4 6h-6l4-6z" fill="#fff" fill-opacity=".55"/></svg>{{.Product}}</p>
{{if .App}}<p class="app">After you sign in you go back to {{.App}}</p>{{end}}
<div class="card">
<h1>{{.Title}}</h1>
{{if .Problem}}<p class="err">{{.Problem}}</p>{{end}}
{{if .Done}}<p class="done">{{.Done}}</p>{{end}}
{{if .Action}}<form method="post" action="{{.Action}}">
<input type="hidden" name="t" value="{{.Token}}">
{{if .Change}}
<p class="app">{{.Email}}</p>
<label for="current">Current password</label><input id="current" name="current" type="password" autocomplete="current-password" required autofocus>
<label for="password">New password</label><input id="password" name="password" type="password" autocomplete="new-password" required>
<label for="again">New password again</label><input id="again" name="again" type="password" autocomplete="new-password" required>
{{else if .Forgot}}
<label for="email">E-mail</label><input id="email" name="email" type="email" autocomplete="username" required autofocus>
{{else if .Code}}
<p class="app">{{.Email}}</p>
{{if gt (len .Methods) 1}}<div class="alt">{{range $i, $m := .Methods}}<label><input type="radio" name="method" value="{{$m}}"{{if eq $i 0}} checked{{end}}>{{if eq $m "totp"}}Authenticator app{{else if eq $m "email"}}Code by e-mail{{else}}Recovery code{{end}}</label>{{end}}</div>{{end}}
<label for="code">Code</label><input id="code" name="code" inputmode="numeric" autocomplete="one-time-code" required autofocus>
{{else}}
{{if .Orgs}}<label for="org">Organisation</label><select id="org" name="org" required>{{range .Orgs}}<option value="{{.Key}}">{{if .Name}}{{.Name}}{{else}}{{.Key}}{{end}}</option>{{end}}</select>{{end}}
<label for="email">E-mail</label><input id="email" name="email" type="email" autocomplete="username" value="{{.Email}}" required{{if not .Email}} autofocus{{end}}>
<label for="password">Password</label><input id="password" name="password" type="password" autocomplete="current-password" required{{if .Email}} autofocus{{end}}>
{{end}}
<button type="submit">{{if .Change}}Save and continue{{else if .Forgot}}Send the link{{else if .Code}}Confirm{{else}}Sign in{{end}}</button>
</form>{{end}}
{{if .Reset}}<p class="more"><a href="{{.Reset}}">Forgot your password?</a></p>{{end}}
</div></main></body></html>`))

func (p *Provider) page(w http.ResponseWriter, code int, d pageData) {
	d.Product = p.cfg.Product
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = pageTpl.Execute(w, d)
}
