"""Module pdpa: the work around personal data. The register of consent, the
requests of the people concerned and the breaches are in the platform itself
(Admin > Personal data); nothing of that is made a second time here."""
from kit1 import *

m = Module("pdpa")
YN = (("yes", "ใช่"), ("no", "ไม่ใช่"))
REMIND = [{"at": "deadline", "do": "notify", "target": "assignee", "wait": "P3D", "before": True},
          {"at": "deadline", "do": "notify", "target": "assignee", "every": "P7D", "times": 4}]
REMIND_DPO = [{"at": "deadline", "do": "notify", "target": "role:pdpa-dpo", "wait": "P1D", "before": True}]

UNITS = dict(list="pdpa_units")
m.list("pdpa_units", "หน่วยงานภายใน (งานข้อมูลส่วนบุคคล)", [], [
    {"code": c, "label": l} for c, l in [("secretary", "สำนักงานเลขานุการ"), ("hr", "งานบุคคล"), ("finance", "งานการเงินและบัญชี"), ("procurement", "งานพัสดุ"),
                                         ("it", "งานเทคโนโลยีสารสนเทศ"), ("legal", "งานกฎหมาย"), ("service", "งานบริการประชาชน")]],
    note="รายการตั้งต้น แก้ให้ตรงกับหน่วยงานจริงก่อนเริ่มใช้ แบบฟอร์มให้พิมพ์ชื่ออื่นได้ด้วย")

# ---- 1 the register of processing activities

BASIS = (("consent", "ความยินยอมของเจ้าของข้อมูล"), ("contract", "จำเป็นเพื่อปฏิบัติตามสัญญา"), ("public", "ภารกิจเพื่อประโยชน์สาธารณะ หรือใช้อำนาจรัฐ"),
         ("law", "ปฏิบัติตามกฎหมาย"), ("legitimate", "ประโยชน์โดยชอบด้วยกฎหมาย"), ("vital", "ป้องกันหรือระงับอันตรายต่อชีวิต ร่างกาย หรือสุขภาพ"), ("research", "จดหมายเหตุ วิจัย หรือสถิติ"))
