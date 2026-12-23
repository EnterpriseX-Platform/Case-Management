"""Small words to write a module with: forms, stages, dashboards, files."""
import json, os, pathlib, shutil, subprocess

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent                 # backend/internal/starters
BACKEND = ROOT.parent.parent


def T(th, en): return {"th": th, "en": en}


def opts(*pairs):
    """("value", "label"[, colour "1".."8"]) ..."""
    return [dict(value=p[0], label=p[1], **({"color": p[2]} if len(p) > 2 else {})) for p in pairs]


def F(key, label, type="text", *choices, **kw):
    f = {"key": key, "label": label, "type": type}
    if choices:
        f["options"] = opts(*choices)
    if kw.pop("req", False):
        f["required"] = True
    f.update(kw)
    return f


def sec(key, label, help=None): return F(key, label, "section", **({"help": help} if help else {}))
def note(key, text): return {"key": key, "label": "", "type": "note", "text": text}


def show(f, *rules):
    """Shown only when all rules hold: (field, op, value)."""
    f["show"] = {"rules": [dict(field=r[0], op=r[1], **({"value": r[2]} if len(r) > 2 else {})) for r in rules]}
    out = []
    for r in rules:
        k, op = r[0], r[1]
        if op in ("empty", "filled"):
            out.append(f'({k} ?? "") {"==" if op == "empty" else "!="} ""')
        elif op == "has":
            out.append(f'{json.dumps(r[2])} in ({k} ?? [])')
        else:
            out.append(f'{k} {"==" if op == "eq" else "!="} {json.dumps(r[2])}')
    f["visibleIf"] = " && ".join(out)
    return f


def rule(field, op, value=None): return {"field": field, "op": op, **({"value": value} if value is not None else {})}
def count(label="จำนวน", **kw): return {"label": label, "agg": "count", **kw}


def cases(id, th, en, types, cols, **kw):
    """A list of cases of an app: of one case type, or of several with a comma."""
    return dict(id=id, name=th, nameEn=en, columns=cols, filters=[rule("processKey", "in" if "," in types else "eq", types), *kw.pop("where", [])], **kw)


def flows(modules):
    """The flow, the stages and the steps of every case type, as the stages designer makes them."""
    ask = [{"Key": t["key"], "Name": t["name"], "Lifecycle": {"stages": t["stages"]}} for m in modules for t in m.types]
    tool = [os.environ["FLOW1"]] if os.environ.get("FLOW1") else ["go", "run", "./internal/starters/build/flow1"]  # FLOW1: the tool, built before
    return json.loads(subprocess.run(tool, cwd=BACKEND, input=json.dumps(ask), text=True, check=True, stdout=subprocess.PIPE).stdout)


class Module:
    def __init__(self, key): self.key, self.forms, self.types, self.files = key, [], [], {}

    def form(self, key, name, fields, layout=None):
        s = {"fields": fields}
        if layout:
            s["layout"] = layout
        self.files[f"forms/{key}.json"] = {"key": key, "name": name, "schema": s}

    def type(self, key, name, category, prefix, stages, model, bindings=None):
        self.types.append(dict(key=key, name=name, category=category, prefix=prefix, stages=stages, model=model, bindings=bindings or {}))

    def page(self, key, name, rows): self.files[f"screens/{key}.json"] = {"key": key, "name": name, "kind": "portal", "layout": {"rows": [{"cols": r} for r in rows]}}
    def dashboard(self, key, name, widgets, **kw): self.files[f"dashboards/{key}.json"] = {"name": name, "widgets": widgets, **kw}
    def report(self, key, name, **kw): self.files[f"reports/{key}.json"] = {"name": name, **kw}
    def list(self, key, name, columns, entries, note=""): self.files[f"lists/{key}.json"] = {"key": key, "name": name, "note": note, "columns": columns, "entries": entries}
    def app(self, content): self.files["app.json"] = {"key": self.key, "content": content}
    def starter(self, **kw): self.files["starter.json"] = {"key": self.key, **kw}

    def write(self, got):
        files = dict(self.files)
        procs = []
        for t in self.types:
            k, g = t["key"], got[t["key"]]
            more = dict(t["bindings"])
            for b in g["bindings"]:
                b.pop("versionId", None)
                add = more.pop(b["nodeId"], {})
                if b.get("route") and add.get("route"):
                    add = {**add, "route": {**b["route"], **add["route"]}}
                b.update(add)
            assert not more, f"{k}: no such step {list(more)}"
            files[f"flows/{k}.bpmn"] = g["bpmn"]
            files[f"models/{k}.json"] = {"stages": g["stages"], "lifecycle": {"stages": t["stages"]}, **t["model"]}
            files[f"bindings/{k}.json"] = g["bindings"]
            procs.append({"key": k, "name": t["name"], "category": t["category"], "numberPrefix": t["prefix"], "bpmn": f"flows/{k}.bpmn", "bindings": f"bindings/{k}.json", "model": f"models/{k}.json"})
        st = files["starter.json"]
        files["manifest.json"] = {"name": st["title"]["th"], "version": st["version"], "app": "app.json", "processes": procs,
                                  **{x: [f"{x}/*.json"] for x in ("forms", "screens", "dashboards", "lists", "reports") if any(n.startswith(x + "/") for n in files)}}
        out = ROOT / self.key
        if (out / "starter.json").exists():   # written here before: nothing of an earlier run stays behind
            shutil.rmtree(out)
        for name, data in files.items():
            p = out / name
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(data if isinstance(data, str) else json.dumps(data, ensure_ascii=False, indent=1) + "\n", encoding="utf-8")
        print(self.key, len(files), "files")
