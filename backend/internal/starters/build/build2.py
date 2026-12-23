#!/usr/bin/env python3
"""Writes the modules monitor, filehub and portal.

    python3 internal/starters/build/build2.py            (in backend/)

The stages are written the way the builder's screens keep them (lifecycle).
flows2.go next to this file asks the platform for the drawing, the stages and
the steps that belong to them, so a module opens in the same editor as a case
type somebody made by hand. Everything is ordinary data: edit the folders by
the screens' own export just as well.
"""
import json
import os
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)


def T(th, en):
    return {"th": th, "en": en}


# ---------------------------------------------------------------- questions

def F(key, label, type="text", req=False, **kw):
    f = {"key": key, "label": label, "type": type}
    if req:
        f["required"] = True
    f.update(kw)
    return f


def text(key, label, req=False, **kw):
    kw.setdefault("maxLen", 250)
    return F(key, label, "text", req, **kw)


def area(key, label, req=False, **kw):
    kw.setdefault("maxLen", 4000)
    return F(key, label, "textarea", req, **kw)


def date(key, label, req=False, **kw):
    kw.setdefault("width", 6)
    return F(key, label, "date", req, **kw)


def number(key, label, req=False, **kw):
    kw.setdefault("width", 6)
    return F(key, label, "number", req, **kw)


def choice(key, label, options, req=True, type="radio", **kw):
    return F(key, label, type, req, options=[{"value": v, "label": l} for v, l in options], **kw)


def pick(key, label, lst, req=True, fill=None, **kw):
    src = {"list": lst}
    if fill:
        src["fill"] = fill
    return F(key, label, "select", req, **{"from": src}, **kw)


def file(key, label, req=False, **kw):
    kw.setdefault("accept", ["image", "pdf", "word", "sheet"])
    kw.setdefault("maxMB", 20)
    return F(key, label, "file", req, **kw)


def section(key, label, **kw):
    return F(key, label, "section", **kw)


def when(field, key, value):
    """The question is asked only when another one has this answer."""
    lit = json.dumps(value, ensure_ascii=False)
    field["show"] = {"rules": [{"field": key, "op": "eq", "value": value}]}
    field["visibleIf"] = f"{key} == {lit}"
    return field


# ---------------------------------------------------------------- a module

class Module:
    def __init__(self, key, order, title, about, built_in, notes, version="1.0.0"):
        self.key = key
        self.starter = {"key": key, "order": order, "title": title, "about": about,
                        "builtIn": built_in, "notes": notes, "version": version}
        self.dir = os.path.join(ROOT, key)
        self.types, self.forms, self.lists, self.screens, self.dashboards, self.reports = [], {}, [], [], {}, {}
        self.app = None

    def form(self, key, name, fields, layout="sections"):
        assert key.startswith(self.key + "-"), key
        self.forms[key] = {"key": key, "name": name, "schema": {"fields": fields, "layout": layout}}
        return key

    def list(self, key, name, note, entries, columns=()):
        """entries: (code, label[, {column: value}])"""
        out = []
        for e in entries:
            x = {"code": e[0], "label": e[1]}
            if len(e) > 2:
                x["values"] = e[2]
            out.append(x)
        l = {"key": key, "name": name, "note": note, "entries": out}
        if columns:
            l["columns"] = list(columns)
        self.lists.append(l)
        return key

    def case_type(self, key, name, prefix, stages, number=None, extras=None, office=None, worked_out=(), **model):
        """extras: what a step has beyond the stages (reminders); office: marks
        the office puts on answers {key: {searchable, summary, personal}};
        worked_out: values no form asks (case data with a formula)."""
        assert key.startswith(self.key + "-"), key
        self.types.append({"key": key, "name": name, "prefix": prefix, "number": number, "stages": stages,
                           "extras": extras or {}, "office": office or {}, "worked_out": list(worked_out), "model": model})

    def write(self):
        if os.path.isdir(self.dir):
            shutil.rmtree(self.dir)

        def put(path, x):
            p = os.path.join(self.dir, path)
            os.makedirs(os.path.dirname(p), exist_ok=True)
            with open(p, "w", encoding="utf-8") as f:
                json.dump(x, f, ensure_ascii=False, indent=1)
                f.write("\n")

        man = {"name": self.starter["title"]["th"], "version": self.starter["version"], "app": "app.json", "processes": [],
               "forms": ["forms/*.json"], "screens": ["screens/*.json"], "dashboards": ["dashboards/*.json"],
               "lists": ["lists/*.json"], "reports": ["reports/*.json"]}
        for t in self.types:
            k = t["key"]
            p = {"key": k, "name": t["name"], "category": self.starter["title"]["th"], "numberPrefix": t["prefix"],
                 "bpmn": f"flows/{k}.bpmn", "bindings": f"bindings/{k}.json", "model": f"models/{k}.json"}
            if t["number"]:
                p["number"] = t["number"]
            man["processes"].append(p)
            used = []
            for s in [s for st in t["stages"] for s in st["steps"]]:
                if s.get("form") and s["form"] not in used:
                    used.append(s["form"])
            for a in t["model"].get("actions", []):
                if a.get("formKey") and a["formKey"] not in used:
                    used.append(a["formKey"])
            asked = {}
            for f in used:
                for fd in self.forms[f]["schema"]["fields"]:
                    asked.setdefault(fd["key"], (f, fd))
            data = list(t["worked_out"])
            for fk, marks in t["office"].items():
                f, fd = asked[fk]
                kind = {"textarea": "longtext", "radio": "enum", "select": "enum"}.get(fd["type"], fd["type"])
                d = {"key": fk, "label": fd["label"], "type": kind, "form": f}
                for c in ("options", "from"):
                    if c in fd:
                        d[c] = fd[c]
                d.update(marks)
                data.append(d)
            model = {"stages": [], "data": data, "actions": [], "lifecycle": {"stages": t["stages"]}}
            model.update(t["model"])
            put(f"models/{k}.json", model)
            put(f"bindings/{k}.json", [{"nodeId": n.replace("-", "_"), **x} for n, x in t["extras"].items()])
        put("manifest.json", man)
        put("starter.json", self.starter)
        put("app.json", {"key": self.key, "content": self.app})
        for k, f in self.forms.items():
            put(f"forms/{k}.json", f)
        for l in self.lists:
            put(f"lists/{l['key']}.json", l)
        for s in self.screens:
            put(f"screens/{s['key']}.json", s)
        for k, d in self.dashboards.items():
            for i, w in enumerate(d["widgets"]):
                w["id"] = f"p{i + 1}"
            put(f"dashboards/{k}.json", d)
        for k, r in self.reports.items():
            put(f"reports/{k}.json", r)