m.form("pdpa-activity", "รายละเอียดกิจกรรมที่ใช้ข้อมูลส่วนบุคคล", [
    show(F("changeWhy", "แก้ไขรายการเพราะ", "display"), ("changeWhy", "filled")),
    sec("s1", "กิจกรรม", "หนึ่งรายการต่อหนึ่งวัตถุประสงค์ เช่น รับสมัครงาน จ่ายเงินเดือน รับเรื่องร้องเรียน"),
    F("activityName", "ชื่อกิจกรรม", req=True, maxLen=150, help="ชื่อที่คนในหน่วยงานใช้เรียก"),
    F("unit", "หน่วยงานเจ้าของกิจกรรม", "select", req=True, width=6, **{"from": UNITS}, other=True),
    F("startedOn", "เริ่มทำเมื่อ", "date", width=6, help="ไม่ทราบวันแน่นอนให้เว้นไว้"),
    F("purpose", "เก็บและใช้ข้อมูลเพื่ออะไร", "textarea", req=True, minLen=20, help="เขียนให้เจ้าของข้อมูลอ่านแล้วเข้าใจ"),
    F("basis", "ฐานทางกฎหมาย (มาตรา 24)", "radio", *BASIS, req=True),
    F("basisNote", "กฎหมาย สัญญา หรือเหตุผลที่อ้าง", "textarea", help="เช่น ชื่อกฎหมายและมาตรา ถ้าใช้ประโยชน์โดยชอบด้วยกฎหมาย ให้เขียนว่าชั่งน้ำหนักกับสิทธิของเจ้าของข้อมูลอย่างไร"),
    sec("s2", "ข้อมูลและเจ้าของข้อมูล"),
    F("subjects", "ข้อมูลของใคร", "multiselect", ("citizen", "ประชาชนหรือผู้รับบริการ"), ("staff", "บุคลากร"), ("applicant", "ผู้สมัครงาน"), ("vendor", "คู่ค้าหรือผู้รับจ้าง"), ("visitor", "ผู้มาติดต่อ"), ("child", "ผู้เยาว์"), ("other", "กลุ่มอื่น"), req=True),
    F("dataKinds", "ข้อมูลที่เก็บ", "multiselect", ("name", "ชื่อและนามสกุล"), ("id", "เลขประจำตัวประชาชนหรือหนังสือเดินทาง"), ("contact", "ที่อยู่ โทรศัพท์ อีเมล"), ("money", "ข้อมูลการเงิน"), ("work", "ประวัติการศึกษาหรือการทำงาน"), ("picture", "ภาพถ่ายหรือภาพจากกล้อง"), ("place", "ตำแหน่งที่อยู่ขณะใช้งาน"), ("computer", "ข้อมูลการใช้ระบบคอมพิวเตอร์"), ("other", "ข้อมูลอื่น"), req=True),
    F("headcount", "จำนวนเจ้าของข้อมูลโดยประมาณ", "number", req=True, min=1, unit="คน", width=6),
    F("sensitive", "มีข้อมูลอ่อนไหว (มาตรา 26) หรือไม่", "radio", *YN, req=True, help="เชื้อชาติ ความเห็นทางการเมือง ความเชื่อ ศาสนา พฤติกรรมทางเพศ ประวัติอาชญากรรม สุขภาพ ความพิการ สหภาพแรงงาน พันธุกรรม ข้อมูลชีวภาพ"),
    show(F("sensitiveKinds", "ข้อมูลอ่อนไหวที่เก็บ", "multiselect", ("health", "สุขภาพหรือความพิการ"), ("bio", "ลายนิ้วมือ ใบหน้า หรือข้อมูลชีวภาพอื่น"), ("crime", "ประวัติอาชญากรรม"), ("belief", "ศาสนาหรือความเชื่อ"), ("race", "เชื้อชาติ"), ("politic", "ความเห็นทางการเมืองหรือสหภาพแรงงาน"), ("other", "ข้อมูลอ่อนไหวอื่น"), req=True), ("sensitive", "eq", "yes")),
    show(F("sensitiveBasis", "เหตุที่เก็บข้อมูลอ่อนไหวได้", "select", ("explicit", "ได้ความยินยอมโดยชัดแจ้ง"), ("vital", "ป้องกันอันตรายต่อชีวิตของผู้ที่ให้ความยินยอมไม่ได้"), ("claim", "สิทธิเรียกร้องตามกฎหมาย"), ("law", "กฎหมายกำหนด เช่น สาธารณสุข คุ้มครองแรงงาน ประโยชน์สาธารณะที่สำคัญ"), ("open", "เจ้าของข้อมูลเปิดเผยต่อสาธารณะเอง"), req=True), ("sensitive", "eq", "yes")),
    F("source", "ได้ข้อมูลมาจาก", "multiselect", ("person", "เจ้าของข้อมูลโดยตรง"), ("agency", "หน่วยงานอื่น"), ("public", "แหล่งสาธารณะ"), ("system", "ระบบเก็บให้เอง"), req=True),
    sec("s3", "การส่งต่อและการเก็บรักษา"),
    F("recipients", "ส่งหรือเปิดเผยให้ใคร", "table", rowNo=True, help="ไม่ได้ส่งให้ใครให้เว้นตารางไว้", columns=[
        F("name", "ผู้รับข้อมูล", req=True), F("role", "ฐานะ", "select", ("processor", "ผู้ประมวลผลแทนเรา"), ("controller", "หน่วยงานอื่นที่ใช้เพื่อตนเอง"), ("inside", "หน่วยงานภายใน"), req=True), F("why", "เพื่ออะไร")]),
    F("abroad", "ส่งหรือเก็บข้อมูลนอกประเทศหรือไม่", "radio", *YN, req=True, help="รวมถึงระบบบนอินเทอร์เน็ตที่เครื่องอยู่ต่างประเทศ"),
    show(F("abroadWhere", "ประเทศ และวิธีคุ้มครองข้อมูลที่ส่งไป", "textarea", req=True), ("abroad", "eq", "yes")),
    F("storage", "เก็บไว้ที่ไหน", req=True, help="ชื่อระบบ แฟ้ม หรือตู้เอกสาร"),
    F("keepYears", "เก็บนานเท่าใด", "number", req=True, min=0, max=100, unit="ปี", width=6, help="นับจากวันที่ใช้งานเสร็จ น้อยกว่าหนึ่งปีให้ใส่ 0 และอธิบายด้านล่าง"),
    F("keepWhy", "เหตุผลของระยะเวลา และวิธีทำลาย", "textarea", req=True),
    F("security", "มาตรการรักษาความปลอดภัยที่ใช้อยู่", "multiselect", ("access", "กำหนดสิทธิ์ผู้เข้าถึง"), ("log", "บันทึกการเข้าดูและแก้ไข"), ("crypt", "เข้ารหัสข้อมูล"), ("backup", "สำรองข้อมูล"), ("lock", "เก็บเอกสารในที่ปิดล็อก"), ("contract", "มีข้อตกลงกับผู้ประมวลผล"), ("train", "อบรมผู้ปฏิบัติงาน"), req=True),
    F("papers", "เอกสารประกอบ", "file", accept=["pdf", "word", "sheet", "image"], maxMB=20, max=5, help="เช่น แบบฟอร์มที่ใช้เก็บข้อมูล ประกาศความเป็นส่วนตัว ข้อตกลงประมวลผลข้อมูล"),
], layout="steps")

