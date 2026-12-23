"""Module iam: who asks for access, who agrees, who does it and who takes it
back. Accounts, roles, sign-in and its log are in the platform itself; a step
here never gives a right, it is where the administrator writes down what was
done on those pages."""
from kit1 import *

m = Module("iam")
YN = (("yes", "ใช่"), ("no", "ไม่ใช่"))
def remind(to): return [{"at": "deadline", "do": "notify", "target": to, "wait": "P1D", "before": True}, {"at": "deadline", "do": "notify", "target": to, "every": "P2D", "times": 3}]

m.list("iam_systems", "ระบบงานที่ขอสิทธิ์ได้", [{"key": "keeper", "name": "หน่วยงานที่ดูแล", "type": "text"}, {"key": "where", "name": "ให้สิทธิ์ที่ไหน", "type": "choice", "options": ["ในแพลตฟอร์มนี้", "ในระบบนั้นเอง"]}], [
    {"code": "platform", "label": "แพลตฟอร์มนี้", "values": {"keeper": "งานเทคโนโลยีสารสนเทศ", "where": "ในแพลตฟอร์มนี้"}},
    {"code": "mail", "label": "อีเมลของหน่วยงาน", "values": {"keeper": "งานเทคโนโลยีสารสนเทศ", "where": "ในระบบนั้นเอง"}},
    {"code": "files", "label": "พื้นที่เก็บไฟล์กลาง", "values": {"keeper": "งานเทคโนโลยีสารสนเทศ", "where": "ในระบบนั้นเอง"}},
    {"code": "finance", "label": "ระบบการเงินและบัญชี", "values": {"keeper": "งานการเงินและบัญชี", "where": "ในระบบนั้นเอง"}},
    {"code": "hr", "label": "ระบบบุคลากร", "values": {"keeper": "งานบุคคล", "where": "ในระบบนั้นเอง"}},
], note="รายการตั้งต้น แก้ให้ตรงกับระบบงานจริงก่อนเริ่มใช้")

# ---- 1 access to a system