def stage(key, name, *steps, kind="primary", color=None, public=None, sla=None):
    s = {"key": key, "name": name, "kind": kind, "steps": list(steps)}
    if color:
        s["color"] = color
    if public:
        s["publicName"] = public
    if sla:
        s["sla"] = sla
    return s


def step(key, name, kind="task", role=None, form=None, **kw):
    s = {"key": key, "name": name, "kind": kind}
    if role:
        s["role"] = role
    if form:
        s["form"] = form
    s.update(kw)
    return s


def rule(cond, check, message):
    return {"when": cond, "check": check, "message": message}


def reason_when_no(decision, field, message):
    return rule(f"{decision} == false", f'trim(string({field} ?? "")) != ""', message)


def filled_when_yes(decision, fields, message):
    """Asked of who says yes and not of the form: a refusal has nothing to put there."""
    return rule(f"{decision} == true", " && ".join(f'trim(string({f} ?? "")) != ""' for f in fields), message)


def eq(field, value):
    return {"field": field, "op": "eq", "value": value}


def cond(field, op, value=""):
    return {"field": field, "op": op, "value": ",".join(value) if isinstance(value, (list, tuple)) else str(value)}


def m(label, agg="count", field=None, **kw):
    x = {"label": label, "agg": agg}
    if field:
        x["field"] = field
    x.update(kw)
    return x


def row(*cols, **kw):
    kw.setdefault("ground", "plain")
    return {**kw, "cols": list(cols)}


def block(widget, width=12, **kw):
    return {"widget": widget, "width": width, **kw}


def page(key, name, *rows):
    return {"key": key, "name": name, "kind": "portal", "layout": {"rows": list(rows)}}


def menu(key, th, en, kind, ref=None, roles=None, group=None, count=None):
    x = {"key": key, "label": T(th, en), "kind": kind, "group": group or T("", "")}
    if ref:
        x["ref"] = ref
    if roles:
        x["roles"] = roles
    if count:
        x["count"] = count
    return x


def notice(what):
    """A draft of the privacy notice: the organisation completes it."""
    return {"title": T("ร่างประกาศความเป็นส่วนตัว (ยังไม่สมบูรณ์)", "Draft privacy notice (to be completed)"),
            "body": T(
                "ร่างนี้เป็นเพียงตัวอย่าง หน่วยงานต้องตรวจและเติมส่วนที่อยู่ในวงเล็บเหลี่ยมก่อนเปิดใช้งาน\n\n"
                f"[ชื่อหน่วยงาน] เก็บข้อมูลของท่านเท่าที่จำเป็นเพื่อ{what[0]} โดยอาศัยฐานทางกฎหมาย [ระบุฐานตามพระราชบัญญัติคุ้มครองข้อมูลส่วนบุคคล พ.ศ. 2562]\n\n"
                "ข้อมูลเก็บไว้ [ระบุระยะเวลา] และเปิดเผยเฉพาะ [ระบุผู้รับข้อมูล]\n\n"
                "ท่านขอดู ขอแก้ไข หรือใช้สิทธิอื่นตามกฎหมายได้ที่ [ชื่อเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล โทรศัพท์ อีเมล]",
                "This draft is only an example. The organisation has to check it and complete the parts in square brackets before use.\n\n"
                f"[Name of the organisation] keeps your data only as far as needed to {what[1]}, on the legal basis of [state the basis under the Personal Data Protection Act B.E. 2562].\n\n"
                "The data is kept for [state how long] and is disclosed only to [state who receives it].\n\n"
                "You may ask to see or correct your data, or use your other rights, at [name, telephone and e-mail of the data protection officer].")}


sys.path.insert(0, HERE)


def main():
    import build2_monitor
    import build2_filehub
    import build2_portal
    keys = []
    for mod in (build2_monitor, build2_filehub, build2_portal):
        x = mod.make(sys.modules["__main__"])
        x.write()
        keys.append(x.key)
    draw = [os.environ["FLOWS"]] if os.environ.get("FLOWS") else ["go", "run", "./internal/starters/build/flows2.go"]  # FLOWS: it, built before
    subprocess.run([*draw, *keys], cwd=os.path.dirname(os.path.dirname(ROOT)), check=True)


if __name__ == "__main__":
    sys.dont_write_bytecode = True
    main()