m.form("pdpa-review", "ผลการตรวจของเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล", [
    F("dpiaNeeded", "ต้องประเมินผลกระทบก่อนหรือไม่", "radio", ("no", "ไม่ต้อง"), ("yes", "ต้องประเมิน"), req=True, help="ควรประเมินเมื่อมีข้อมูลอ่อนไหวจำนวนมาก ติดตามพฤติกรรม ใช้เทคโนโลยีใหม่ หรือตัดสินใจโดยอัตโนมัติ"),
    F("reviewedOn", "วันที่ตรวจ", "date", req=True, default="today", notAfter="today", width=6),
    F("reviewNote", "ความเห็นและคำแนะนำ", "textarea", help="ต้องเขียนเมื่อไม่เห็นชอบ"),
])
m.form("pdpa-look", "ทบทวนกิจกรรมประจำปี", [
    F("lookResult", "รายการนี้ยังตรงกับที่ทำอยู่หรือไม่", "radio", ("same", "ยังตรงทุกข้อ"), ("change", "มีบางข้อเปลี่ยนไป"), ("stop", "เลิกทำแล้ว"), req=True),
    show(note("lookChange", "ส่งแบบทบทวนนี้ก่อน แล้วเปิดเรื่องและกดปุ่ม **แก้ไขรายการ** เพื่อแก้รายละเอียดและส่งให้ตรวจใหม่"), ("lookResult", "eq", "change")),
    show(note("lookStop", "ส่งแบบทบทวนนี้ก่อน แล้วเปิดเรื่องและกดปุ่ม **เลิกกิจกรรม** เพื่อบันทึกวันที่เลิกและสิ่งที่ทำกับข้อมูลที่เก็บไว้"), ("lookResult", "eq", "stop")),
    F("lookNote", "สิ่งที่พบ", "textarea"),
])
m.form("pdpa-end", "เลิกกิจกรรม", [
    F("endedOn", "เลิกเมื่อ", "date", req=True, default="today", notAfter="today"),
    F("endedData", "ข้อมูลที่เก็บไว้", "radio", ("destroyed", "ทำลายแล้ว"), ("kept", "เก็บต่อจนครบกำหนด"), ("moved", "ย้ายไปอยู่กับกิจกรรมอื่น"), req=True),
    F("endedNote", "รายละเอียด", "textarea", req=True, help="วิธีทำลาย วันครบกำหนด หรือชื่อกิจกรรมที่รับข้อมูลไป"),
])
m.form("pdpa-change", "แก้ไขรายการ", [F("changeWhy", "แก้ไขเพราะ", "textarea", req=True, help="เช่น เก็บข้อมูลเพิ่ม เปลี่ยนระบบที่เก็บ เปลี่ยนผู้รับข้อมูล")])

act = [
    dict(key="describe", name="บันทึกรายละเอียด", kind="primary", color="7", steps=[
        dict(key="fill", name="บันทึกรายละเอียดกิจกรรม", kind="task", doer="requester", form="pdpa-activity", sla="P14D")]),
    dict(key="review", name="ตรวจสอบ", kind="primary", color="4", steps=[
        dict(key="check", name="ตรวจรายการกิจกรรม", kind="approval", role="pdpa-dpo", form="pdpa-review", sla="P7D", sendBack="fill", onReject="refused", notSame=["requester"])]),
    dict(key="inuse", name="ใช้งานอยู่", kind="primary", color="3", steps=[
        dict(key="look-again", name="ทบทวนกิจกรรมประจำปี", kind="task", doer="requester", form="pdpa-look", repeat=dict(every=12, unit="month", times=10, first="later", within=30))]),
    dict(key="done", name="ครบรอบทบทวน", kind="resolution", color="8", steps=[]),
    dict(key="refused", name="ไม่เห็นชอบ", kind="alternate", color="5", steps=[]),
    dict(key="ended", name="เลิกกิจกรรมแล้ว", kind="alternate", color="8", steps=[]),
]
m.type("pdpa-activity", "กิจกรรมที่ใช้ข้อมูลส่วนบุคคล", "ข้อมูลส่วนบุคคล", "ROPA", act, {
    "titleFrom": "activityName",
    "data": [
        {"key": "activityName", "form": "pdpa-activity", "searchable": True},
        {"key": "unit", "form": "pdpa-activity", "summary": True},
        {"key": "basis", "form": "pdpa-activity", "summary": True},
        {"key": "sensitive", "form": "pdpa-activity", "summary": True},
        {"key": "reviewedOn", "form": "pdpa-review", "summary": True},
    ],
    "rules": [
        {"when": "check_approved == false", "check": 'trim(reviewNote ?? "") != ""', "message": "เขียนเหตุผลที่ไม่เห็นชอบ"},
        {"when": 'basis == "legitimate"', "check": 'len(trim(basisNote ?? "")) >= 20', "message": "ฐานประโยชน์โดยชอบด้วยกฎหมายต้องเขียนเหตุผลที่ชั่งน้ำหนักกับสิทธิของเจ้าของข้อมูล"},
    ],
    "actions": [
        {"key": "change", "label": "แก้ไขรายการ", "kind": "stage", "target": "describe", "formKey": "pdpa-change", "stages": ["inuse"], "confirm": True},
        {"key": "end", "label": "เลิกกิจกรรม", "kind": "stage", "target": "ended", "formKey": "pdpa-end", "stages": ["inuse"], "confirm": True},
    ],
    "reasons": ["วัตถุประสงค์ยังไม่ชัดเจน", "ฐานทางกฎหมายไม่ตรงกับกิจกรรม", "ระบุข้อมูลไม่ครบ", "ระยะเวลาเก็บยังไม่มีเหตุผลรองรับ"],
    "notices": [
        {"key": "dpia", "when": "yes", "step": "check", "to": [{"kind": "requester"}], "subject": T("ผลตรวจรายการกิจกรรม {{activityName}}", "Result of the check: {{activityName}}"),
         "body": T("เจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคลเห็นชอบรายการนี้แล้ว เปิดเรื่องเพื่อดูความเห็นและดูว่าต้องประเมินผลกระทบด้วยหรือไม่", "The data protection officer agreed. Open the case to read the advice and whether an impact assessment is needed.")},
    ],
}, {"fill": {"escalate": REMIND}, "check": {"escalate": REMIND_DPO}, "look_again": {"escalate": REMIND}})