RIGHTS = (("read", "ดูข้อมูล"), ("write", "บันทึกและแก้ไขข้อมูล"), ("approve", "อนุมัติ"), ("admin", "ดูแลระบบ"))
AGAIN = show(F("againWhy", "มีผู้ส่งกลับให้แก้เพราะ", "display"), ("againWhy", "filled"))
m.form("iam-request", "คำขอสิทธิ์เข้าใช้ระบบ", [
    AGAIN,
    sec("s1", "ขอให้ใคร ใช้ระบบใด"),
    F("person", "ผู้ที่จะใช้สิทธิ์", "user", req=True, width=6, help="เลือกชื่อตนเองถ้าขอให้ตนเอง"),
    F("system", "ระบบ", "select", req=True, width=6, **{"from": {"list": "iam_systems"}}),
    F("right", "ทำอะไรได้", "radio", *RIGHTS, req=True, help="ขอเท่าที่ต้องใช้ทำงาน"),
    F("rightDetail", "ขอบเขตของสิทธิ์", "textarea", req=True, help="เช่น เฉพาะข้อมูลของกองคลัง หรือชื่อบทบาทในระบบนั้น"),
    sec("s2", "ช่วงเวลาและเหตุผล"),
    F("from", "ตั้งแต่", "date", req=True, default="today", notBefore="today", width=6),
    F("until", "ถึงวันที่", "date", req=True, notBefore="=from", width=6, help="ไม่เกินหนึ่งปี ก่อนครบกำหนดผู้ดูแลจะได้รับงานให้ถอนสิทธิ์"),
    F("reason", "ต้องใช้ทำงานอะไร", "textarea", req=True, minLen=15),
    F("boss", "ผู้บังคับบัญชาที่เห็นชอบ", "user", req=True, width=6, help="ต้องไม่ใช่ผู้ขอหรือผู้ที่จะใช้สิทธิ์"),
    F("papers", "เอกสารประกอบ", "file", accept=["pdf", "word", "image"], maxMB=10, max=3),
])
m.form("iam-boss", "ความเห็นของผู้บังคับบัญชา", [F("bossNote", "ความเห็น", "textarea", help="ต้องเขียนเมื่อไม่เห็นชอบ")])
m.form("iam-owner-review", "ความเห็นของเจ้าของระบบ", [
    F("conflict", "สิทธินี้ขัดกับหน้าที่อื่นของผู้ใช้หรือไม่", "radio", ("no", "ไม่ขัด"), ("yes", "ขัด แต่มีวิธีควบคุม"), req=True, help="เช่น คนเดียวกันบันทึกและอนุมัติรายการเดียวกัน"),
    show(F("conflictHow", "ควบคุมอย่างไร", "textarea", req=True), ("conflict", "eq", "yes")),
    F("ownerNote", "ความเห็นหรือเงื่อนไข", "textarea", help="ต้องเขียนเมื่อไม่อนุญาต"),
])
m.form("iam-give", "บันทึกการให้สิทธิ์", [
    note("giveHow", "**การส่งแบบนี้ไม่ได้ให้สิทธิ์เอง** ให้สิทธิ์จริงก่อน แล้วจึงกลับมาบันทึก\n\n- สิทธิ์ในแพลตฟอร์มนี้ ให้ที่หน้า [ผู้ใช้และคิวงาน](/admin/users) หรือ [สิทธิ์การใช้งาน](/admin/access) และตั้งวันสิ้นสุดให้ตรงกับคำขอ\n- ระบบอื่น ให้ที่หน้าผู้ดูแลของระบบนั้น"),
    F("given", "ให้สิทธิ์จริงแล้ว", "radio", ("here", "ให้แล้วในแพลตฟอร์มนี้"), ("there", "ให้แล้วในระบบนั้น"), req=True),
    F("account", "ชื่อบัญชีที่ได้รับสิทธิ์", req=True, width=6, help="ห้ามเขียนรหัสผ่าน"),
    F("givenOn", "ให้สิทธิ์เมื่อ", "date", req=True, default="today", notAfter="today", width=6),
    F("giveNote", "สิ่งที่ต่างจากคำขอ", "textarea"),
])
m.form("iam-takeback", "บันทึกเมื่อครบกำหนดสิทธิ์", [
    note("backHow", "สิทธิ์นี้ใกล้ครบกำหนดหรือครบแล้ว ถอนสิทธิ์จริงที่หน้า [สิทธิ์การใช้งาน](/admin/access) หรือที่ระบบนั้นก่อน แล้วจึงบันทึก ถ้ายังต้องใช้ต่อ ให้ผู้ใช้ส่งคำขอใหม่"),
    F("backResult", "ผล", "radio", ("taken", "ถอนสิทธิ์แล้ว"), ("renewed", "มีคำขอใหม่ที่อนุญาตแล้ว"), req=True),
    F("backOn", "วันที่ดำเนินการ", "date", req=True, default="today", notAfter="today", width=6),
    F("backNote", "หมายเหตุ", "textarea"),
])
m.form("iam-early", "คืนสิทธิ์ก่อนกำหนด", [F("earlyWhy", "เหตุผล", "radio", ("moved", "ย้ายหน้าที่"), ("left", "พ้นจากหน่วยงาน"), ("done", "งานเสร็จแล้ว"), ("misuse", "ใช้สิทธิ์ไม่ถูกต้อง"), req=True), F("earlyNote", "รายละเอียด", "textarea")])
m.form("iam-early-done", "บันทึกการถอนสิทธิ์ก่อนกำหนด", [
    note("earlyHow", "ถอนสิทธิ์จริงที่หน้า [สิทธิ์การใช้งาน](/admin/access) หรือที่ระบบนั้นก่อน แล้วจึงบันทึก การส่งแบบนี้ไม่ได้ถอนสิทธิ์เอง"),
    F("earlyOn", "ถอนสิทธิ์เมื่อ", "date", req=True, default="today", notAfter="today", width=6), F("earlyDoneNote", "หมายเหตุ", "textarea")])

# "Send back" of a step returns to who sent it back and passes over those who
# agreed before: a request could change after its approval. Where somebody has
# agreed already, the way back is therefore an action that begins again.
m.form("iam-again", "ส่งกลับให้แก้คำขอ", [F("againWhy", "ต้องแก้อะไร", "textarea", req=True, minLen=5, help="เมื่อแก้แล้วคำขอเริ่มพิจารณาใหม่ตั้งแต่ต้น")])

