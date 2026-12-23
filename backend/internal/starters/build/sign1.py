"""Module sign: a document goes to those who sign it. Signing is an approval
step that asks for the password (or the second factor) once more; who, when
and what is in the audit chain. It is no certificate-based signature, and the
module says so wherever somebody could think it is."""
from kit1 import *

m = Module("sign")
REMIND = [{"at": "deadline", "do": "notify", "target": "assignee", "wait": "P1D", "before": True}, {"at": "deadline", "do": "notify", "target": "assignee", "every": "P1D", "times": 5}]
KIND = (("memo", "บันทึกข้อความ"), ("order", "คำสั่งหรือประกาศ"), ("contract", "สัญญาหรือข้อตกลง"), ("minutes", "รายงานการประชุม"), ("form", "แบบฟอร์มหรือใบรับรอง"), ("other", "เอกสารอื่น"))
LIMIT = "ลายมือชื่ออิเล็กทรอนิกส์ภายในระบบ ยืนยันตัวผู้ลงนามด้วยรหัสผ่านหรือรหัสยืนยันอีกครั้ง และเก็บหลักฐานในบันทึกการใช้งาน **ไม่ใช่ลายมือชื่อดิจิทัลที่ใช้ใบรับรอง (PKI)** และไม่ได้ฝังลายเซ็นลงในไฟล์ PDF"

m.form("sign-send", "ส่งเอกสารให้ลงนาม", [
    sec("s1", "เอกสาร"),
    F("subject", "ชื่อเอกสาร", req=True, maxLen=200),
    F("kind", "ชนิดเอกสาร", "select", *KIND, req=True, width=6),
    F("refNo", "เลขที่เอกสาร", width=6, help="ถ้ามี"),
    F("files", "ไฟล์ที่ให้ลงนาม", "file", req=True, accept=["pdf"], maxMB=30, max=5, help="ไฟล์ PDF ที่แก้ไขเสร็จแล้ว ถ้าเปลี่ยนไฟล์หลังมีผู้ลงนาม ทุกคนต้องลงนามใหม่"),
    F("message", "ข้อความถึงผู้ลงนาม", "textarea", help="เช่น ขอให้ตรวจข้อใดเป็นพิเศษ"),
    sec("s2", "ผู้ลงนาม", "ผู้ลงนามต้องมีบัญชีในระบบ คนที่อยู่ลำดับเดียวกันได้รับพร้อมกัน ลำดับถัดไปได้รับเมื่อลำดับก่อนหน้าลงนามครบ"),
    F("signers", "ผู้ลงนาม", "table", req=True, rowNo=True, columns=[
        F("person", "ผู้ลงนาม", "user", req=True), F("post", "ลงนามในฐานะ", req=True), F("turn", "ลำดับ", "select", ("1", "ลำดับที่ 1"), ("2", "ลำดับที่ 2"), ("3", "ลำดับที่ 3"), req=True)]),
    F("due", "ต้องการให้ลงนามครบภายใน", "date", req=True, notBefore="today", width=6),
    note("limit", LIMIT),
])
m.form("sign-sign", "ลงนาม", [
    note("how", "อ่านไฟล์ด้านบนให้ครบก่อน กด **อนุมัติ** เพื่อลงนาม กด **ไม่อนุมัติ** เมื่อเอกสารต้องแก้หรือเมื่อปฏิเสธ เรื่องจะกลับไปที่ผู้ส่ง ระบบจะขอให้ยืนยันตัวตนอีกครั้งก่อนบันทึก\n\n" + LIMIT),
    F("noKind", "ถ้าไม่อนุมัติ ต้องการอะไร", "radio", ("fix", "ให้แก้เอกสารแล้วส่งใหม่"), ("refuse", "ปฏิเสธลงนาม"), help="ตอบเมื่อจะกดไม่อนุมัติเท่านั้น"),
    F("signNote", "ความเห็น", "textarea", help="ต้องเขียนเหตุผลเมื่อไม่อนุมัติ"),
])
m.form("sign-receive", "รับเอกสารที่ลงนามครบ", [
    F("filedAt", "เก็บเอกสารไว้ที่ใด", help="เช่น ชื่อแฟ้ม หรือเลขทะเบียน"),
    note("after", "เมื่อส่งแบบนี้ ระบบออก **บันทึกการลงนาม** ที่บอกว่าใครลงนามเมื่อใด พร้อมรหัสตรวจสอบ ค่าตรวจสอบของไฟล์ (SHA-256) ดูได้ที่แท็บไฟล์ของเรื่อง"),
    F("receiveNote", "หมายเหตุ", "textarea"),
])
m.form("sign-end", "ยุติการส่งเอกสาร", [F("endWhy", "ยุติเพราะ", "radio", ("refused", "มีผู้ปฏิเสธลงนาม"), ("mistake", "ส่งผิดฉบับ"), ("unneeded", "ไม่ต้องใช้แล้ว"), req=True), F("endNote", "รายละเอียด", "textarea")])