# ---- 2 the impact assessment

def q(key, label, *answers): return {"key": key, "label": label, "options": [{"value": str(i), "label": a, "points": i} for i, a in enumerate(answers)]}

MEASURE = [F("risk", "ความเสี่ยงที่พบ", req=True), F("measure", "มาตรการที่จะทำ", req=True), F("who", "ผู้รับผิดชอบ", "user", req=True), F("due", "แล้วเสร็จภายใน", "date", req=True)]
m.form("pdpa-assess", "แบบประเมินผลกระทบต่อเจ้าของข้อมูล", [
    show(F("againWhy", "มีผู้ส่งกลับให้แก้เพราะ", "display"), ("againWhy", "filled")),
    sec("a1", "เรื่องที่ประเมิน"),
    F("subject", "ชื่อโครงการหรือกิจกรรม", req=True, maxLen=150),
    F("unit", "หน่วยงานเจ้าของเรื่อง", "select", req=True, width=6, **{"from": UNITS}, other=True),
    F("startPlan", "จะเริ่มใช้ข้อมูลเมื่อ", "date", width=6),
    F("what", "จะทำอะไรกับข้อมูลใด", "textarea", req=True, minLen=30, help="ใครเก็บ เก็บอะไร จากใคร ส่งต่อให้ใคร เก็บที่ไหน"),
    F("need", "จำเป็นอย่างไร และมีวิธีที่ใช้ข้อมูลน้อยกว่านี้หรือไม่", "textarea", req=True, minLen=20),
    sec("a2", "ระดับความเสี่ยง", "เลือกคำตอบที่ใกล้เคียงที่สุด ระบบรวมคะแนนและบอกระดับให้ รวมได้ 0 ถึง 7 เป็นความเสี่ยงต่ำ 8 ถึง 12 ปานกลาง 13 ขึ้นไปสูง"),
    F("risk", "คำถามประเมินความเสี่ยง", "score", req=True, questions=[
        q("kind", "ข้อมูลที่ใช้", "ข้อมูลติดต่อทั่วไป", "เลขประจำตัวหรือข้อมูลการเงิน", "มีข้อมูลอ่อนไหวบางส่วน", "ข้อมูลอ่อนไหวเป็นหลัก"),
        q("many", "จำนวนเจ้าของข้อมูล", "ไม่เกิน 100 คน", "ไม่เกิน 1,000 คน", "ไม่เกิน 100,000 คน", "มากกว่า 100,000 คน"),
        q("weak", "กลุ่มที่ต้องดูแลเป็นพิเศษ เช่น ผู้เยาว์ ผู้ป่วย", "ไม่มี", "มีบ้าง", "มีมาก", "เป็นกลุ่มหลัก"),
        q("share", "การส่งต่อข้อมูล", "ไม่ส่งออกนอกหน่วยงาน", "ส่งให้หน่วยงานรัฐตามกฎหมาย", "ใช้ผู้รับจ้างประมวลผล", "ส่งไปต่างประเทศ หรือเปิดให้หลายฝ่ายใช้"),
        q("auto", "การติดตามหรือตัดสินใจโดยอัตโนมัติ", "ไม่มี", "ใช้ช่วยคัดกรอง แต่คนตัดสินใจ", "ติดตามพฤติกรรมเป็นประจำ", "ระบบตัดสินใจเองและมีผลต่อบุคคล"),
        q("harm", "ถ้าข้อมูลรั่วไหล เจ้าของข้อมูลเสียหายอย่างไร", "แทบไม่มีผล", "รำคาญหรือเสียเวลา", "เสียเงินหรือเสียชื่อเสียง", "กระทบความปลอดภัย การงาน หรือสิทธิ"),
    ]),
    sec("a3", "มาตรการลดความเสี่ยง", "ความเสี่ยงปานกลางขึ้นไปต้องมีอย่างน้อยหนึ่งมาตรการ"),
    F("measures", "มาตรการ", "table", rowNo=True, columns=MEASURE),
    F("papers", "เอกสารประกอบ", "file", accept=["pdf", "word", "sheet", "image"], maxMB=20, max=5),
], layout="steps")
m.form("pdpa-again", "ส่งกลับให้ประเมินใหม่", [F("againWhy", "ต้องแก้อะไร", "textarea", req=True, minLen=5, help="เมื่อแก้แล้วเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคลจะให้ความเห็นใหม่ก่อนตัดสินใจ")])
m.form("pdpa-opinion", "ความเห็นของเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล", [
    F("opinion", "ความเห็น", "radio", ("go", "ทำได้"), ("measures", "ทำได้เมื่อทำตามมาตรการ"), ("stop", "ไม่ควรทำ"), req=True),
    F("opinionNote", "เหตุผลและข้อแนะนำ", "textarea", req=True, minLen=10),
])
m.form("pdpa-decide", "การตัดสินใจ", [F("decideNote", "เหตุผลหรือเงื่อนไข", "textarea", help="ต้องเขียนเมื่อไม่อนุมัติ")])
DONE = F("done", "ผล", "select", ("wait", "ยังไม่เริ่ม", "8"), ("doing", "กำลังทำ", "4"), ("yes", "เสร็จแล้ว", "3"))
m.form("pdpa-carry", "ผลการทำตามมาตรการ", [
    F("measures", "มาตรการ", "table", rowNo=True, fixedRows=True, columns=[*[dict(c, readOnly=True) for c in MEASURE], DONE, F("doneOn", "เสร็จเมื่อ", "date", notAfter="today"), F("doneNote", "หมายเหตุ")]),
    F("carryNote", "สรุปผล", "textarea"),
])
m.form("pdpa-verify", "ตรวจผลการทำตามมาตรการ", [F("verifyNote", "ความเห็น", "textarea", help="ต้องเขียนเมื่อส่งกลับไปทำต่อ")])