access = [
    dict(key="ask", name="ขอสิทธิ์", kind="primary", color="7", steps=[
        dict(key="request", name="เขียนคำขอสิทธิ์", kind="task", doer="requester", form="iam-request", sla="P5D")]),
    dict(key="agree", name="พิจารณา", kind="primary", color="4", steps=[
        dict(key="boss-ok", name="ผู้บังคับบัญชาเห็นชอบ", kind="approval", form="iam-boss", sla="P3D", sendBack="request", onReject="refused", notSame=["requester"]),
        dict(key="owner-ok", name="เจ้าของระบบอนุญาต", kind="approval", role="iam-owner", form="iam-owner-review", sla="P3D", onReject="refused", notSame=["requester"])]),
    dict(key="give", name="ให้สิทธิ์", kind="primary", color="2", steps=[
        dict(key="grant", name="ให้สิทธิ์และบันทึกผล", kind="task", role="iam-admin", form="iam-give", sla="P2D", notSame=["requester"])]),
    dict(key="inforce", name="มีสิทธิ์อยู่", kind="primary", color="3", steps=[
        dict(key="takeback", name="ถอนสิทธิ์เมื่อครบกำหนด", kind="task", role="iam-admin", form="iam-takeback", repeat={"every": 12, "unit": "month", "times": 1, "first": "now", "from": "remindOn", "within": 14})]),
    dict(key="done", name="ครบกำหนดและปิดเรื่อง", kind="resolution", color="8", steps=[]),
    dict(key="early", name="คืนสิทธิ์ก่อนกำหนด", kind="alternate", color="1", steps=[
        dict(key="take-now", name="ถอนสิทธิ์ก่อนกำหนด", kind="task", role="iam-admin", form="iam-early-done", sla="P1D")]),
    dict(key="refused", name="ไม่อนุญาต", kind="alternate", color="5", steps=[]),
]
m.type("iam-access", "ขอสิทธิ์เข้าใช้ระบบ", "สิทธิ์และการลงชื่อเข้าใช้", "ACC", access, {
    "titleFrom": "system",
    "data": [
        {"key": "person", "form": "iam-request", "summary": True}, {"key": "system", "form": "iam-request", "summary": True, "searchable": True},
        {"key": "right", "form": "iam-request", "summary": True}, {"key": "until", "form": "iam-request", "summary": True},
        {"key": "remindOn", "label": "เริ่มเตือนให้ถอนสิทธิ์", "type": "date", "calc": "until == nil ? nil : addDays(until, -14)"},
    ],
    "rules": [
        {"when": "from != nil && until != nil", "check": "daysBetween(from, until) >= 0 && daysBetween(from, until) <= 366", "message": "ขอสิทธิ์ได้ครั้งละไม่เกินหนึ่งปี"},
        {"when": "boss != nil", "check": "boss != initiator && boss != person", "message": "ผู้บังคับบัญชาที่เห็นชอบต้องไม่ใช่ผู้ขอหรือผู้ที่จะใช้สิทธิ์"},
        {"when": "boss_ok_approved == false", "check": 'trim(bossNote ?? "") != ""', "message": "เขียนเหตุผลที่ไม่เห็นชอบ"},
        {"when": "owner_ok_approved == false", "check": 'trim(ownerNote ?? "") != ""', "message": "เขียนเหตุผลที่ไม่อนุญาต"},
    ],
    "actions": [{"key": "again", "label": "ส่งกลับให้แก้คำขอ", "kind": "stage", "target": "ask", "formKey": "iam-again", "stages": ["agree", "give"], "roles": ["iam-owner", "iam-admin"], "confirm": True},
                {"key": "early", "label": "คืนสิทธิ์ก่อนกำหนด", "kind": "stage", "target": "early", "formKey": "iam-early", "stages": ["inforce"], "confirm": True}],
    "reasons": ["ขอสิทธิ์มากกว่าที่จำเป็น", "ช่วงเวลาไม่ตรงกับงาน", "ขอบเขตของสิทธิ์ยังไม่ชัดเจน"],
    "notices": [
        {"key": "given", "when": "done", "step": "grant", "to": [{"kind": "requester"}, {"kind": "field", "value": "person"}], "subject": T("ให้สิทธิ์แล้ว: {{system}}", "Access given: {{system}}"),
         "body": T("ผู้ดูแลบันทึกว่าให้สิทธิ์แล้ว ใช้ได้ถึง {{until}} ถ้าต้องใช้ต่อให้ส่งคำขอใหม่ก่อนครบกำหนด", "The administrator recorded that access was given. It ends on {{until}}. To go on, ask again before that day.")},
        {"key": "early", "when": "stage", "stage": "early", "to": [{"kind": "role", "value": "iam-admin"}], "subject": T("ขอคืนสิทธิ์ก่อนกำหนด: {{system}}", "Access to be taken back early: {{system}}")},
    ],
}, {"boss_ok": {"route": {"mode": "user", "user": "${boss}", "fallbackRole": "iam-admin"}, "escalate": remind("assignee")},
    "owner_ok": {"escalate": remind("role:iam-owner")}, "grant": {"escalate": remind("role:iam-admin")}, "takeback": {"escalate": remind("role:iam-admin")}, "take_now": {"escalate": remind("role:iam-admin")}})

# ---- 2 an application that uses the sign-in

