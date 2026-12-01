#!/usr/bin/env python3
"""Builds the Purchase Request sample pack (flows with diagram layout, forms,
screens, step bindings) into purchase-request.cmpack.

    python3 build.py          # writes flows/*.bpmn and ../purchase-request.cmpack
"""
import json, os, zipfile
from xml.sax.saxutils import escape

HERE = os.path.dirname(os.path.abspath(__file__))

def bpmn(pid, name, nodes, flows):
    """nodes: list of dict(id,type,name,x,y,[attrs],[inner]); flows: (id,src,tgt,[cond])"""
    size = {"startEvent": (36, 36), "endEvent": (36, 36), "exclusiveGateway": (50, 50),
            "parallelGateway": (50, 50), "boundaryEvent": (36, 36)}
    out = ['<?xml version="1.0" encoding="UTF-8"?>',
           '<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" '
           'xmlns:bpmndi="http://www.omg.org/spec/BPMN/20100524/DI" '
           'xmlns:dc="http://www.omg.org/spec/DD/20100524/DC" '
           'xmlns:di="http://www.omg.org/spec/DD/20100524/DI" '
           'xmlns:cm="http://enterprisex.io/schema/cm/1.0" '
           f'id="defs_{pid}" targetNamespace="http://enterprisex.io/cm/packs">',
           f'  <process id="{pid}" name="{escape(name)}" isExecutable="true">']
    for n in nodes:
        attrs = "".join(f' {k}="{escape(str(v))}"' for k, v in n.get("attrs", {}).items())
        inner = n.get("inner", "")
        out.append(f'    <{n["type"]} id="{n["id"]}" name="{escape(n.get("name",""))}"{attrs}>{inner}</{n["type"]}>')
    for f in flows:
        fid, s, t = f[:3]
        if len(f) > 3:
            out.append(f'    <sequenceFlow id="{fid}" sourceRef="{s}" targetRef="{t}"><conditionExpression>{escape(f[3])}</conditionExpression></sequenceFlow>')
        else:
            out.append(f'    <sequenceFlow id="{fid}" sourceRef="{s}" targetRef="{t}"/>')
    out.append('  </process>')
    out.append(f'  <bpmndi:BPMNDiagram id="dia_{pid}"><bpmndi:BPMNPlane id="plane_{pid}" bpmnElement="{pid}">')
    pos = {}
    for n in nodes:
        w, h = size.get(n["type"], (120, 80))
        x, y = n["x"], n["y"]
        if n["type"] in size and n["type"] != "boundaryEvent":
            x, y = x + (120 - w) // 2, y + (80 - h) // 2
        pos[n["id"]] = (x, y, w, h)
        gw = ' isMarkerVisible="true"' if n["type"] == "exclusiveGateway" else ""
        out.append(f'    <bpmndi:BPMNShape id="{n["id"]}_di" bpmnElement="{n["id"]}"{gw}><dc:Bounds x="{x}" y="{y}" width="{w}" height="{h}"/></bpmndi:BPMNShape>')
    for f in flows:
        fid, s, t = f[:3]
        sx, sy, sw, sh = pos[s]
        tx, ty, tw, th = pos[t]
        if tx > sx + sw - 1:
            a, b = (sx + sw, sy + sh // 2), (tx, ty + th // 2)
            pts = [a, b] if a[1] == b[1] else [a, ((a[0] + b[0]) // 2, a[1]), ((a[0] + b[0]) // 2, b[1]), b]
        else:  # loop back: go below
            a, b = (sx + sw // 2, sy + sh), (tx + tw // 2, ty + th)
            low = max(sy + sh, ty + th) + 40
            pts = [a, (a[0], low), (b[0], low), b]
        wp = "".join(f'<di:waypoint x="{x}" y="{y}"/>' for x, y in pts)
        out.append(f'    <bpmndi:BPMNEdge id="{fid}_di" bpmnElement="{fid}">{wp}</bpmndi:BPMNEdge>')
    out.append('  </bpmndi:BPMNPlane></bpmndi:BPMNDiagram>')
    out.append('</definitions>')
    return "\n".join(out) + "\n"

def task(i, name, x, y, role, form=None, sla=None, kind="userTask", **extra):
    a = {"cm:role": role}
    if form: a["cm:form"] = form
    if sla: a["cm:sla"] = sla
    a.update({f"cm:{k}": v for k, v in extra.items()})
    return {"id": i, "type": kind, "name": name, "x": x, "y": y, "attrs": a}

Y, D = 100, 170
main_nodes = [
    {"id": "start", "type": "startEvent", "name": "Purchase needed", "x": 0, "y": Y},
    task("request", "Prepare purchase request", D, Y, "requester", "purchase-request", "P3D"),
    dict(task("review", "Departments give opinions", 2*D, Y, "reviewer", "opinion-form", "P5D"),
         inner='<multiInstanceLoopCharacteristics cm:collection="reviewers" cm:elementVariable="reviewer"/>'),
    {"id": "review_reminder", "type": "boundaryEvent", "name": "Opinion due soon", "x": 2*D + 80, "y": Y + 62,
     "attrs": {"attachedToRef": "review", "cancelActivity": "false"},
     "inner": "<timerEventDefinition><timeDuration>P4D</timeDuration></timerEventDefinition>"},
    task("follow_up", "Follow up missing opinions", 2*D + 40, Y + 200, "requester", "note-form", "P1D"),
    {"id": "follow_end", "type": "endEvent", "name": "", "x": 3*D + 40, "y": Y + 200},
    task("approve", "Approve request", 3*D, Y, "approver", "approval-form", "P3D"),
    task("limit_check", "Check approval limit", 4*D, Y, "", kind="businessRuleTask", rule="approval-limit-check"),
    {"id": "gw_limit", "type": "exclusiveGateway", "name": "Within limit?", "x": 5*D, "y": Y, "attrs": {"default": "f_over"}},
    task("revise", "Revise request", 5*D, Y + 200, "requester", "approval-form", "P2D"),
    task("purchase", "Purchase", 6*D, Y, "procurement", "purchase-order", "P14D"),
    task("receive", "Inspect delivery", 7*D, Y, "requester", "receive-form", "P7D"),
    {"id": "accounting", "type": "manualTask", "name": "Record in accounts", "x": 8*D, "y": Y,
     "attrs": {"cm:role": "finance", "cm:form": "accounting-form"}},
    {"id": "end", "type": "endEvent", "name": "Request closed", "x": 9*D, "y": Y},
    {"id": "withdrawn", "type": "manualTask", "name": "Record withdrawal", "x": 7*D, "y": Y + 200,
     "attrs": {"cm:role": "requester", "cm:form": "note-form"}},
    {"id": "withdrawn_end", "type": "endEvent", "name": "Request withdrawn", "x": 8*D, "y": Y + 200},
]
main_flows = [
    ("f1", "start", "request"), ("f2", "request", "review"), ("f3", "review", "approve"),
    ("f4", "approve", "limit_check"), ("f5", "limit_check", "gw_limit"),
    ("f_ok", "gw_limit", "purchase", "${withinLimit == true}"), ("f_over", "gw_limit", "revise"),
    ("f6", "revise", "limit_check"), ("f7", "purchase", "receive"), ("f8", "receive", "accounting"),
    ("f9", "accounting", "end"), ("f10", "review_reminder", "follow_up"), ("f11", "follow_up", "follow_end"),
    ("f12", "withdrawn", "withdrawn_end"),
]
sup_nodes = [
    {"id": "start", "type": "startEvent", "name": "Urgent need", "x": 0, "y": Y},
    task("justification", "Give the reason for urgency", D, Y, "requester", "urgent-request", "P1D"),
    task("limit_check", "Check approval limit", 2*D, Y, "", kind="businessRuleTask", rule="approval-limit-check"),
    {"id": "gw_limit", "type": "exclusiveGateway", "name": "Within limit?", "x": 3*D, "y": Y, "attrs": {"default": "s_no"}},
    {"id": "rejected", "type": "endEvent", "name": "Not approved", "x": 3*D, "y": Y + 200},
    task("approve", "Urgent approval", 4*D, Y, "approver", "approval-form", "PT8H"),
    task("purchase", "Purchase", 5*D, Y, "procurement", "purchase-order", "P3D"),
    {"id": "end", "type": "endEvent", "name": "Request closed", "x": 6*D, "y": Y},
]
sup_flows = [
    ("s1", "start", "justification"), ("s2", "justification", "limit_check"), ("s3", "limit_check", "gw_limit"),
    ("s_yes", "gw_limit", "approve", "${withinLimit == true}"), ("s_no", "gw_limit", "rejected"),
    ("s4", "approve", "purchase"), ("s5", "purchase", "end"),
]

def F(key, label, type_, **kw):
    d = {"key": key, "label": label, "type": type_}
    d.update(kw)
    return d

forms = {
    "purchase-request": ("Purchase request", [
        F("amount", "Amount (THB)", "money", required=True, min=0),
        F("reviewers", "Departments to give opinions", "multiselect", required=True, source="org"),
        F("items", "Items", "table", columns=[F("item", "Items", "text"), F("qty", "Quantity", "number"), F("price", "Price", "money")]),
        F("attachments", "Attachments", "file")]),
    "opinion-form": ("Department opinion", [
        F("reviewer", "Department", "display"),
        F("opinion", "Opinion", "radio", required=True, options=[{"value": "agree", "label": "Agree"}, {"value": "disagree", "label": "Disagree"}]),
        F("comment", "Note", "textarea")]),
    "approval-form": ("Purchase approval", [
        F("approvedAmount", "Approved amount (THB)", "money", required=True, min=0),
        F("reason", "Reason for reducing", "textarea", visibleIf="approvedAmount < amount"),
        F("remark", "Approver's comment", "textarea", required=True)]),
    "purchase-order": ("Purchase order", [
        F("poNumber", "PO number", "text", required=True),
        F("vendor", "Vendor", "text", required=True),
        F("poDate", "Order date", "date", required=True)]),
    "receive-form": ("Inspect delivery", [
        F("result", "Inspection result", "radio", required=True, options=[{"value": "accepted", "label": "Complete"}, {"value": "partial", "label": "Incomplete"}]),
        F("receiveDate", "Inspection date", "date", required=True)]),
    "accounting-form": ("Record in accounts", [
        F("voucher", "Voucher number", "text", required=True),
        F("postDate", "Posting date", "date", required=True)]),
    "urgent-request": ("Urgent purchase request", [
        F("amount", "Amount (THB)", "money", required=True, min=0),
        F("necessity", "Reason for urgency", "textarea", required=True)]),
    "note-form": ("Follow-up note", [F("note", "Note", "textarea", required=True)]),
    "details-form": ("Edit request details", [
        F("priority", "Priority", "radio", required=True, options=[{"value": "normal", "label": "Normal"}, {"value": "urgent", "label": "Urgent"}]),
        F("note", "Note", "textarea")]),
    "withdraw-form": ("Withdraw request", [F("withdrawReason", "Reason for withdrawal", "textarea", required=True)]),
    "sub-request-form": ("Urgent sub-request", [F("title", "Sub-request title", "text", required=True)]),
}

screens = {
    "task-standard": {"name": "Standard task page", "kind": "task", "layout": {"rows": [
        {"cols": [{"width": 8, "widget": "form"}, {"width": 4, "widget": "caseInfo"}]},
        {"cols": [{"width": 6, "widget": "attachments"}, {"width": 6, "widget": "history"}]}]}},
    "task-approval": {"name": "Approval page", "kind": "task", "roles": ["approver"], "layout": {"rows": [
        {"cols": [{"width": 12, "widget": "caseInfo"}]},
        {"cols": [{"width": 7, "widget": "form"}, {"width": 5, "widget": "relatedCases"}]},
        {"cols": [{"width": 12, "widget": "history"}]}]}},
    "case-overview": {"name": "Case overview", "kind": "case", "layout": {"rows": [
        {"cols": [{"width": 12, "widget": "caseInfo"}]},
        {"cols": [{"width": 12, "widget": "flow"}]},
        {"cols": [{"width": 6, "widget": "subCases"}, {"width": 6, "widget": "history"}]}]}},
}

bindings_main = [
    {"nodeId": "approve", "ui": "form", "formKey": "approval-form", "screenKey": "task-approval"},
    {"nodeId": "revise", "ui": "form", "formKey": "approval-form", "screenKey": "task-approval"},
    {"nodeId": "accounting", "ui": "form", "formKey": "accounting-form", "screenKey": "task-standard"},
]

model_main = {
    "stages": [
        {"key": "request", "name": "Request", "kind": "primary", "steps": ["request"]},
        {"key": "review", "name": "Opinions", "kind": "primary", "sla": "P7D",
         "steps": ["review", "review_reminder", "follow_up", "follow_end"]},
        {"key": "approval", "name": "Approval", "kind": "primary", "sla": "P5D",
         "steps": ["approve", "limit_check", "gw_limit", "revise"]},
        {"key": "fulfilment", "name": "Purchase and delivery", "kind": "primary", "steps": ["purchase", "receive", "accounting"]},
        {"key": "withdrawn", "name": "Withdraw request", "kind": "alternate", "entry": "withdrawn", "steps": ["withdrawn"]},
        {"key": "closed", "name": "Closed", "kind": "resolution", "steps": ["end", "withdrawn_end"]},
    ],
    "data": [
        {"key": "amount", "label": "Requested amount", "type": "money", "required": True, "summary": True, "searchable": True},
        {"key": "vat", "label": "VAT", "type": "money", "calc": "amount != nil ? amount * 0.07 : nil"},
        {"key": "total", "label": "Total", "type": "money", "calc": "amount != nil ? amount + vat : nil", "summary": True},
        {"key": "reviewers", "label": "Reviewing departments", "type": "list"},
        {"key": "priority", "label": "Priority", "type": "enum", "summary": True,
         "options": [{"value": "normal", "label": "Normal"}, {"value": "urgent", "label": "Urgent"}]},
        {"key": "approvedAmount", "label": "Approved amount", "type": "money", "requiredIn": ["fulfilment"], "required": True},
        {"key": "withinLimit", "label": "Within approval limit", "type": "boolean"},
        {"key": "poNumber", "label": "PO number", "type": "text", "searchable": True},
        {"key": "vendor", "label": "Vendor", "type": "text", "searchable": True},
    ],
    "rules": [
        {"when": "approvedAmount != nil && amount != nil", "check": "approvedAmount <= amount",
         "message": "The approved amount cannot be more than the requested amount"},
    ],
    "actions": [
        {"key": "update-details", "label": "Edit details", "kind": "update", "formKey": "details-form",
         "stages": ["request", "review", "approval"]},
        {"key": "withdraw", "label": "Withdraw request", "kind": "stage", "target": "withdrawn", "formKey": "withdraw-form",
         "stages": ["request", "review", "approval"], "roles": ["requester"], "confirm": True},
        {"key": "sub-request", "label": "Open urgent sub-request", "kind": "child", "target": "purchase-request-urgent",
         "formKey": "sub-request-form", "stages": ["approval", "fulfilment"], "pass": ["amount"]},
    ],
}
model_urgent = {
    "stages": [
        {"key": "request", "name": "Request", "kind": "primary", "steps": ["justification", "limit_check", "gw_limit"]},
        {"key": "approval", "name": "Approval", "kind": "primary", "steps": ["approve"]},
        {"key": "fulfilment", "name": "Purchase", "kind": "primary", "steps": ["purchase"]},
        {"key": "closed", "name": "Closed", "kind": "resolution", "steps": ["end", "rejected"]},
    ],
    "data": [{"key": "amount", "label": "Amount", "type": "money", "required": True, "summary": True}],
    "actions": [],
}

def main():
    os.makedirs(os.path.join(HERE, "flows"), exist_ok=True)
    files = {
        "flows/purchase-request.bpmn": bpmn("purchase_request", "Purchase request", main_nodes, main_flows),
        "flows/purchase-request-urgent.bpmn": bpmn("purchase_request_urgent", "Urgent purchase request", sup_nodes, sup_flows),
        "bindings/purchase-request.json": json.dumps(bindings_main, ensure_ascii=False, indent=2),
        "models/purchase-request.json": json.dumps(model_main, ensure_ascii=False, indent=2),
        "models/purchase-request-urgent.json": json.dumps(model_urgent, ensure_ascii=False, indent=2),
    }
    for k, (name, fields) in forms.items():
        files[f"forms/{k}.json"] = json.dumps({"key": k, "name": name, "schema": {"fields": fields}}, ensure_ascii=False, indent=2)
    for k, s in screens.items():
        files[f"screens/{k}.json"] = json.dumps(dict(key=k, **s), ensure_ascii=False, indent=2)
    files["manifest.json"] = json.dumps({
        "name": "Purchase Request Sample", "version": "1.0.0",
        "processes": [
            {"key": "purchase-request", "name": "Purchase request", "category": "procurement",
             "bpmn": "flows/purchase-request.bpmn", "bindings": "bindings/purchase-request.json",
             "model": "models/purchase-request.json"},
            {"key": "purchase-request-urgent", "name": "Urgent purchase request", "category": "procurement",
             "parentKey": "purchase-request", "bpmn": "flows/purchase-request-urgent.bpmn",
             "model": "models/purchase-request-urgent.json"}],
        "forms": ["forms/*.json"], "screens": ["screens/*.json"]}, ensure_ascii=False, indent=2)
    for name, body in files.items():
        p = os.path.join(HERE, name)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "w", encoding="utf-8") as f:
            f.write(body)
    out = os.path.join(HERE, "..", "purchase-request.cmpack")
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        for name in sorted(files):
            z.write(os.path.join(HERE, name), name)
    print("wrote", os.path.normpath(out))

if __name__ == "__main__":
    main()