HAS = "len(measures ?? []) > 0"
dpia = [
    dict(key="prepare", name="ประเมิน", kind="primary", color="7", steps=[
        dict(key="assess", name="ทำแบบประเมินผลกระทบ", kind="task", doer="requester", form="pdpa-assess", sla="P14D")]),
    dict(key="opinion", name="ขอความเห็น", kind="primary", color="4", steps=[
        dict(key="advise", name="ให้ความเห็นต่อการประเมิน", kind="task", role="pdpa-dpo", form="pdpa-opinion", sla="P7D", sendBack="assess", notSame=["requester"])]),
    dict(key="decision", name="ตัดสินใจ", kind="primary", color="6", steps=[
        dict(key="decide", name="ตัดสินใจว่าจะทำหรือไม่", kind="approval", role="pdpa-head", form="pdpa-decide", sla="P7D", sendBack="advise", onReject="refused", notSame=["requester"])]),
    dict(key="measures", name="ทำตามมาตรการ", kind="primary", color="2", steps=[
        dict(key="carry", name="ทำตามมาตรการและรายงานผล", kind="task", doer="requester", form="pdpa-carry", sla="P90D", when=HAS),
        dict(key="verify", name="ตรวจผลการทำตามมาตรการ", kind="approval", role="pdpa-dpo", form="pdpa-verify", sla="P7D", when=HAS, onReject="carry", notSame=["requester"])]),
    dict(key="done", name="เสร็จสิ้น", kind="resolution", color="3", steps=[]),
    dict(key="refused", name="ไม่อนุมัติ", kind="alternate", color="5", steps=[]),
]
m.type("pdpa-assessment", "ประเมินผลกระทบด้านข้อมูลส่วนบุคคล", "ข้อมูลส่วนบุคคล", "DPIA", dpia, {
    "titleFrom": "subject",
    "data": [
        {"key": "subject", "form": "pdpa-assess", "searchable": True},
        {"key": "unit", "form": "pdpa-assess", "summary": True},
        {"key": "riskLevel", "label": "ระดับความเสี่ยง", "type": "enum", "summary": True, "options": opts(("low", "ต่ำ", "3"), ("medium", "ปานกลาง", "4"), ("high", "สูง", "5")),
         "calc": 'risk_score == nil ? nil : risk_score >= 13 ? "high" : risk_score >= 8 ? "medium" : "low"'},
        {"key": "resultText", "label": "ผลการตัดสินใจ", "type": "text", "calc": 'decide_approved == nil ? nil : decide_approved ? "อนุมัติให้ดำเนินการ" : "ไม่อนุมัติ"'},
        {"key": "measureText", "label": "มาตรการที่ต้องทำ", "type": "longtext", "calc": 'len(measures ?? []) == 0 ? "ไม่มีมาตรการเพิ่มเติม" : join(map(measures, {"- " + string(.measure) + " (ภายใน " + string(int(split(.due, "-")[2])) + "/" + split(.due, "-")[1] + "/" + string(int(split(.due, "-")[0]) + 543) + ")"}), "\\n")'},
        {"key": "decideText", "label": "เหตุผลหรือเงื่อนไข (ในหนังสือ)", "type": "longtext", "calc": 'trim(decideNote ?? "") == "" ? "ไม่มี" : decideNote'},
    ],
    "rules": [
        {"when": 'riskLevel in ["medium", "high"]', "check": HAS, "message": "ความเสี่ยงปานกลางขึ้นไปต้องมีอย่างน้อยหนึ่งมาตรการ"},
        {"when": "decide_approved == false", "check": 'trim(decideNote ?? "") != ""', "message": "เขียนเหตุผลที่ไม่อนุมัติ"},
        {"when": "verify_approved == false", "check": 'trim(verifyNote ?? "") != ""', "message": "เขียนว่ายังขาดอะไร"},
        {"when": "any(measures ?? [], {.done == \"yes\"})", "check": 'all(filter(measures ?? [], {.done == "yes"}), {(.doneOn ?? "") != ""})', "message": "ใส่วันที่เสร็จของมาตรการที่เสร็จแล้ว"},
    ],
    "actions": [{"key": "again", "label": "ส่งกลับให้ประเมินใหม่", "kind": "stage", "target": "prepare", "formKey": "pdpa-again", "stages": ["decision"], "roles": ["pdpa-head"], "confirm": True},
                {"key": "progress", "label": "บันทึกความคืบหน้าของมาตรการ", "kind": "update", "formKey": "pdpa-carry", "stages": ["measures"]}],
    "reasons": ["อธิบายการใช้ข้อมูลยังไม่ครบ", "คะแนนความเสี่ยงไม่ตรงกับที่อธิบาย", "มาตรการยังไม่พอ"],
    "letters": [{"key": "result", "name": "ผลการประเมินผลกระทบด้านข้อมูลส่วนบุคคล", "stages": ["decision", "measures", "done", "refused"], "shows": ["resultText"],
                 "auto": [{"step": "decide", "when": w, "signer": {"kind": "doer"}} for w in ("yes", "no")],
                 "body": "## ผลการประเมินผลกระทบด้านข้อมูลส่วนบุคคล\n\nเลขที่ {{letter.no}}\n\nวันที่ {{letter.date}}\n\n**เรื่องที่ประเมิน** {{subject}}\n\n**หน่วยงานเจ้าของเรื่อง** {{unit}}\n\n**ระดับความเสี่ยง** {{riskLevel}} ({{risk_score}} จาก 18 คะแนน)\n\n**ความเห็นของเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล** {{opinion}}\n\n{{opinionNote}}\n\n**ผลการตัดสินใจ** {{resultText}}\n\n**เหตุผลหรือเงื่อนไข** {{decideText}}\n\n**มาตรการที่ต้องทำ**\n\n{{measureText}}\n\nลงชื่อ {{letter.by}}\n\nเลขที่เรื่อง {{case.number}}"}],
}, {"assess": {"escalate": REMIND}, "advise": {"escalate": REMIND_DPO}, "carry": {"escalate": REMIND}, "verify": {"escalate": REMIND_DPO}})