m.form("iam-connect-request", "คำขอเชื่อมแอปพลิเคชันกับการลงชื่อเข้าใช้", [
    AGAIN,
    sec("s1", "แอปพลิเคชัน"),
    F("appName", "ชื่อแอปพลิเคชัน", req=True, maxLen=100, help="ชื่อที่ผู้ใช้จะเห็นในหน้าลงชื่อเข้าใช้"),
    F("appWhat", "ใช้ทำอะไร ใครเป็นผู้ใช้", "textarea", req=True, minLen=15),
    F("place", "ใช้กับ", "radio", ("test", "ระบบทดสอบ"), ("live", "ระบบจริง"), req=True, width=6),
    F("startOn", "ต้องการใช้เมื่อ", "date", req=True, notBefore="today", width=6),
    sec("s2", "ข้อมูลสำหรับผู้พัฒนา", "ถามผู้พัฒนาแอปพลิเคชัน ระบบรองรับ OpenID Connect แบบขอรหัสยืนยัน (authorization code) ที่ใช้ PKCE เท่านั้น"),
    F("redirects", "ที่อยู่ที่ให้กลับไปหลังลงชื่อเข้าใช้", "table", req=True, rowNo=True, columns=[F("url", "ที่อยู่ (redirect URI)", req=True)], help="ขึ้นต้นด้วย https:// และต้องตรงกันทุกตัวอักษรกับที่แอปพลิเคชันใช้"),
    F("logoutUrl", "ที่อยู่ที่ให้กลับไปหลังออกจากระบบ", pattern="^https://[^\\s*]+$", message="ต้องขึ้นต้นด้วย https:// และไม่มีเครื่องหมาย *"),
    F("backUrl", "ที่อยู่ที่ให้แจ้งเมื่อผู้ใช้ออกจากระบบ (back-channel logout)", pattern="^https://[^\\s*]+$", message="ต้องขึ้นต้นด้วย https:// และไม่มีเครื่องหมาย *"),
    F("scopes", "ข้อมูลผู้ใช้ที่ต้องใช้", "multiselect", ("profile", "ชื่อ (profile)"), ("email", "อีเมล (email)"), ("roles", "บทบาทและหน่วยงาน (roles)"), req=True, help="ทุกแอปพลิเคชันได้รหัสผู้ใช้เสมอ เลือกเพิ่มเท่าที่จำเป็น"),
    F("scopesWhy", "ใช้ข้อมูลเหล่านี้ทำอะไร", "textarea", req=True),
    sec("s3", "ผู้ติดต่อ"),
    F("contactName", "ชื่อผู้ดูแลแอปพลิเคชัน", req=True, width=6),
    F("contactUnit", "หน่วยงานหรือบริษัท", req=True, width=6),
    F("contactMail", "อีเมล", req=True, width=6, pattern="^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", message="รูปแบบอีเมลไม่ถูกต้อง"),
    F("contactPhone", "โทรศัพท์", width=6),
    F("papers", "เอกสารประกอบ", "file", accept=["pdf", "word", "image"], maxMB=10, max=3),
], layout="steps")
m.form("iam-connect-check", "ผลตรวจความปลอดภัย", [
    F("checked", "ข้อที่ตรวจแล้วผ่าน", "multiselect", ("https", "ที่อยู่ทุกแห่งเป็น https และเป็นของหน่วยงานหรือผู้รับจ้างจริง"), ("least", "ขอข้อมูลผู้ใช้เท่าที่จำเป็น"), ("secret", "มีที่เก็บรหัสลับที่ปลอดภัย ไม่อยู่ในโค้ดหน้าเว็บ"), ("logout", "ออกจากระบบแล้วเข้าใช้ต่อไม่ได้"), ("test", "ทดสอบกับระบบทดสอบก่อน"), help="เลือกเฉพาะข้อที่ผ่าน ถ้าไม่ผ่านเลยไม่ต้องเลือก"),
    F("checkNote", "ความเห็นและเงื่อนไข", "textarea", help="ต้องเขียนเมื่อไม่อนุญาต"),
])
m.form("iam-connect-register", "บันทึกการลงทะเบียนแอปพลิเคชัน", [
    note("regHow", "**การส่งแบบนี้ไม่ได้ลงทะเบียนเอง และยังลงทะเบียนจากหน้าจอไม่ได้** ผู้ดูแลเครื่องแม่ข่ายเพิ่มแอปพลิเคชันในค่าตั้ง IDP_CLIENTS และ IDP_CLIENT_SECRETS แล้วเริ่มบริการใหม่ จากนั้นจึงกลับมาบันทึก\n\nส่งรหัสลับ (client secret) ให้ผู้ติดต่อทางช่องทางที่ปลอดภัย **ห้ามเขียนรหัสลับในแบบนี้**"),
    F("clientId", "รหัสแอปพลิเคชัน (client ID)", req=True, width=6, pattern="^[A-Za-z0-9._-]{3,60}$", message="ใช้ตัวอักษรอังกฤษ ตัวเลข จุด ขีด 3 ถึง 60 ตัว"),
    F("registeredOn", "ลงทะเบียนเมื่อ", "date", req=True, default="today", notAfter="today", width=6),
    F("issuer", "ที่อยู่ของบริการลงชื่อเข้าใช้ (issuer)", req=True, pattern="^https?://[^\\s]+$", message="ต้องขึ้นต้นด้วย https://"),
    F("secretHow", "ส่งรหัสลับทางใด", "radio", ("person", "ส่งให้กับมือ"), ("vault", "ผ่านระบบเก็บรหัสลับ"), ("none", "ไม่ใช้รหัสลับ"), req=True),
    F("registerNote", "หมายเหตุ", "textarea"),
])
m.form("iam-connect-trial", "ผลทดลองลงชื่อเข้าใช้", [
    F("clientId", "รหัสแอปพลิเคชัน (client ID)", "display"), F("issuer", "ที่อยู่ของบริการลงชื่อเข้าใช้ (issuer)", "display"),
    note("trialHow", "ลองลงชื่อเข้าใช้และออกจากระบบด้วยบัญชีจริงอย่างน้อยหนึ่งบัญชี กดอนุมัติเมื่อใช้ได้ กดไม่อนุมัติเมื่อยังใช้ไม่ได้ เพื่อส่งกลับให้ผู้ดูแลแก้"),
    F("trialNote", "สิ่งที่พบ", "textarea", help="ต้องเขียนเมื่อยังใช้ไม่ได้"),
])
m.form("iam-connect-stop", "เลิกเชื่อมแอปพลิเคชัน", [F("stopWhy", "เหตุผล", "textarea", req=True)])
m.form("iam-connect-stopped", "บันทึกการนำแอปพลิเคชันออก", [note("stopHow", "ผู้ดูแลเครื่องแม่ข่ายนำแอปพลิเคชันออกจากค่าตั้ง IDP_CLIENTS แล้วเริ่มบริการใหม่ก่อน แล้วจึงบันทึก"), F("stoppedOn", "นำออกเมื่อ", "date", req=True, default="today", notAfter="today", width=6), F("stopNote", "หมายเหตุ", "textarea")])
m.form("iam-connect-look", "ทบทวนการเชื่อมต่อประจำปี", [
    F("stillUsed", "ยังใช้อยู่หรือไม่", "radio", ("yes", "ยังใช้ ข้อมูลเดิม"), ("change", "ยังใช้ แต่ข้อมูลเปลี่ยน"), ("no", "ไม่ใช้แล้ว"), req=True, help="ถ้าไม่ใช้แล้ว ส่งแบบนี้ก่อน แล้วเปิดเรื่องและกดเลิกเชื่อมแอปพลิเคชัน"), F("lookNote", "หมายเหตุ", "textarea")])