# "Send back" of a step returns to who sent it back and passes over the turns
# before: their signatures would stand under a document they never saw. So a no,
# for whatever reason, begins again with the sender, and everybody signs anew.
def turn(n, name, **kw):
    return dict(key=f"sign{n}", name=name, kind="approval", form="sign-sign", sla="P3D", confirm=True, onReject="prepare",
                group={"kind": "vote", "rule": "all", "field": f"turn{n}"}, **kw)

flow = [
    dict(key="prepare", name="เตรียมเอกสาร", kind="primary", color="7", steps=[
        dict(key="prepare", name="เตรียมเอกสารและเลือกผู้ลงนาม", kind="task", doer="requester", form="sign-send", sla="P7D")]),
    dict(key="signing", name="รอลงนาม", kind="primary", color="4", steps=[
        turn(1, "ลงนามลำดับที่ 1"), turn(2, "ลงนามลำดับที่ 2", when="len(turn2 ?? []) > 0"), turn(3, "ลงนามลำดับที่ 3", when="len(turn3 ?? []) > 0")]),
    dict(key="filing", name="ลงนามครบแล้ว", kind="primary", color="2", steps=[
        dict(key="receive", name="รับเอกสารที่ลงนามครบ", kind="task", doer="requester", form="sign-receive", sla="P5D")]),
    dict(key="done", name="เก็บเข้าแฟ้มแล้ว", kind="resolution", color="3", steps=[]),
    dict(key="ended", name="ยุติก่อนลงนามครบ", kind="alternate", color="5", steps=[]),
]
# the no of this answer, not the one that sent the document back before: that one
# stands in the answers already
def NO(n): return f"sign{n}_approved == false && none(sign{n}_answers ?? [], {{.approved == false}})"
def who(n): return f'map(filter(signers ?? [], {{string(.turn) == "{n}"}}), {{.person}})'
def said(n): return f'(len(turn{n} ?? []) > 0 ? (sign{n}_answers ?? []) : [])'
WHEN = 'let d = date(.at).In(timezone("Asia/Bangkok")); d.Format("02/01/") + string(d.Year() + 543) + d.Format(" 15:04:05")'
m.type("sign-document", "ส่งเอกสารลงนาม", "ลงนามเอกสาร", "SIGN", flow, {
    "titleFrom": "subject",
    "data": [
        {"key": "subject", "form": "sign-send", "searchable": True}, {"key": "kind", "form": "sign-send", "summary": True}, {"key": "refNo", "form": "sign-send", "summary": True, "searchable": True}, {"key": "due", "form": "sign-send", "summary": True},
        *[{"key": f"turn{n}", "label": f"ผู้ลงนามลำดับที่ {n}", "type": "list", "calc": who(n)} for n in "123"],
        {"key": "asked", "label": "จำนวนผู้ลงนาม", "type": "number", "calc": "len(signers ?? [])"},
        {"key": "signatures", "label": "ผู้ที่ลงนามแล้ว", "type": "list", "columns": [F("person", "ผู้ลงนาม", "user"), F("at", "ลงนามเมื่อ (เวลาประเทศไทย)"), F("remark", "ความเห็น")],
         "calc": f'map(concat({said(1)}, {said(2)}, {said(3)}), {{{{"person": .by, "at": ({WHEN}), "remark": (.signNote ?? "")}}}})'},
        {"key": "fileNames", "label": "ไฟล์ที่ลงนาม", "type": "text", "calc": 'join(map(files ?? [], {.name}), ", ")'},
        {"key": "refText", "label": "เลขที่เอกสาร (ในบันทึก)", "type": "text", "calc": 'trim(refNo ?? "") == "" ? "ไม่มี" : refNo'},
    ],
    "rules": [
        {"when": "signers != nil", "check": f"len({who(1)}) > 0", "message": "ต้องมีผู้ลงนามลำดับที่ 1 อย่างน้อยหนึ่งคน"},
        {"when": f"len({who(3)}) > 0", "check": f"len({who(2)}) > 0", "message": "มีลำดับที่ 3 แต่ไม่มีลำดับที่ 2"},
        {"when": "signers != nil", "check": "all(signers, {let p = .person; count(signers, {.person == p}) == 1})", "message": "ใส่ผู้ลงนามคนเดียวกันได้ครั้งเดียว"},
        *[{"when": NO(n), "check": 'trim(signNote ?? "") != ""', "message": "เขียนเหตุผลที่ไม่ลงนาม"} for n in "123"],
        *[{"when": NO(n), "check": '(noKind ?? "") != ""', "message": "เลือกว่าให้แก้เอกสารหรือปฏิเสธลงนาม"} for n in "123"],
    ],
    "actions": [{"key": "end", "label": "ยุติการส่งเอกสาร", "kind": "stage", "target": "ended", "formKey": "sign-end", "stages": ["prepare", "signing"], "confirm": True}],
    "letters": [{"key": "record", "name": "บันทึกการลงนาม", "stages": ["filing", "done"], "shows": ["subject", "fileNames"],
                 "auto": [{"step": "receive", "when": "done", "signer": {"kind": "doer"}}],
                 "body": "## บันทึกการลงนามอิเล็กทรอนิกส์ภายในระบบ\n\nเลขที่ {{letter.no}}\n\nออกเมื่อ {{letter.date}}\n\n**เอกสาร** {{subject}}\n\n**เลขที่เอกสาร** {{refText}}\n\n**ชนิดเอกสาร** {{kind}}\n\n**ไฟล์** {{fileNames}}\n\n**ผู้ลงนาม**\n\n{{signatures}}\n\nผู้ลงนามทุกคนยืนยันตัวตนอีกครั้งก่อนลงนาม ลำดับเหตุการณ์และค่าตรวจสอบ (SHA-256) ของไฟล์อยู่ในบันทึกการใช้งานของเรื่องเลขที่ {{case.number}}\n\nบันทึกนี้รับรองการลงนามภายในระบบ ไม่ใช่ลายมือชื่อดิจิทัลที่ใช้ใบรับรอง (PKI)\n\nผู้ส่งเอกสาร {{letter.by}}"}],
    "notices": [{"key": f"no{n}", "when": "no", "step": f"sign{n}", "to": [{"kind": "requester"}], "subject": T("ยังไม่ได้รับลงนาม: {{subject}}", "Not signed: {{subject}}"),
                 "body": T("มีผู้ไม่ลงนาม เปิดงานเพื่ออ่านเหตุผล แล้วแก้เอกสารส่งใหม่ หรือยุติการส่ง เมื่อส่งใหม่ทุกคนต้องลงนามอีกครั้ง", "Somebody did not sign. Open the task to read why, then correct the document and send it again, or end it. Everybody signs anew.")} for n in "123"],
}, {"prepare": {}, **{f"sign{n}": {"escalate": REMIND} for n in "123"}, "receive": {"escalate": REMIND}})