# ---- what people see

OPEN = [rule("data.measures.due", "lt", "today"), rule("data.measures.done", "ne", "yes")]
m.dashboard("pdpa-overview", "ภาพรวมงานข้อมูลส่วนบุคคล", [
    {"id": "units", "type": "chart", "chart": "stacked", "title": "กิจกรรมตามหน่วยงานและขั้น", "w": 7, "process": "pdpa-activity", "groupBy": "data.unit", "splitBy": "stage", "dateField": "any", "measures": [count("กิจกรรม")]},
    {"id": "basis", "type": "chart", "chart": "table", "title": "กิจกรรมที่ใช้งานอยู่ตามฐานทางกฎหมาย", "w": 5, "process": "pdpa-activity", "groupBy": "data.basis", "dateField": "any", "where": [rule("stage", "eq", "inuse")], "measures": [count("กิจกรรม")]},
    {"id": "sensitive", "type": "chart", "chart": "table", "title": "กิจกรรมที่มีข้อมูลอ่อนไหวตามหน่วยงาน", "w": 5, "process": "pdpa-activity", "groupBy": "data.unit", "dateField": "any", "where": [rule("data.sensitive", "eq", "yes"), rule("stage", "in", "describe,review,inuse")], "measures": [count("กิจกรรม")]},
    {"id": "levels", "type": "chart", "chart": "stacked", "title": "การประเมินผลกระทบตามระดับความเสี่ยงและขั้น", "w": 7, "process": "pdpa-assessment", "groupBy": "data.riskLevel", "splitBy": "stage", "dateField": "any", "where": [rule("data.riskLevel", "filled")], "measures": [count("การประเมิน")]},
    {"id": "late", "type": "chart", "chart": "table", "title": "มาตรการที่เกินกำหนด แยกตามผู้รับผิดชอบ", "w": 6, "process": "pdpa-assessment", "rows": "data.measures", "groupBy": "data.measures.who", "dateField": "any", "where": [rule("stage", "eq", "measures"), *OPEN], "measures": [count("มาตรการ")], "help": "นับเฉพาะเรื่องที่อนุมัติแล้วและอยู่ในขั้นทำตามมาตรการ"},
    {"id": "state", "type": "chart", "chart": "bars", "title": "มาตรการตามผล", "w": 6, "process": "pdpa-assessment", "rows": "data.measures", "groupBy": "data.measures.done", "dateField": "any", "where": [rule("stage", "in", "measures,done")], "measures": [count("มาตรการ")]},
    {"id": "high", "type": "cases", "title": "การประเมินความเสี่ยงสูงที่ยังไม่เสร็จ", "w": 12, "process": "pdpa-assessment", "dateField": "any", "where": [rule("data.riskLevel", "eq", "high"), rule("status", "eq", "running")], "columns": ["data.unit", "stage", "dueAt"], "limit": 10},
], days=365)