connect = [
    dict(key="ask", name="ส่งคำขอ", kind="primary", color="7", steps=[
        dict(key="describe", name="เขียนคำขอเชื่อมแอปพลิเคชัน", kind="task", doer="requester", form="iam-connect-request", sla="P10D")]),
    dict(key="check", name="ตรวจความปลอดภัย", kind="primary", color="4", steps=[
        dict(key="security", name="ตรวจความปลอดภัย", kind="approval", role="iam-security", form="iam-connect-check", sla="P5D", sendBack="describe", onReject="refused", notSame=["requester"])]),
    dict(key="register", name="ลงทะเบียนและทดลอง", kind="primary", color="2", steps=[
        dict(key="setup", name="ลงทะเบียนแอปพลิเคชันและบันทึกผล", kind="task", role="iam-admin", form="iam-connect-register", sla="P3D"),
        dict(key="trial", name="ทดลองลงชื่อเข้าใช้", kind="approval", doer="requester", form="iam-connect-trial", sla="P5D", onReject="setup")]),
    dict(key="inuse", name="ใช้งานอยู่", kind="primary", color="3", steps=[
        dict(key="look", name="ทบทวนการเชื่อมต่อประจำปี", kind="task", doer="requester", form="iam-connect-look", repeat=dict(every=12, unit="month", times=10, first="later", within=30))]),
    dict(key="done", name="ปิดเรื่อง", kind="resolution", color="8", steps=[]),
    dict(key="stopped", name="เลิกเชื่อม", kind="alternate", color="8", steps=[
        dict(key="remove", name="นำแอปพลิเคชันออก", kind="task", role="iam-admin", form="iam-connect-stopped", sla="P2D")]),
    dict(key="refused", name="ไม่อนุญาต", kind="alternate", color="5", steps=[]),
]
m.type("iam-connect", "ขอเชื่อมแอปพลิเคชันกับการลงชื่อเข้าใช้", "สิทธิ์และการลงชื่อเข้าใช้", "SSO", connect, {
    "titleFrom": "appName",
    "data": [{"key": "appName", "form": "iam-connect-request", "searchable": True}, {"key": "place", "form": "iam-connect-request", "summary": True}, {"key": "clientId", "form": "iam-connect-register", "summary": True, "searchable": True}, {"key": "contactUnit", "form": "iam-connect-request", "summary": True},
             *[{"key": k, "form": "iam-connect-request", "personal": "personal"} for k in ("contactName", "contactMail", "contactPhone")]],
    "rules": [
        {"when": "redirects != nil", "check": 'all(redirects, {string(.url ?? "") matches "^https://[^ *]+$"})', "message": "ที่อยู่ที่ให้กลับไปต้องขึ้นต้นด้วย https:// และไม่มีเครื่องหมาย *"},
        {"when": "security_approved == false", "check": 'trim(checkNote ?? "") != ""', "message": "เขียนเหตุผลที่ไม่อนุญาต"},
        {"when": "security_approved == true", "check": '"https" in (checked ?? []) && "least" in (checked ?? [])', "message": "อนุญาตได้เมื่อตรวจที่อยู่และข้อมูลที่ขอผ่านแล้ว"},
        {"when": "trial_approved == false", "check": 'trim(trialNote ?? "") != ""', "message": "เขียนว่าใช้ไม่ได้อย่างไร"},
    ],
    "actions": [{"key": "again", "label": "ส่งกลับให้แก้คำขอ", "kind": "stage", "target": "ask", "formKey": "iam-again", "stages": ["register"], "roles": ["iam-admin"], "confirm": True},
                {"key": "stop", "label": "เลิกเชื่อมแอปพลิเคชัน", "kind": "stage", "target": "stopped", "formKey": "iam-connect-stop", "stages": ["inuse"], "confirm": True}],
    "reasons": ["ที่อยู่ที่ให้กลับไปไม่ถูกต้อง", "ขอข้อมูลผู้ใช้มากกว่าที่จำเป็น", "ข้อมูลผู้ติดต่อไม่ครบ"],
}, {"security": {"escalate": remind("role:iam-security")}, "setup": {"escalate": remind("role:iam-admin")}, "trial": {"escalate": remind("assignee")}, "look": {"escalate": remind("assignee")}, "remove": {"escalate": remind("role:iam-admin")}})