DOC = dict(process="sign-document", dateField="any")
m.dashboard("sign-overview", "ภาพรวมเอกสารลงนาม", [
    {"id": "stages", "type": "chart", "chart": "bars", "title": "เอกสารตามขั้น", "w": 6, **DOC, "groupBy": "stage", "measures": [count("เอกสาร")]},
    {"id": "kinds", "type": "chart", "chart": "stacked", "title": "ชนิดเอกสารและขั้น", "w": 6, **DOC, "groupBy": "data.kind", "splitBy": "stage", "measures": [count("เอกสาร")]},
    {"id": "late", "type": "cases", "title": "เลยวันที่ต้องการแล้ว แต่ยังลงนามไม่ครบ", "w": 12, **DOC, "where": [rule("stage", "eq", "signing"), rule("data.due", "lt", "today")], "columns": ["createdBy", "data.due", "step"], "limit": 10},
    {"id": "asked", "type": "chart", "chart": "table", "title": "ผู้ที่ถูกขอให้ลงนาม ในเอกสารที่ยังลงนามไม่ครบ", "w": 6, **DOC, "rows": "data.signers", "groupBy": "data.signers.person", "where": [rule("stage", "eq", "signing")], "measures": [count("เอกสาร")], "help": "นับผู้ลงนามทุกลำดับของเอกสารที่ยังไม่ครบ รวมคนที่ลงนามไปแล้ว"},
    {"id": "refused", "type": "chart", "chart": "table", "title": "เอกสารที่ยุติก่อนลงนามครบ ตามสาเหตุ", "w": 6, **DOC, "groupBy": "data.endWhy", "where": [rule("stage", "eq", "ended")], "measures": [count("เอกสาร")]},
    {"id": "months", "type": "chart", "chart": "lines", "title": "เอกสารที่ส่งลงนามรายเดือน", "w": 12, "process": "sign-document", "dateField": "created", "groupBy": "created.month", "measures": [count("เอกสาร")]},
], days=365)
m.report("sign-register", "ทะเบียนเอกสารลงนาม", description="เอกสารที่ลงนามครบแล้ว พร้อมผู้ลงนามและเวลา", process="sign-document", where=[rule("stage", "in", "filing,done")], **{"from": "now-365d"}, dateField="created",
         columns=["number", "title", "data.kind", "data.refNo", "createdBy", "data.asked", "data.signatures", "data.fileNames"], groupBy="created.month")