m.report("pdpa-register", "ทะเบียนกิจกรรมที่ใช้ข้อมูลส่วนบุคคล", description="รายการที่ตรวจแล้วและใช้งานอยู่ ใช้ประกอบบันทึกรายการตามมาตรา 39", process="pdpa-activity",
         where=[rule("stage", "eq", "inuse")], **{"from": "now-3650d"}, dateField="created",
         columns=["number", "title", "data.unit", "data.purpose", "data.basis", "data.subjects", "data.dataKinds", "data.sensitive", "data.recipients", "data.abroad", "data.keepYears", "data.security", "data.reviewedOn"], groupBy="data.unit")

m.page("pdpa-home", "หน้าแรกงานข้อมูลส่วนบุคคล", [
    [{"widget": "heading", "width": 12, "title": "งานข้อมูลส่วนบุคคล", "titleEn": "Personal data work", "text": "ลงทะเบียนกิจกรรมที่ใช้ข้อมูลส่วนบุคคลของหน่วยงาน และประเมินผลกระทบก่อนเริ่มเรื่องที่มีความเสี่ยง", "textEn": "Register what your unit does with personal data, and assess the impact before starting something risky."}],
    [{"widget": "button", "width": 6, "title": "ลงทะเบียนกิจกรรมใหม่", "titleEn": "Register an activity", "url": "/cases/new?type=pdpa-activity", "text": "ใช้เวลาประมาณ 15 นาที บันทึกร่างไว้แล้วกลับมาทำต่อได้", "textEn": "About 15 minutes. You can save a draft and go on later."},
     {"widget": "button", "width": 6, "title": "เริ่มประเมินผลกระทบ", "titleEn": "Start an impact assessment", "url": "/cases/new?type=pdpa-assessment", "text": "ใช้เมื่อเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคลแนะนำ หรือเมื่อเริ่มโครงการใหม่ที่มีความเสี่ยง", "textEn": "When the data protection officer advises it, or for a new project with risks."}],
    [{"widget": "worklist", "width": 6}, {"widget": "list", "width": 6, "ref": "pdpa-mine"}],
    [{"widget": "faq", "width": 12, "title": "คำถามที่พบบ่อย", "titleEn": "Questions", "items": [
        {"title": "ต้องลงทะเบียนอะไรบ้าง", "titleEn": "What has to be registered?", "text": "งานทุกเรื่องที่เก็บ ใช้ หรือส่งต่อข้อมูลที่ระบุตัวบุคคลได้ ทั้งในระบบและในกระดาษ หนึ่งวัตถุประสงค์ต่อหนึ่งรายการ", "textEn": "Everything that keeps, uses or passes on data about a person, in systems and on paper. One entry for each purpose."},
        {"title": "คำขอของเจ้าของข้อมูล และเหตุข้อมูลรั่วไหล แจ้งที่ไหน", "titleEn": "Where do requests of people and breaches go?", "text": "มีในระบบอยู่แล้ว ที่เมนูผู้ดูแลระบบ หัวข้อข้อมูลส่วนบุคคล เจ้าของข้อมูลที่มีบัญชีส่งคำขอเองได้ที่หน้าข้อมูลส่วนบุคคลของฉัน", "textEn": "They are in the platform already: Admin, Personal data. A person with an account asks under My personal data."}]}]])