# ---- what people see

ACC = dict(process="iam-access", dateField="any")
HELD = rule("stage", "eq", "inforce")
m.dashboard("iam-overview", "ภาพรวมสิทธิ์และการลงชื่อเข้าใช้", [
    {"id": "stages", "type": "chart", "chart": "bars", "title": "คำขอสิทธิ์ตามขั้น", "w": 6, **ACC, "groupBy": "stage", "measures": [count("คำขอ")]},
    {"id": "held", "type": "chart", "chart": "stacked", "title": "สิทธิ์ที่มีอยู่ตามระบบ", "w": 6, **ACC, "groupBy": "data.system", "splitBy": "data.right", "where": [HELD], "measures": [count("สิทธิ์")]},
    {"id": "over", "type": "cases", "title": "เลยวันสิ้นสุดแล้ว แต่ยังไม่บันทึกว่าถอนสิทธิ์", "w": 12, **ACC, "where": [HELD, rule("data.until", "lt", "today")], "columns": ["data.person", "data.right", "data.until", "assignee"], "limit": 10},
    {"id": "ending", "type": "cases", "title": "ใกล้ครบกำหนดใน 14 วัน", "w": 12, **ACC, "where": [HELD, rule("data.remindOn", "lte", "today"), rule("data.until", "gte", "today")], "columns": ["data.person", "data.right", "data.until"], "limit": 10},
    {"id": "months", "type": "chart", "chart": "lines", "title": "คำขอสิทธิ์รายเดือน", "w": 6, "process": "iam-access", "dateField": "created", "groupBy": "created.month", "measures": [count("คำขอ")]},
    {"id": "refused", "type": "chart", "chart": "table", "title": "คำขอที่ไม่อนุญาตตามระบบ", "w": 6, **ACC, "groupBy": "data.system", "where": [rule("stage", "eq", "refused")], "measures": [count("คำขอ")]},
    {"id": "apps", "type": "chart", "chart": "table", "title": "แอปพลิเคชันที่เชื่อมกับการลงชื่อเข้าใช้ตามขั้น", "w": 12, "process": "iam-connect", "dateField": "any", "groupBy": "stage", "splitBy": "data.place", "measures": [count("แอปพลิเคชัน")]},
], days=365)
m.report("iam-rights", "สิทธิ์ที่มีอยู่", description="สิทธิ์ที่ผ่านคำขอในแอปนี้และยังไม่ครบกำหนด ใช้ทบทวนกับเจ้าของระบบ", process="iam-access", where=[HELD], **{"from": "now-730d"}, dateField="created",
         columns=["number", "data.person", "data.right", "data.rightDetail", "data.account", "data.givenOn", "data.until"], groupBy="data.system")