m.page("sign-home", "หน้าแรกลงนามเอกสาร", [
    [{"widget": "heading", "width": 12, "title": "ลงนามเอกสาร", "titleEn": "Signing documents", "text": "ส่งเอกสารให้คนในหน่วยงานอ่านและลงนาม ตามลำดับหรือพร้อมกัน", "textEn": "Send a document to people of the organisation to read and sign, one after the other or at once."}],
    [{"widget": "button", "width": 6, "title": "ส่งเอกสารให้ลงนาม", "titleEn": "Send a document", "url": "/cases/new?type=sign-document", "text": "เตรียมไฟล์ PDF และรายชื่อผู้ลงนาม", "textEn": "Have the PDF and the names of those who sign ready."},
     {"widget": "markdown", "width": 6, "text": LIMIT, "textEn": "An electronic signature inside this system: the person proves again who they are, and the audit log keeps it. **It is not a certificate-based digital signature (PKI)**, and nothing is written into the PDF."}],
    [{"widget": "worklist", "width": 6}, {"widget": "list", "width": 6, "ref": "sign-mine"}]])
G = T("ดูแลทั้งองค์กร", "The whole organisation")
m.app({
    "name": T("ลงนามเอกสาร", "Signing documents"), "description": "ส่งเอกสารให้ลงนามภายในระบบ พร้อมบันทึกการลงนาม",
    "parts": [{"process": "sign-document", "prefix": "SIGN", "rules": [{"role": "*", "create": True}, {"role": "sign-registry", "see": "all", "manage": True}]}],
    "roles": [{"key": "sign-registry", "name": T("เจ้าหน้าที่สารบรรณ (ลงนามเอกสาร)", "Registry of signed documents"), "roles": ["sign-registry"]}],
    "menu": [{"key": "home", "label": T("หน้าแรก", "Home"), "kind": "home"}, {"key": "work", "label": T("รอฉันลงนาม", "Waiting for me"), "kind": "work"}, {"key": "mine", "label": T("เอกสารที่ฉันส่ง", "Documents I sent"), "kind": "list", "ref": "sign-mine"},
             {"key": "all", "label": T("เอกสารทั้งหมด", "All documents"), "kind": "list", "ref": "sign-all", "roles": ["sign-registry"], "group": G},
             {"key": "overview", "label": T("ภาพรวม", "Overview"), "kind": "dashboard", "ref": "sign-overview", "roles": ["sign-registry"], "group": G},
             {"key": "report", "label": T("พิมพ์ทะเบียนเอกสารลงนาม", "Print the register"), "kind": "report", "ref": "sign-register", "roles": ["sign-registry"], "group": G}],
    "homes": [{"kind": "page", "ref": "sign-home"}],
    "lists": [cases("sign-mine", "เอกสารที่ฉันส่ง", "Documents I sent", "sign-document", ["title", "stage", "step", "data.due", "updatedAt"], scope="mine", sortBy="updatedAt", sortDesc=True),
              cases("sign-all", "เอกสารทั้งหมด", "All documents", "sign-document", ["number", "title", "data.kind", "data.refNo", "createdBy", "stage", "data.due", "updatedAt"], sortBy="updatedAt", sortDesc=True)],
    "notice": {"title": T("ประกาศความเป็นส่วนตัวของการลงนามเอกสาร", "Privacy notice"), "body": T(
        "ร่างตั้งต้น ให้หน่วยงานตรวจและเติมส่วนใน [ ] ก่อนใช้จริง\n\nแอปนี้เก็บชื่อผู้ส่ง ผู้ลงนาม เวลาที่ลงนาม และวิธียืนยันตัวตน เพื่อเป็นหลักฐานการลงนาม ผู้ที่เห็นคือผู้ส่ง ผู้ลงนาม และเจ้าหน้าที่สารบรรณ\n\nระยะเวลาเก็บ: [ระบุ]\n\nติดต่อเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล: [ระบุ]",
        "A first draft: check it and fill in what is in [ ] before use.\n\nThis app keeps who sent a document, who signed it, when, and how they proved who they are, as evidence of the signing. The sender, those who sign and the registry see them.\n\nKept for: [fill in]\n\nData protection officer: [fill in]")},
})
m.starter(order=30, title=T("ลงนามเอกสาร", "Signing documents"), version="1.0.0",
    about=T("ส่งไฟล์ PDF ให้ผู้ลงนามอ่าน ลงนาม หรือไม่ลงนามพร้อมเหตุผลเพื่อให้แก้หรือยุติ ได้ถึง 3 ลำดับ เมื่อครบแล้วระบบออกบันทึกการลงนามที่มีรหัสตรวจสอบ เป็นลายมือชื่ออิเล็กทรอนิกส์ภายในระบบ ไม่ใช่แบบใช้ใบรับรอง",
            "Send a PDF to those who sign: they read it and sign, or say why not so that it is corrected or ended, in up to 3 turns. At the end there is a record of signing with a check code. An electronic signature inside the system, not a certificate-based one."),
    builtIn=T("มีในระบบอยู่แล้วและใช้ได้กับทุกแอป ได้แก่ ขั้นตอนที่ให้ยืนยันตัวตนอีกครั้งก่อนส่ง หนังสือที่มีเลขที่และรหัสตรวจสอบ บันทึกการใช้งานที่แก้ย้อนหลังไม่ได้โดยไม่ถูกพบ และค่าตรวจสอบ SHA-256 ของทุกไฟล์",
              "Already in the platform for every app: steps that ask again who you are, letters with a number and a check code, an audit log in which a later change is found, and the SHA-256 of every file."),
    notes=T("ยังไม่มีลายมือชื่อดิจิทัลที่ใช้ใบรับรอง (PKI, PAdES) และไม่ได้ฝังลายเซ็นลงใน PDF ผู้ลงนามต้องมีบัญชีในระบบ มีได้ 3 ลำดับ แต่ละลำดับมีกี่คนก็ได้ ถ้ามีผู้ไม่ลงนาม เรื่องกลับไปที่ผู้ส่ง และเมื่อส่งใหม่ทุกคนต้องลงนามอีกครั้ง ค่าตรวจสอบของไฟล์อยู่ในเรื่องและบันทึกการใช้งาน ยังไม่พิมพ์ลงในบันทึกการลงนาม ใช้แทนลายมือชื่อตามกฎหมายได้เพียงใดให้ฝ่ายกฎหมายของหน่วยงานพิจารณา",
            "No certificate-based signature (PKI, PAdES) yet, and nothing is written into the PDF. Those who sign need an account. Three turns, each with any number of people. When somebody does not sign, it goes back to the sender, and after a change everybody signs again. The checksum of the file is in the case and the audit log, not yet printed on the record of signing. How far it can stand for a signature by law is for the legal unit to say."))