BOTH = "pdpa-activity,pdpa-assessment"
m.app({
    "name": T("งานข้อมูลส่วนบุคคล", "Personal data work"), "description": "ทะเบียนกิจกรรมที่ใช้ข้อมูลส่วนบุคคล และการประเมินผลกระทบ",
    "parts": [{"process": "pdpa-activity", "prefix": "ROPA", "rules": [{"role": "*", "create": True}, {"role": "pdpa-dpo", "see": "all", "manage": True}, {"role": "pdpa-head", "see": "all"}]},
              {"process": "pdpa-assessment", "prefix": "DPIA", "rules": [{"role": "*", "create": True}, {"role": "pdpa-dpo", "see": "all", "manage": True}, {"role": "pdpa-head", "see": "all"}]}],
    "roles": [{"key": "pdpa-dpo", "name": T("เจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล", "Data protection officer"), "roles": ["pdpa-dpo"]},
              {"key": "pdpa-head", "name": T("ผู้ตัดสินใจเรื่องข้อมูลส่วนบุคคล", "Decides on personal data"), "roles": ["pdpa-head"]}],
    "menu": [{"key": "home", "label": T("หน้าแรก", "Home"), "kind": "home"}, {"key": "work", "label": T("งานของฉัน", "My work"), "kind": "work"},
             {"key": "mine", "label": T("รายการของฉัน", "My entries"), "kind": "list", "ref": "pdpa-mine"},
             {"key": "register", "label": T("ทะเบียนกิจกรรม", "Register of activities"), "kind": "list", "ref": "pdpa-register-list", "roles": ["pdpa-dpo", "pdpa-head"], "group": T("ดูแลทั้งองค์กร", "The whole organisation")},
             {"key": "waiting", "label": T("รอเจ้าหน้าที่ตรวจ", "Waiting for a check"), "kind": "list", "ref": "pdpa-waiting", "count": "own", "roles": ["pdpa-dpo"], "group": T("ดูแลทั้งองค์กร", "The whole organisation")},
             {"key": "assessments", "label": T("การประเมินผลกระทบ", "Impact assessments"), "kind": "list", "ref": "pdpa-assessments", "roles": ["pdpa-dpo", "pdpa-head"], "group": T("ดูแลทั้งองค์กร", "The whole organisation")},
             {"key": "overview", "label": T("ภาพรวม", "Overview"), "kind": "dashboard", "ref": "pdpa-overview", "roles": ["pdpa-dpo", "pdpa-head"], "group": T("ดูแลทั้งองค์กร", "The whole organisation")},
             {"key": "report", "label": T("พิมพ์ทะเบียนกิจกรรม", "Print the register"), "kind": "report", "ref": "pdpa-register", "roles": ["pdpa-dpo", "pdpa-head"], "group": T("ดูแลทั้งองค์กร", "The whole organisation")}],
    "homes": [{"kind": "page", "ref": "pdpa-home"}],
    "lists": [cases("pdpa-mine", "รายการของฉัน", "My entries", BOTH, ["title", "caseType", "stage", "step", "updatedAt"], scope="mine", sortBy="updatedAt", sortDesc=True),
              cases("pdpa-register-list", "ทะเบียนกิจกรรม", "Register of activities", "pdpa-activity", ["number", "title", "data.unit", "data.basis", "data.sensitive", "stage", "data.reviewedOn"], groupBy="data.unit"),
              cases("pdpa-waiting", "รอเจ้าหน้าที่ตรวจ", "Waiting for a check", BOTH, ["number", "title", "caseType", "data.unit", "step", "dueAt"], where=[rule("status", "eq", "running"), rule("stage", "in", "review,opinion")], sortBy="dueAt"),
              cases("pdpa-assessments", "การประเมินผลกระทบ", "Impact assessments", "pdpa-assessment", ["number", "title", "data.unit", "data.riskLevel", "stage", "step", "dueAt"], sortBy="updatedAt", sortDesc=True)],
    "notice": {"title": T("ประกาศความเป็นส่วนตัวของงานข้อมูลส่วนบุคคล", "Privacy notice"), "body": T(
        "ร่างตั้งต้น ให้หน่วยงานตรวจและเติมส่วนใน [ ] ก่อนใช้จริง\n\nแอปนี้เก็บชื่อผู้บันทึก ผู้ตรวจ และผู้รับผิดชอบมาตรการ เพื่อติดตามงานคุ้มครองข้อมูลส่วนบุคคลตามกฎหมาย ผู้ที่เห็นคือผู้เกี่ยวข้องกับเรื่องนั้นและเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล\n\nระยะเวลาเก็บ: [ระบุ]\n\nติดต่อเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล: [ระบุ]",
        "A first draft: check it and fill in what is in [ ] before use.\n\nThis app keeps the names of those who register, check and carry out measures, to follow the work the law asks for. Those concerned and the data protection officer see them.\n\nKept for: [fill in]\n\nData protection officer: [fill in]")},
})
m.starter(order=20, title=T("งานข้อมูลส่วนบุคคล (PDPA)", "Personal data work (PDPA)"), version="1.0.0",
    about=T("หน่วยงานลงทะเบียนกิจกรรมที่ใช้ข้อมูลส่วนบุคคลให้เจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคลตรวจ และทบทวนทุกปี เรื่องที่มีความเสี่ยงทำแบบประเมินผลกระทบ มีคะแนน ผู้ตัดสินใจ และติดตามมาตรการจนเสร็จ",
            "Units register what they do with personal data, the data protection officer checks it, and it is looked at again every year. Risky projects get an impact assessment with points, a decision and measures that are followed up."),
    builtIn=T("มีในระบบอยู่แล้วโดยไม่ต้องใช้แอปนี้ ที่ผู้ดูแลระบบ > ข้อมูลส่วนบุคคล ได้แก่ คำขอของเจ้าของข้อมูล การแจ้งเหตุรั่วไหล วัตถุประสงค์และความยินยอม ประกาศความเป็นส่วนตัว บันทึกกิจกรรมของแอปในระบบนี้ และการทำลายข้อมูลที่ครบกำหนด",
              "Already in the platform without this app, under Admin > Personal data: requests of the people concerned, breaches, purposes and consent, the privacy notice, the record of processing of the apps here, and the destruction of data past its time."),
    notes=T("ทะเบียนในแอปนี้คนเป็นผู้บันทึก ใช้กับงานนอกระบบได้ แต่ไม่ได้ดึงจากบันทึกกิจกรรมที่ระบบสร้างเอง ช่วงคะแนนความเสี่ยงและรายชื่อหน่วยงานเป็นค่าตั้งต้น ให้หน่วยงานปรับก่อนใช้ ทบทวนประจำปีตั้งไว้ 10 ครั้ง",
            "People fill in this register, also for work outside the platform; it does not copy the record the platform makes by itself. The bands of the points and the names of units are a start: change them first. The yearly look is planned ten times."))