BOTH = "iam-access,iam-connect"
m.page("iam-home", "หน้าแรกสิทธิ์และการลงชื่อเข้าใช้", [
    [{"widget": "heading", "width": 12, "title": "สิทธิ์และการลงชื่อเข้าใช้", "titleEn": "Access and sign-in", "text": "ขอสิทธิ์เข้าใช้ระบบ และขอเชื่อมแอปพลิเคชันกับการลงชื่อเข้าใช้ของหน่วยงาน", "textEn": "Ask for access to a system, or to connect an application to the sign-in of the organisation."}],
    [{"widget": "button", "width": 6, "title": "ขอสิทธิ์เข้าใช้ระบบ", "titleEn": "Ask for access", "url": "/cases/new?type=iam-access", "text": "ขอให้ตนเองหรือให้คนในทีม ระบุวันสิ้นสุดทุกครั้ง", "textEn": "For yourself or somebody of your team, always with a last day."},
     {"widget": "button", "width": 6, "title": "ขอเชื่อมแอปพลิเคชัน", "titleEn": "Connect an application", "url": "/cases/new?type=iam-connect", "text": "สำหรับผู้ดูแลแอปพลิเคชันที่จะใช้บัญชีเดียวกับหน่วยงาน", "textEn": "For who looks after an application that will use the accounts of the organisation."}],
    [{"widget": "worklist", "width": 6}, {"widget": "list", "width": 6, "ref": "iam-mine"}],
    [{"widget": "steps", "width": 12, "title": "คำขอสิทธิ์เดินทางอย่างไร", "titleEn": "How a request goes", "items": [
        {"title": "ส่งคำขอ", "titleEn": "Send the request", "text": "บอกว่าใคร ใช้ระบบใด ทำอะไรได้ และถึงวันไหน", "textEn": "Who, which system, what right and until when."},
        {"title": "ผู้บังคับบัญชาและเจ้าของระบบพิจารณา", "titleEn": "The superior and the owner of the system decide"},
        {"title": "ผู้ดูแลให้สิทธิ์แล้วบันทึก", "titleEn": "The administrator gives the right and records it", "text": "สิทธิ์เกิดขึ้นเมื่อผู้ดูแลทำจริงในระบบนั้น แอปนี้เก็บหลักฐาน", "textEn": "The right exists when the administrator gives it there. This app keeps the record."},
        {"title": "ครบกำหนดแล้วถอนสิทธิ์", "titleEn": "The right is taken back at the end", "text": "ผู้ดูแลได้รับงานล่วงหน้า 14 วัน", "textEn": "The administrator gets the task 14 days before."}]}]])

G = T("ดูแลทั้งองค์กร", "The whole organisation")
DUTY = ["iam-owner", "iam-security", "iam-admin"]
m.app({
    "name": T("สิทธิ์และการลงชื่อเข้าใช้", "Access and sign-in"), "description": "ขอสิทธิ์เข้าใช้ระบบ และขอเชื่อมแอปพลิเคชันกับการลงชื่อเข้าใช้",
    "parts": [{"process": "iam-access", "prefix": "ACC", "rules": [{"role": "*", "create": True}, {"role": "iam-owner", "see": "all"}, {"role": "iam-security", "see": "all"}, {"role": "iam-admin", "see": "all", "manage": True}]},
              {"process": "iam-connect", "prefix": "SSO", "rules": [{"role": "*", "create": True}, {"role": "iam-security", "see": "all"}, {"role": "iam-admin", "see": "all", "manage": True}]}],
    "roles": [{"key": "iam-owner", "name": T("เจ้าของระบบงาน", "Owner of a system"), "roles": ["iam-owner"]},
              {"key": "iam-security", "name": T("ผู้ตรวจความปลอดภัยสารสนเทศ", "Information security"), "roles": ["iam-security"]},
              {"key": "iam-admin", "name": T("ผู้ดูแลสิทธิ์", "Access administrator"), "roles": ["iam-admin"]}],
    "menu": [{"key": "home", "label": T("หน้าแรก", "Home"), "kind": "home"}, {"key": "work", "label": T("งานของฉัน", "My work"), "kind": "work"}, {"key": "mine", "label": T("คำขอของฉัน", "My requests"), "kind": "list", "ref": "iam-mine"},
             {"key": "held", "label": T("สิทธิ์ที่มีอยู่", "Rights in force"), "kind": "list", "ref": "iam-held", "roles": DUTY, "group": G},
             {"key": "requests", "label": T("คำขอที่กำลังเดิน", "Requests under way"), "kind": "list", "ref": "iam-open", "count": "own", "roles": DUTY, "group": G},
             {"key": "apps", "label": T("แอปพลิเคชันที่เชื่อม", "Connected applications"), "kind": "list", "ref": "iam-apps", "roles": ["iam-security", "iam-admin"], "group": G},
             {"key": "overview", "label": T("ภาพรวม", "Overview"), "kind": "dashboard", "ref": "iam-overview", "roles": DUTY, "group": G},
             {"key": "report", "label": T("พิมพ์สิทธิ์ที่มีอยู่", "Print the rights in force"), "kind": "report", "ref": "iam-rights", "roles": DUTY, "group": G}],
    "homes": [{"kind": "page", "ref": "iam-home"}],
    "lists": [cases("iam-mine", "คำขอของฉัน", "My requests", BOTH, ["title", "caseType", "stage", "step", "updatedAt"], scope="mine", sortBy="updatedAt", sortDesc=True),
              cases("iam-held", "สิทธิ์ที่มีอยู่", "Rights in force", "iam-access", ["number", "data.system", "data.person", "data.right", "data.until", "data.account"], where=[HELD], sortBy="data.until",
                    highlight=[{"color": "red", "when": [rule("data.until", "lt", "today")]}]),
              cases("iam-open", "คำขอที่กำลังเดิน", "Requests under way", BOTH, ["number", "title", "caseType", "step", "assignee", "dueAt"], where=[rule("status", "eq", "running"), rule("stage", "ne", "inforce"), rule("stage", "ne", "inuse")], sortBy="dueAt"),
              cases("iam-apps", "แอปพลิเคชันที่เชื่อม", "Connected applications", "iam-connect", ["number", "title", "data.place", "data.clientId", "data.contactUnit", "stage"], sortBy="title")],
    "notice": {"title": T("ประกาศความเป็นส่วนตัวของงานสิทธิ์และการลงชื่อเข้าใช้", "Privacy notice"), "body": T(
        "ร่างตั้งต้น ให้หน่วยงานตรวจและเติมส่วนใน [ ] ก่อนใช้จริง\n\nแอปนี้เก็บชื่อผู้ขอ ผู้ใช้สิทธิ์ ผู้อนุญาต ชื่อบัญชี และชื่อกับช่องทางติดต่อของผู้ดูแลแอปพลิเคชัน เพื่อให้สิทธิ์ ตรวจสอบย้อนหลัง และถอนสิทธิ์เมื่อครบกำหนด ผู้ที่เห็นคือผู้เกี่ยวข้องกับคำขอ เจ้าของระบบ และผู้ดูแลสิทธิ์\n\nระยะเวลาเก็บ: [ระบุ]\n\nติดต่อเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล: [ระบุ]",
        "A first draft: check it and fill in what is in [ ] before use.\n\nThis app keeps who asked, who uses the right, who agreed, the account, and the name and contact of who looks after an application, to give access, to check it later and to take it back. Those concerned, the owners of the systems and the access administrators see them.\n\nKept for: [fill in]\n\nData protection officer: [fill in]")},
})
m.starter(order=40, title=T("สิทธิ์และการลงชื่อเข้าใช้ (IAM / IdP)", "Access and sign-in (IAM / IdP)"), version="1.0.0",
    about=T("ขอสิทธิ์เข้าใช้ระบบ ผ่านผู้บังคับบัญชาและเจ้าของระบบ ผู้ดูแลให้สิทธิ์แล้วบันทึก และได้รับงานให้ถอนเมื่อใกล้ครบกำหนด รวมถึงคำขอเชื่อมแอปพลิเคชันกับการลงชื่อเข้าใช้ของหน่วยงาน",
            "People ask for access to a system; the superior and the owner decide, the administrator gives it and records it, and gets a task before it ends. Also requests to connect an application to the sign-in of the organisation."),
    builtIn=T("มีในระบบอยู่แล้วโดยไม่ต้องใช้แอปนี้ ที่ผู้ดูแลระบบ ได้แก่ ผู้ใช้ สิทธิ์การใช้งานพร้อมวันสิ้นสุดและการทบทวน หน่วยงาน การสมัครใช้งาน ความปลอดภัยการลงชื่อเข้าใช้ บันทึกการลงชื่อเข้าใช้ และตัวบริการลงชื่อเข้าใช้ร่วมกัน (OpenID Connect)",
              "Already in the platform without this app, under Admin: users, access with end dates and reviews, organisations, registrations, sign-in security, the sign-in log, and the shared sign-in itself (OpenID Connect)."),
    notes=T("แอปนี้ไม่ได้ให้หรือถอนสิทธิ์เอง ผู้ดูแลทำที่หน้าของระบบแล้วกลับมาบันทึก การลงทะเบียนแอปพลิเคชันทำที่ค่าตั้งของเครื่องแม่ข่าย ยังทำจากหน้าจอไม่ได้ รองรับ OpenID Connect เท่านั้น ยังไม่รองรับ SAML เจ้าของระบบทุกคนเห็นคำขอของทุกระบบ ถ้าต้องการแยก ให้ปรับผู้รับงานในขั้นเจ้าของระบบอนุญาต ชื่อและช่องทางติดต่อของผู้ดูแลแอปพลิเคชันระบุไว้ว่าเป็นข้อมูลส่วนบุคคลแล้ว ให้เลือกวัตถุประสงค์ก่อนใช้จริง",
            "This app never gives or takes a right: the administrator does it on the pages of the system and records it here. An application is registered in the settings of the server, not on a screen yet. OpenID Connect only, no SAML. Every owner of a system sees the requests for all systems; to keep them apart, change who gets the step of the owner. The name and contact of who looks after an application are marked as personal data; choose their purpose before use."))
