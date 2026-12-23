#!/usr/bin/env python3
"""Builds the D-BIS pack (Digital Budget Integration System, from the DGA TOR).

The five forms the TOR names, and where they are used:

  readiness self-assessment (annex E)        dbis-readiness-v2, dbis-readiness-result
  budget request, 7 parts + PDPA (annex D)   dbis-proposal-v2
  Project Profile (annex B, DGA check)       dbis-project-profile
  Project Charter (annex B)                  dbis-charter-v2, dbis-adjust-v2
  progress and indicator report (annex C)    dbis-progress-v2

The TOR gives the fields of the first two only. Profile, Charter and progress
report are our design; change them here or in the form designer.

Forms are not versioned with the flow, and an import overwrites a form with the
same key. Forms that changed since 1.0 therefore end in -v2, so that cases
opened on 1.0 keep the forms they were opened with.

Flows: dbis-budget-request (annex B) and dbis-monitoring (annex C), one
progress report per quarter, opened from an allocated request.

    python3 build.py          # writes the pack files and ../dbis.cmpack
"""
import json, os, sys, zipfile
from xml.sax.saxutils import escape

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "purchase-request"))
from build import bpmn, task  # same flow writer and layout as the sample pack


def F(key, label, type_, **kw):
    d = {"key": key, "label": label, "type": type_}
    d.update(kw)
    return d


def opts(*pairs):
    return [{"value": v, "label": l} for v, l in pairs]


lit = lambda v: json.dumps(v, ensure_ascii=False)  # JSON is valid in the expression language


def when(field, value=None, op="eq"):
    """Shown only when: the rule for the screen and the same test for the server."""
    rule = {"field": field, "op": op}
    if op == "filled":
        return {"show": {"rules": [rule]}, "visibleIf": f'({field} ?? "") != ""'}
    rule["value"] = value
    return {"show": {"rules": [rule]}, "visibleIf": f'{field} {"==" if op == "eq" else "!="} {json.dumps(value)}'}


# Reading a filled form: choices, numbers and tables are shown as text. The app
# greys out read-only inputs and does not mark the chosen option, so a script
# step writes the text to "<key>View" (view_lines) and the form shows that (ro).
PLAIN = ("text", "textarea", "date", "money", "display")


def needs_view(f):
    if f["type"] in ("section", "file", "display"):
        return False
    if f["type"] == "table":
        return "visibleIf" in f or any(c["type"] not in PLAIN for c in f["columns"])
    return "visibleIf" in f or f["type"] not in PLAIN


def ro(fields, page=None):
    """The same fields, to read only."""
    out = []
    for f in fields:
        view = needs_view(f)
        f = {k: v for k, v in f.items() if k not in ("required", "help", "pattern", "message", "min", "max", "show", "visibleIf")
             or (k in ("show", "visibleIf") and not view)}
        if page:
            f["page"] = page
        if view:
            f["key"] += "View"
            if f["key"] in CONDITIONAL_VIEWS:
                f.update(when(f["key"], op="filled"))
        if f["type"] == "table":
            f["columns"] = [F(c["key"], c["label"], "display") for c in f["columns"]]
            f["readOnly"] = True
        elif f["type"] == "file":
            f["readOnly"] = True
        elif f["type"] != "section":
            f = {k: v for k, v in f.items() if k != "options"}
            f["type"] = "display"
        out.append(f)
    return out


CONDITIONAL_VIEWS = set()
USED_ROWS = {"costItems": "(.amount ?? 0) != 0", "kpis": 'trim(string(.kpi ?? "")) != ""'}  # rows left empty are not shown to reviewers


def as_text(f, ref):
    """Expression: the text for the value `ref` of field f."""
    if f["type"] in ("select", "radio"):
        return f'({lit({o["value"]: o["label"] for o in f["options"]})}[string({ref} ?? "")] ?? "-")'
    if f["type"] == "number":
        return f'({ref} == nil ? "-" : type({ref}) == "string" ? {ref} : toJSON({ref}))'  # string() would give 1e+06
    return ref


def view_lines(fields):
    """Script lines that write the "<key>View" texts ro() shows."""
    lines = []
    for f in fields:
        if not needs_view(f):
            continue
        k = f["key"]
        if f["type"] == "table":
            rows = f"filter({k} ?? [], {{{USED_ROWS[k]}}})" if k in USED_ROWS else f"{k} ?? []"
            x = f"map({rows}, {{{{" + ", ".join(f'"{c["key"]}": {as_text(c, "." + c["key"])}' for c in f["columns"]) + "}})"
        elif f["type"] == "multiselect":
            x = f"join(map({k} ?? [], {{{lit({o['value']: o['label'] for o in f['options']})}[string(#)] ?? string(#)}}), \", \")"
        else:
            x = as_text(f, k)
        if "visibleIf" in f:
            CONDITIONAL_VIEWS.add(k + "View")
            x = f"({f['visibleIf']}) ? {x} : nil"
        lines.append(f"{k}View = {x}")
    return lines


def pick(fields, *keys):
    by = {f["key"]: f for f in fields}
    return [by[k] for k in keys]


def script(i, name, x, y, lines):
    """A script step: `name = expression` lines. Neither may hold a line break or a semicolon."""
    for l in lines:
        assert ";" not in l and "\n" not in l, l
    return {"id": i, "type": "scriptTask", "name": name, "x": x, "y": y,
            "inner": "<script>" + escape("\n".join(lines)) + "</script>"}


YESNO = opts(("1", "มีความพร้อม (1 คะแนน)"), ("0", "ยังไม่พร้อม (0 คะแนน)"))
MINISTRIES = opts(
    ("des", "กระทรวงดิจิทัลเพื่อเศรษฐกิจและสังคม"), ("moi", "กระทรวงมหาดไทย"),
    ("mof", "กระทรวงการคลัง"), ("moph", "กระทรวงสาธารณสุข"), ("moe", "กระทรวงศึกษาธิการ"),
    ("mol", "กระทรวงแรงงาน"), ("moac", "กระทรวงเกษตรและสหกรณ์"), ("opm", "สำนักนายกรัฐมนตรี"),
    ("mod", "กระทรวงกลาโหม"), ("mfa", "กระทรวงการต่างประเทศ"), ("mots", "กระทรวงการท่องเที่ยวและกีฬา"),
    ("msdhs", "กระทรวงการพัฒนาสังคมและความมั่นคงของมนุษย์"), ("mhesi", "กระทรวงการอุดมศึกษา วิทยาศาสตร์ วิจัยและนวัตกรรม"),
    ("mot", "กระทรวงคมนาคม"), ("mnre", "กระทรวงทรัพยากรธรรมชาติและสิ่งแวดล้อม"), ("moen", "กระทรวงพลังงาน"),
    ("moc", "กระทรวงพาณิชย์"), ("moj", "กระทรวงยุติธรรม"), ("mcu", "กระทรวงวัฒนธรรม"), ("mind", "กระทรวงอุตสาหกรรม"),
    ("other", "หน่วยงานอื่น"))
STRATEGIES = opts(
    ("s1", "ยุทธศาสตร์ที่ 1: ยกระดับการเปลี่ยนผ่านดิจิทัลภาครัฐเพื่อการบริหารงานที่ยืดหยุ่น คล่องตัว และขยายสู่หน่วยงานภาครัฐระดับท้องถิ่น"),
    ("s2", "ยุทธศาสตร์ที่ 2: พัฒนาบริการที่สะดวกเข้าถึงง่าย"),
    ("s3", "ยุทธศาสตร์ที่ 3: สร้างมูลค่าเพิ่มและอำนวยความสะดวกแก่ภาคธุรกิจ"),
    ("s4", "ยุทธศาสตร์ที่ 4: ส่งเสริมการมีส่วนร่วมของประชาชนและเปิดเผยข้อมูลเปิดภาครัฐ"))
PROJECT_TYPES = opts(("new", "โครงการใหม่"), ("cont_plan", "โครงการต่อเนื่องภายใต้แผนงานบูรณาการรัฐบาลดิจิทัล"),
                     ("cont_agency", "โครงการต่อเนื่องจากการดำเนินงานของหน่วยงาน"))
YEARS = opts(*[(str(y), f"ปีงบประมาณ {y}") for y in range(2570, 2563, -1)])
QUARTERS = opts(("q1", "ไตรมาส 1"), ("q2", "ไตรมาส 2"), ("q3", "ไตรมาส 3"), ("q4", "ไตรมาส 4"))
STATUSES = opts(("on_track", "เป็นไปตามแผน"), ("delayed", "ล่าช้ากว่าแผน"), ("done", "แล้วเสร็จ"), ("stopped", "ยุติโครงการ"))
CATEGORIES = opts(("opex", "งบดำเนินงาน"), ("capex", "งบลงทุน"), ("subsidy", "งบเงินอุดหนุน"), ("other", "งบรายจ่ายอื่น"))
KPI_KINDS = opts(("mandatory", "ตามที่แผนงานกำหนด (บังคับ)"), ("agency", "ตามที่หน่วยงานระบุ"))
KPI_KINDS_SHORT = opts(("mandatory", "บังคับ"), ("agency", "หน่วยงานระบุ"))  # for the wide tables
KPI_DIRECTIONS = opts(("min", "ไม่น้อยกว่า"), ("max", "ไม่เกิน"))
LEVELS = opts(("high", "สูง"), ("medium", "ปานกลาง"), ("low", "ต่ำ"))
MILLION = "ล้านบาท (ทศนิยม 4 ตำแหน่ง)"

# ---- lists printed in the TOR; the script steps put them in the form as first rows
READINESS = [  # annex E: question, advice when the answer is "not ready"
    ("โครงการมีความสอดคล้องกับแผนพัฒนารัฐบาลดิจิทัลของประเทศไทย พ.ศ. 2566-2570 และยุทธศาสตร์ชาติ",
     "ทบทวนวัตถุประสงค์ของโครงการ และระบุยุทธศาสตร์ในแผนพัฒนารัฐบาลดิจิทัลฯ ที่โครงการสนับสนุน"),
    ("โครงการมีการบูรณาการข้อมูลหรือกระบวนงานร่วมกับหน่วยงานภาครัฐอื่น",
     "ระบุหน่วยงานร่วมบูรณาการ ขอบเขตความรับผิดชอบ และหารือกับหน่วยงานนั้นก่อนยื่นคำขอ"),
    ("โครงการมีการออกแบบระบบสอดคล้องกับนโยบายคลาวด์เป็นหลัก (Cloud First Policy) หรือพิจารณาการใช้บริการ GDCC",
     "ปรับแบบระบบให้ใช้คลาวด์ และสอบถามรายการบริการของ GDCC ก่อนจัดทำงบประมาณ"),
    ("โครงการมีการเตรียมความพร้อมด้านการเปิดเผยข้อมูล (Open Data) หรือการเชื่อมโยงข้อมูล (API)",
     "จัดทำรายการชุดข้อมูลที่จะเปิดเผยหรือเชื่อมโยง พร้อมผู้รับผิดชอบข้อมูล"),
    ("โครงการมีมาตรการรองรับกฎหมายคุ้มครองข้อมูลส่วนบุคคล (PDPA) และมาตรฐานการรักษาความมั่นคงปลอดภัยทางไซเบอร์",
     "จัดทำมาตรการคุ้มครองข้อมูลส่วนบุคคลและแผนความมั่นคงปลอดภัยไซเบอร์ของระบบ"),
    ("โครงการมีการกำหนดผลผลิต (Output) ผลลัพธ์ (Outcome) ตัวชี้วัด และการประเมินความคุ้มค่าอย่างเป็นรูปธรรม",
     "กำหนดตัวชี้วัดพร้อมค่าเป้าหมายที่วัดได้ และประเมินความคุ้มค่าของโครงการ"),
    ("หน่วยงานมีความพร้อมด้านบุคลากรผู้รับผิดชอบโครงการ และมีร่างรายละเอียดขอบเขตของงาน (TOR)",
     "แต่งตั้งผู้รับผิดชอบโครงการ และจัดทำร่าง TOR ให้แล้วเสร็จ"),
]
KPI_ROWS = [
    {"kind": "mandatory", "kpi": "ความสำเร็จของการพัฒนาโครงสร้างพื้นฐาน/มาตรฐานที่พร้อมให้ใช้บริการตามแผนที่กำหนด", "target": 100},
    {"kind": "mandatory", "kpi": "มีจำนวนผู้ใช้บริการดิจิทัลตามเป้าหมายเพิ่มขึ้น และพร้อมรองรับการให้บริการทุกกรมที่เกี่ยวข้องหรือหน่วยงานเทียบเท่า", "target": 10},
    {"kind": "agency"}]  # the printed form has a third, optional row
BENEFICIARY_ROWS = [{"group": g} for g in ("หน่วยงานรัฐ", "ประชาชน", "ผู้ประกอบการ", "มีผู้ได้รับผลประโยชน์มากกว่า 1 ฝ่าย")]
PLAN_ROWS = [{"activity": a} for a in (
    "ศึกษา/วิเคราะห์/ดำเนินการตามกระบวนการจัดซื้อจัดจ้าง/ลงนามในสัญญา",
    "เริ่มพัฒนาระบบ/แสดงความก้าวหน้าในการพัฒนาระบบ ร้อยละ 50 (ระยะการดำเนินงานแรกของแผน)",
    "ความก้าวหน้าในการพัฒนาระบบร้อยละ 50 (ระยะการดำเนินงานที่เหลือของแผน)",
    "หน่วยงานมีการทดสอบระบบ/ประเมินผลระบบ/ปรับแก้ไขตามขอบเขตของงาน",
    "ระบบพัฒนาแล้วเสร็จ/อบรมเจ้าหน้าที่ในการใช้งาน/เปิดใช้ระบบ")]
COST_ROWS = [{"category": c, "item": i} for c, items in (
    ("opex", ("1.1.1 ค่าเบี้ยประชุม", "1.1.2 ค่าอาหารทำการนอกเวลา", "1.1.3 ค่าตอบแทนอื่น ๆ",
              "1.2.1 ค่าเบี้ยเลี้ยง ค่าเช่าที่พัก และค่าพาหนะ", "1.2.2 ค่าเช่าทรัพย์สิน", "1.2.3 ค่าจ้างเหมาบริการ",
              "1.2.4 ค่าใช้จ่ายในการฝึกอบรมและสัมมนา", "1.2.5 ค่าใช้จ่ายในการประชาสัมพันธ์", "1.2.6 ค่าใช้สอยอื่น ๆ",
              "1.2.7 ค่าใช้สอยลักษณะลงทุน - ค่าใช้บริการคลาวด์ (IaaS/PaaS/SaaS)",
              "1.3.1 ค่าวัสดุสำนักงาน", "1.3.2 ค่าวัสดุคอมพิวเตอร์", "1.3.3 ค่าวัสดุอื่น ๆ")),
    ("capex", ("2.1.1 ค่าครุภัณฑ์คอมพิวเตอร์", "2.1.2 ค่าครุภัณฑ์โฆษณาและเผยแพร่", "2.1.3 ค่าครุภัณฑ์ไฟฟ้า",
               "2.1.4 ค่าครุภัณฑ์สำนักงาน", "2.1.5 ค่าครุภัณฑ์อื่น ๆ")),
    ("subsidy", ("3.1 เงินอุดหนุนทั่วไป", "3.2 เงินอุดหนุนเฉพาะกิจ")),
    ("other", ("4.1.1 ค่าจ้างที่ปรึกษาโครงการ (ศึกษา และจัดทำแบบจำลองข้อมูล)", "4.2.1 ค่าใช้จ่ายสมทบกิจกรรม"))) for i in items]
MANY = "อื่น ๆ (โปรดระบุในรายละเอียด มีหลายรายการได้)"
CLOUD_ITEMS = opts(
    ("i1", "IaaS 1.1 Cloud Service (ระบุจำนวน VM/vCPU/Ram/Storage)"),
    ("i2", "IaaS 1.2 Public cloud (เช่น AWS, HUAWEI, ALIBABA, ORACLE, TENCENT, AZURE, NT, INET, CloudHM (UIH), NIPA, PROEN, KSC)"),
    ("i3", "IaaS 1.3 GPU cloud (ระบุจำนวน VM/vCPU/Ram/Storage/Card)"), ("i4", "IaaS 1.4 Security Service (เช่น antivirus, malware, DDOS, WAF)"),
    ("i5", "IaaS 1.5 VPN, IPS, firewall, CDN"), ("i6", "IaaS 1.6 " + MANY),
    ("p1", "PaaS 1. Cloud Platform (เช่น AWS, HUAWEI, ALIBABA, ORACLE, TENCENT, AZURE)"),
    ("p2", "PaaS 2. AI Platform (เช่น Face Verification, Face Recognition)"), ("p3", "PaaS 3. Big Data Platform (เช่น Cloudera, Alteryx, Tableau)"),
    ("p4", "PaaS 4. Active Directory"), ("p5", "PaaS 5. DNS"), ("p6", "PaaS 6. OCR"), ("p7", "PaaS 7. " + MANY),
    ("s1", "SaaS a. Microsoft office 365"), ("s2", "SaaS b. e-Office on GDCC"), ("s3", "SaaS c. Video Conference (เช่น Zoom, MS team, Webex)"),
    ("s4", "SaaS d. AI Chatbot (เช่น Gemini, ChatGPT, Copilot, Claude)"), ("s5", "SaaS e. CMS"), ("s6", "SaaS f. CA Certificate, SSL Certification"),
    ("s7", "SaaS g. OS"), ("s8", "SaaS h. DBMS (MSSQL, Oracle, MySQL)"), ("s9", "SaaS i. Canva"), ("s10", "SaaS j. Adobe"), ("s11", "SaaS k. " + MANY))
CHECK_ROWS = [{"part": p} for p in (
    "ส่วนที่ 1 ข้อมูลหน่วยงาน", "ส่วนที่ 2 ความสอดคล้องกับยุทธศาสตร์", "ส่วนที่ 3 รายละเอียดโครงการ", "ส่วนที่ 4 แผนการดำเนินการ",
    "ส่วนที่ 5 ผลผลิตและผลลัพธ์", "ส่วนที่ 6 รายการค่าใช้จ่ายและคลาวด์", "ส่วนที่ 7 หลักเกณฑ์สำคัญ", "เอกสารประกอบคำขอ")]

# ---- forms
P = lambda key, title: {"key": key, "title": title}
MAIL = {"pattern": "[^@\\s]+@[^@\\s]+\\.[^@\\s]+", "message": "อีเมลไม่ถูกต้อง"}
MOBILE = {"pattern": "(\\+66|0)[ \\-]?[0-9]([ \\-]?[0-9]){7,8}", "message": "ระบุเบอร์มือถือ เช่น 081-234-5678"}


def contact(prefix, title, page):
    return [F(prefix + "Section", title, "section", page=page),
            F(prefix + "Name", "ชื่อ-สกุล", "text", required=True, page=page, width=6),
            F(prefix + "Position", "ตำแหน่ง", "text", required=True, page=page, width=6),
            F(prefix + "Phone", "เบอร์โทรศัพท์", "text", page=page, width=4,
              pattern="[0-9+(][0-9 ()\\-]{2,}.*", message="ระบุเบอร์โทรศัพท์ เช่น 02-612-6000 ต่อ 11"),
            F(prefix + "Mobile", "เบอร์โทรศัพท์มือถือ", "text", required=True, page=page, width=4, **MOBILE),
            F(prefix + "Email", "อีเมล", "text", required=True, page=page, width=4, **MAIL)]


PARTS = [("ส่วนที่ 1 หน่วยงาน", "ส่วนที่ 1 – ข้อมูลหน่วยงาน"), ("ส่วนที่ 2 ยุทธศาสตร์", "ส่วนที่ 2 – ความสอดคล้องกับยุทธศาสตร์และแผนระดับชาติ"),
         ("ส่วนที่ 3 โครงการ", "ส่วนที่ 3 – รายละเอียดโครงการ"), ("ส่วนที่ 4 แผน", "ส่วนที่ 4 – แผนการดำเนินการ"),
         ("ส่วนที่ 5 ผลผลิต", "ส่วนที่ 5 – ข้อมูลผลผลิตและผลลัพธ์ที่ได้จากการดำเนินโครงการ"), ("ส่วนที่ 6 ค่าใช้จ่าย", "ส่วนที่ 6 – รายการค่าใช้จ่าย"),
         ("ส่วนที่ 7 หลักเกณฑ์", "ส่วนที่ 7 – หลักเกณฑ์สำคัญ")]
proposal_pages = [P("pdpa", "PDPA"), *[P(f"p{i}", t) for i, (t, _) in enumerate(PARTS, 1)]]
ADVICE_TABLE = F("adviceItems", "หัวข้อที่ยังไม่พร้อมและคำแนะนำ", "table", readOnly=True, columns=[
    F("topic", "หัวข้อ", "display"), F("advice", "คำแนะนำ", "display")])
REVISIONS = F("revisions", "ประวัติการยื่นคำขอ (Rev.)", "table", readOnly=True, columns=[
    F("rev", "Rev.", "display"), F("date", "วันที่ยื่น", "display"), F("amount", "งบประมาณที่ขอ (ล้านบาท)", "display"),
    F("reason", "เหตุผลที่แก้ไข", "display")])

proposal_fields = [
    F("headComment", "ความเห็นหัวหน้าส่วนราชการ", "display", page="pdpa", **when("headComment", op="filled")),
    F("checkNote", "สิ่งที่ สพร. ขอให้แก้ไข", "display", page="pdpa", **when("checkNote", op="filled")),
    F("screenNote", "ความเห็นคณะทำงานกลั่นกรอง", "display", page="pdpa", **when("screenNote", op="filled")),
    dict(REVISIONS, page="pdpa", **when("revisions", op="filled")),
    F("pdpaNotice", "คำประกาศเกี่ยวกับความเป็นส่วนตัว", "section", page="pdpa"),
    F("pdpaConsent", "รับทราบ", "checkbox", required=True, page="pdpa",
      help="คำประกาศเกี่ยวกับความเป็นส่วนตัวนี้จัดทำขึ้นเพื่อให้หน่วยงานที่มีความประสงค์จะยื่นเสนอโครงการภายใต้แผนงานบูรณาการรัฐบาลดิจิทัล ประจำปีงบประมาณ พ.ศ. 2570 "
           "ได้ทราบและเข้าใจรูปแบบการเก็บรวบรวม ใช้ และเปิดเผยข้อมูลส่วนบุคคลที่สำนักงานพัฒนารัฐบาลดิจิทัล (องค์การมหาชน) หรือ สพร. ในฐานะเจ้าภาพแผนงานบูรณาการรัฐบาลดิจิทัล และผู้ควบคุมข้อมูลส่วนบุคคล "
           "สพร. ดำเนินการเก็บรวบรวมข้อมูลชื่อ-นามสกุล ตำแหน่ง เบอร์โทรศัพท์มือถือ อีเมลของท่าน เพื่อความจำเป็นในการติดต่อประสานงานที่เกี่ยวข้องกับกระบวนการจัดทำงบประมาณ "
           "ซึ่งทาง สพร. มีความจำเป็นต้องเปิดเผยข้อมูลส่วนบุคคลของท่านต่อหน่วยงาน และคณะทำงานที่เกี่ยวข้อง "
           "ทั้งนี้ สพร. จะเก็บรักษาข้อมูลส่วนบุคคลของเจ้าของโครงการ ผู้ประสานงานโครงการ หัวหน้าส่วนราชการ และผู้มีอำนาจลงนามของแต่ละหน่วยงาน ไว้เป็นระยะเวลาไม่เกิน 5 ปี นับจากวันที่หน่วยงานยื่นเสนอโครงการแล้วเสร็จ "
           "เมื่อพ้นระยะเวลาดังกล่าว สพร. จะทำการลบ ทำลายข้อมูลส่วนบุคคลของท่านเมื่อ สพร. หมดความจำเป็นในการใช้ข้อมูลส่วนบุคคลนั้น "
           "หากมีการเปลี่ยนแปลงจากเงื่อนไขการใช้ข้อมูลดังกล่าวข้างต้น ทาง สพร. จะแจ้งให้ทราบหรือขอความยินยอมเพิ่มเติมเป็นรายกรณี"),
    dict(ADVICE_TABLE, page="pdpa", label="หัวข้อความพร้อมที่ควรปรับปรุงเพิ่มเติม (จากแบบประเมินตนเอง)", **when("adviceItems", op="filled")),
    # part 1
    F("agencyName", "ชื่อหน่วยงาน", "text", required=True, page="p1", width=6),
    F("ministry", "สังกัด/กระทรวง", "select", required=True, options=MINISTRIES, page="p1", width=6),
    F("ministryOther", "โปรดระบุสังกัด", "text", required=True, page="p1", **when("ministry", "other")),
    F("projectName", "ชื่อโครงการที่เสนอของบประมาณ", "text", required=True, page="p1"),
    F("budgetApproach", "แนวทางการของบประมาณ", "text", required=True, page="p1"),
    F("requestedAmount", "งบประมาณที่ขอรับจัดสรร (" + MILLION + ")", "number", required=True, min=0.0001, message="ต้องมากกว่า 0", page="p1", width=12,
      help="ต้องเท่ากับผลรวมของงบทั้ง 4 ประเภท และผลรวมรายการค่าใช้จ่ายในส่วนที่ 6"),
    F("opexAmount", "งบดำเนินงาน (" + MILLION + ")", "number", required=True, min=0, page="p1", width=3, help="ใส่ 0 หากไม่มี"),
    F("capexAmount", "งบลงทุน (" + MILLION + ")", "number", required=True, min=0, page="p1", width=3, help="ใส่ 0 หากไม่มี"),
    F("subsidyAmount", "งบอุดหนุน (" + MILLION + ")", "number", required=True, min=0, page="p1", width=3, help="ใส่ 0 หากไม่มี"),
    F("otherAmount", "งบรายจ่ายอื่น (" + MILLION + ")", "number", required=True, min=0, page="p1", width=3, help="ใส่ 0 หากไม่มี"),
    *contact("head", "หัวหน้าส่วนราชการ", "p1"),
    *contact("owner", "เจ้าของโครงการ", "p1"),
    *contact("policy", "เจ้าหน้าที่ส่วนนโยบายและแผน", "p1"),
    *contact("coord", "ผู้ประสานงานโครงการ", "p1"),
    F("officeSection", "ที่ตั้งและสารบรรณ", "section", page="p1"),
    F("saraban", "สารบรรณกลางอิเล็กทรอนิกส์ของหน่วยงาน", "text", required=True, page="p1", width=6),
    F("province", "ที่ตั้งของสำนักงานใหญ่ (จังหวัด)", "text", required=True, page="p1", width=6),
    # part 2
    F("nat1", "แผนยุทธศาสตร์ชาติ 6 ด้าน — ยุทธศาสตร์ที่ 6: ด้านการปรับสมดุลและพัฒนาระบบการบริหารจัดการภาครัฐ", "section", page="p2"),
    F("nat2", "แผนแม่บทภายใต้ยุทธศาสตร์ชาติ (พ.ศ. 2566-2580) ฉบับแก้ไขเพิ่มเติม — ประเด็นที่ 20: การบริการประชาชนและประสิทธิภาพภาครัฐ", "section", page="p2"),
    F("nat3", "แผนพัฒนาเศรษฐกิจและสังคมแห่งชาติ (ฉบับที่ 13) — หมุดหมายที่ 13: ไทยมีภาครัฐที่ทันสมัยและตอบโจทย์ประชาชน", "section", page="p2"),
    F("strategies", "ความสอดคล้องกับยุทธศาสตร์แผนพัฒนารัฐบาลดิจิทัลของประเทศไทย พ.ศ. 2566–2570 (เลือกได้มากกว่า 1 ยุทธศาสตร์)",
      "multiselect", required=True, options=STRATEGIES, page="p2"),
    F("cabinetResolution", "มติคณะรัฐมนตรี หรือข้อสั่งการนายกรัฐมนตรีที่เกี่ยวข้อง", "textarea", required=True, page="p2"),
    # part 3
    F("rationale", "หลักการและเหตุผล (ที่มาของโครงการ)", "textarea", required=True, page="p3"),
    F("objectives", "วัตถุประสงค์โครงการ", "table", required=True, page="p3",
      columns=[F("objective", "วัตถุประสงค์", "textarea")]),
    F("framework", "กรอบแนวคิด (Framework) โครงการ", "textarea", required=True, page="p3"),
    F("architecture", "รายละเอียดรูปแบบโครงสร้างระบบ (แนบภาพโครงสร้างระบบ)", "file", required=True, page="p3"),
    F("projectType", "ลักษณะโครงการที่ดำเนินการ", "radio", required=True, options=PROJECT_TYPES, page="p3"),
    F("planYears", "ปีงบประมาณที่ดำเนินการภายใต้แผนงานบูรณาการฯ (ปีที่เริ่มต้นจนถึงปัจจุบัน)", "multiselect", required=True,
      options=YEARS[1:], page="p3", **when("projectType", "cont_plan")),
    F("startYear", "ปีงบประมาณที่เริ่มโครงการ (พ.ศ.)", "text", required=True, page="p3", width=6, pattern="25[0-9]{2}",
      message="ระบุปี พ.ศ. 4 หลัก เช่น 2566", **when("projectType", "cont_agency")),
    F("benefits", "ประโยชน์ที่คาดว่าจะได้รับจากการดำเนินโครงการ", "textarea", required=True, page="p3"),
    F("kpis", "ตัวชี้วัดตามแนวทางที่หน่วยงานเจ้าภาพกำหนด และตัวชี้วัดที่หน่วยงานกำหนดขึ้น", "table", required=True, page="p3", columns=[
        F("kind", "ตัวชี้วัด", "select", options=KPI_KINDS), F("kpi", "รายละเอียดตัวชี้วัด (ระบุสิ่งที่วัดและวิธีวัดให้ชัดเจน)", "textarea"), F("target", "เป้าหมาย (ร้อยละ)", "number")],
      help="กรณีพัฒนาโครงสร้างพื้นฐานหรือแพลตฟอร์มใหม่ วัดจากปริมาณหน่วยงาน/ผู้ใช้บริการอย่างน้อยร้อยละ 10 ของจำนวนเป้าหมาย โดยวัดหลังเปิดให้บริการ 6 เดือน ตัวชี้วัดบังคับ 2 ข้อต้องคงข้อความตามแบบ ส่วนตัวชี้วัดที่หน่วยงานระบุไม่มีก็ได้"),
    F("partners", "หน่วยงานร่วมบูรณาการ", "table", required=True, page="p3", columns=[
        F("partner", "หน่วยงานร่วมบูรณาการ", "textarea"), F("scope", "ขอบเขตความรับผิดชอบภายใต้โครงการ", "textarea")]),
    F("partnersInformed", "หน่วยงานร่วมบูรณาการได้รับทราบโครงการนี้ในเบื้องต้นแล้วหรือไม่", "radio", required=True,
      options=opts(("yes", "รับทราบ"), ("no", "ไม่รับทราบ")), page="p3"),
    F("beneficiaries", "กลุ่มเป้าหมายที่ได้รับประโยชน์จากการดำเนินโครงการ", "table", required=True, page="p3", columns=[
        F("group", "กลุ่มเป้าหมาย", "textarea"), F("detail", "โปรดระบุรายละเอียด", "textarea"), F("count", "จำนวน", "number")]),
    # part 4
    F("delivery", "รูปแบบการดำเนินงาน", "radio", required=True, options=opts(("self", "ดำเนินการเอง"), ("procure", "จัดซื้อจัดจ้าง")), page="p4"),
    F("startDate", "วันที่เริ่มดำเนินการ", "date", page="p4", width=4),
    F("endDate", "วันที่สิ้นสุดโครงการ", "date", page="p4", width=4),
    F("goLiveDate", "วันที่เริ่มให้บริการ / ใช้งาน", "date", page="p4", width=4),
    F("durationYears", "ระยะเวลาทำโครงการทั้งสิ้น (ปี)", "text", pattern="[0-9]|1[0-9]|20", message="ต้องเป็นตัวเลข 0-20", page="p4", width=3),
    F("durationMonths", "และ (เดือน)", "text", pattern="[0-9]|1[01]", message="ต้องเป็นตัวเลข 0-11", page="p4", width=3),
    F("actionPlan", "(ร่าง) แผนการดำเนินโครงการ ในปีงบประมาณ พ.ศ. 2570", "table", page="p4", columns=[
        *[F(f"q{i}", f"งาน Q{i} (%)", "number") for i in range(1, 5)],
        F("activity", "ขั้นตอน / กิจกรรม (ตัวอย่างจากหน่วยงานเจ้าภาพ ปรับหรือเพิ่มได้ตามแผนปฏิบัติงานของหน่วยงาน)", "textarea"),
        *[F(f"b{i}", f"งบ Q{i} (%)", "number") for i in range(1, 5)]],
      help="ซ้าย: แผนการดำเนินงานรายไตรมาส (งาน Q1–Q4) ขวา: แผนการใช้งบประมาณรายไตรมาส (งบ Q1–Q4) ปรับขั้นตอนหรือเพิ่มกิจกรรมได้ตามแผนปฏิบัติงานของหน่วยงาน แผนใช้งบทุกช่องรวมกันต้องไม่เกินร้อยละ 100 ระบบรวมยอดให้เมื่อส่งแบบฟอร์ม"),
    # part 5
    F("outputFixed", "ผลผลิตของโครงการ: 1. โครงสร้างพื้นฐาน/มาตรฐานกลางภาครัฐ  2. ผู้ใช้บริการดิจิทัลตามเป้าหมายเพิ่มขึ้นอย่างน้อย ร้อยละ 10", "section", page="p5"),
    F("outputDetail", "รายละเอียดของผลผลิต (Project Output)", "textarea", required=True, page="p5"),
    F("outcome", "ผลลัพธ์ของโครงการ (Project Outcome)", "textarea", required=True, page="p5",
      help="ท่านสามารถระบุข้อมูลที่เกี่ยวกับการนำองค์ความรู้ที่ได้รับจากการอบรมไปปฏิบัติงานในภารกิจของหน่วยงานได้อย่างไร"),
    F("directBenefit", "ผลประโยชน์ทางตรงในรูปตัวเงิน (ล้านบาท)", "number", min=0, help="ใส่ 0 หากไม่มี", page="p5", width=6),
    F("savings", "ผลประโยชน์ด้านการประหยัด (ล้านบาท)", "number", min=0, help="ใส่ 0 หากไม่มี", page="p5", width=6),
    F("indirectBenefit", "ผลประโยชน์ทางอ้อม", "textarea", page="p5"),
    F("risks", "ความเสี่ยงที่จะทำให้โครงการล่าช้าหรือไม่สามารถบรรลุได้ตามแผน (ถ้ามี)", "textarea", page="p5"),
    F("riskPlan", "แนวทางการบริหารความเสี่ยงจากการดำเนินโครงการ (ถ้ามี)", "textarea", page="p5"),
    F("impactIfNot", "ความเสียหายหรือผลกระทบหากไม่ดำเนินโครงการนี้ (ถ้ามี)", "textarea", page="p5"),
    # part 6
    F("costItems", "รายละเอียดจำแนกตามหมวดงบประมาณ", "table", required=True, page="p6", columns=[
        F("category", "หมวดงบ", "select", options=CATEGORIES), F("item", "รายการค่าใช้จ่ายตามหมวดในแบบคำขอ", "textarea"),
        F("note", "รายละเอียดหรือที่มาของวงเงิน", "textarea"), F("amount", "จำนวนเงิน (ล้านบาท)", "number", total=True)],
      help="ผลรวมแต่ละหมวดต้องเท่ากับงบประเภทนั้นในส่วนที่ 1 งบลงทุนและงบรายจ่ายอื่นต้องระบุรายละเอียด รายการที่ไม่ใช้เว้นว่างหรือลบได้"),
    F("usesCloud", "โครงการใช้บริการคลาวด์หรือไม่", "radio", required=True, options=opts(("yes", "ใช้"), ("no", "ไม่ใช้")), page="p6"),
    F("cloudItems", "สรุปรายการ งบประมาณ จำนวน และรูปแบบการใช้บริการคลาวด์ ภายใต้โครงการ GDCC", "table", required=True, page="p6", columns=[
        F("item", "รายการบริการคลาวด์", "select", options=CLOUD_ITEMS), F("spec", "รายละเอียดที่ต้องการจัดหา", "textarea"),
        F("qty", "จำนวน", "number"), F("unit", "หน่วยนับ", "text"), F("days", "จำนวนวัน", "number"),
        F("unitPrice", "ราคาต่อหน่วย (บาท)", "money"), F("total", "รวมเงิน (บาท)", "money", total=True), F("source", "ที่มาของราคากลาง", "text"),
        F("provider", "ผู้จัดหา", "select", options=opts(("gdcc", "ให้ GDCC จัดหาให้"), ("self", "จัดหาเอง")))],
      help="ระบุเฉพาะรายการที่ต้องการจัดหา ยอดรวมควรตรงกับค่าใช้บริการคลาวด์ในข้อ 1.2.7 ทั้งนี้ การจัดหาเองจะต้องได้รับการพิจารณาจากคณะทำงานพิจารณากลั่นกรองโครงการฯ "
           "และคณะกรรมการพิจารณางบประมาณรายจ่ายแผนงานบูรณาการรัฐบาลดิจิทัลฯ หมายเหตุ: 1. มติที่ประชุมคณะกรรมการพัฒนารัฐบาลดิจิทัล ครั้งที่ 1/2568 เมื่อวันที่ 21 กรกฎาคม 2568 "
           "กำหนดให้ใช้แนวทางจัดหาบริการคลาวด์สาธารณะ (Public Cloud) ในรูปแบบการจัดหาแบบรวมศูนย์ (Centralized) โดยมอบหมายกระทรวงดิจิทัลเพื่อเศรษฐกิจและสังคมเป็นหน่วยงานกลางในการดำเนินการ "
           "2. มติคณะรัฐมนตรีเมื่อวันที่ 26 สิงหาคม 2568 ให้กระทรวงดิจิทัลเพื่อเศรษฐกิจและสังคมกำหนดแนวทางการบูรณาการโครงสร้างพื้นฐานทางดิจิทัล (National Cloud) ของประเทศไทย "
           "ตามนโยบายการใช้คลาวด์เป็นหลัก (Cloud First Policy) ในฐานะหน่วยงานที่ได้รับมอบหมายจากคณะกรรมการพัฒนารัฐบาลดิจิทัล", **when("usesCloud", "yes")),
    # part 7
    F("integration", "รูปแบบการบูรณาการโครงการ", "select", required=True, page="p7", options=opts(
        ("data", "บูรณาการข้อมูล"), ("process", "บูรณาการกระบวนงาน"), ("infra", "บูรณาการโครงสร้างพื้นฐาน"))),
    F("nationalPlan", "โครงการได้รับการบรรจุในแผนงานระดับชาติ ประจำปี พ.ศ. 2570 หรือไม่ (เลือกได้มากกว่า 1 ข้อ)", "multiselect", required=True, page="p7", options=opts(
        ("nesdc", "โครงการเพื่อการขับเคลื่อนการบรรลุเป้าหมายตามยุทธศาสตร์ชาติ (โครงการสำคัญ) ของสำนักงานสภาพัฒนาการเศรษฐกิจและสังคมแห่งชาติ"),
        ("dgplan", "โครงการที่บรรจุภายใต้แผนพัฒนารัฐบาลดิจิทัลของประเทศไทย พ.ศ. 2566–2570"), ("other", "แผนอื่นๆ ที่ได้รับการบรรจุ"), ("none", "ไม่ได้บรรจุ"))),
    F("nationalPlanOther", "ชื่อแผนอื่นๆ (กรอกเมื่อเลือกแผนอื่นๆ)", "text", page="p7"),
    F("otherSource", "ได้ยื่นข้อเสนอโครงการนี้ในแหล่งงบประมาณอื่นหรือไม่", "radio", required=True, page="p7",
      options=opts(("no", "ไม่ใช่"), ("yes", "ใช่"))),
    F("otherSourceDetail", "โปรดระบุแหล่งงบประมาณอื่น", "text", required=True, page="p7", **when("otherSource", "yes")),
    F("valueAssessed", "ที่ผ่านมาหน่วยงานมีการประเมินความคุ้มค่าโครงการ/ลดกระบวนการ/ผลประโยชน์ที่ได้รับในรูปแบบทั้งทางตรงหรือทางอ้อมหรือไม่", "radio", required=True, page="p7",
      options=opts(("no", "ไม่มี"), ("yes", "มี"))),
    F("valueDetail", "โปรดระบุผลการประเมินความคุ้มค่า", "textarea", required=True, page="p7", **when("valueAssessed", "yes")),
    F("docTypes", "เอกสารที่ยื่นเพิ่มเติมเพื่อพิจารณาโครงการ", "multiselect", required=True, page="p7", options=opts(
        ("none", "ไม่มีเอกสารประกอบ"), ("tor", "เอกสารข้อกำหนดคุณสมบัติขั้นต่ำ (TOR)"), ("quote", "ใบเสนอราคา"),
        ("value", "เอกสารการประเมินความคุ้มค่าโครงการ/ลดกระบวนการ/ผลประโยชน์ที่ได้รับในรูปแบบทั้งทางตรงหรือทางอ้อม"), ("other", "อื่นๆ"))),
    F("docOther", "ชื่อเอกสารอื่นๆ (กรอกเมื่อเลือกอื่นๆ)", "text", page="p7"),
    F("documents", "แนบเอกสารประกอบ", "file", page="p7", width=6,
      help="เพื่อให้มีข้อมูลถูกต้องและเพียงพอในการพิจารณา และเป็นการยืนยันความพร้อมในการดำเนินงาน ขอให้ส่งรายละเอียดโครงการ (Project Proposal), เอกสารข้อกำหนดคุณสมบัติขั้นต่ำ (TOR), ใบเสนอราคา หรือเอกสารชี้แจงอื่นๆ ที่เป็นประโยชน์ต่อการพิจารณา"),
    F("coverLetter", "หนังสือนำส่งคำขอ", "file", page="p7", width=6,
      help="ขอให้หน่วยงานนำส่งใบคำขอรับการจัดสรรงบประมาณพร้อมหนังสือนำส่ง และเอกสารประกอบอื่นๆ"),
]


def read_all():
    """What a reviewer reads: every answer of the request (annex D), in the order of the form."""
    out, page = [F("revision", "ฉบับที่ (Rev.)", "display", width=6), F("budgetYear", "ปีงบประมาณ", "select", options=YEARS, width=6)], "pdpa"
    for f in proposal_fields:
        if f["page"] == "pdpa":
            continue
        if f["page"] != page:
            page = f["page"]
            out.append(F("part" + page[1:], PARTS[int(page[1:]) - 1][1], "section"))
        out.append(f)
        if f["key"] == "cloudItems":
            out.append(F("cloudTotal", "รวมค่าใช้บริการคลาวด์ (บาท)", "money", width=6, **when("usesCloud", "yes")))
    return out + [F("revSection", "ประวัติการแก้ไข", "section"), REVISIONS]


REQUEST_READ = read_all()
REQUEST_VIEW = view_lines(REQUEST_READ)
request_summary = lambda page: ro(REQUEST_READ, page)

# Project Profile (annex B): filled by DGA while checking the request
profile_fields = [
    F("profileSummary", "บทสรุปโครงการ", "textarea", page="profile",
      help="สาระสำคัญของโครงการ 3-5 บรรทัด ใช้เสนอคณะทำงานกลั่นกรอง (ต้องกรอกเมื่อผลเป็นครบถ้วน)"),
    F("profileAlignment", "ความสอดคล้องกับแผนพัฒนารัฐบาลดิจิทัลฯ", "select", options=LEVELS, page="profile", width=4),
    F("profileIntegration", "ระดับการบูรณาการกับหน่วยงานอื่น", "select", options=LEVELS, page="profile", width=4),
    F("profileRisk", "ระดับความเสี่ยงของโครงการ", "select", options=LEVELS, page="profile", width=4),
    F("duplicateCheck", "ผลการตรวจสอบความซ้ำซ้อนกับโครงการอื่น", "radio", page="profile",
      options=opts(("none", "ไม่พบโครงการซ้ำซ้อน"), ("found", "พบโครงการที่อาจซ้ำซ้อน"))),
    F("duplicateDetail", "ระบุโครงการที่อาจซ้ำซ้อนและความเห็น", "textarea", required=True, page="profile", **when("duplicateCheck", "found")),
    F("checklist", "รายการตรวจความครบถ้วน", "table", page="profile", fixedRows=True, columns=[
        F("part", "ส่วนของคำขอ", "display"),
        F("status", "ผลตรวจ", "select", options=opts(("ok", "ครบถ้วน"), ("fix", "ต้องแก้ไข"), ("na", "ไม่เกี่ยวข้อง"))),
        F("note", "หมายเหตุ", "textarea")]),
]

PROFILE_VIEW = view_lines(profile_fields)

# Project Charter (annex B): starts from the request, the agency completes it
charter_pages = [P("c1", "1. ข้อมูลทั่วไป"), P("c2", "2. วัตถุประสงค์และขอบเขต"), P("c3", "3. สิ่งส่งมอบและแผนงานหลัก"),
                 P("c4", "4. งบประมาณ"), P("c5", "5. ตัวชี้วัด"), P("c6", "6. ทีมงานและผู้เกี่ยวข้อง"), P("c7", "7. ความเสี่ยงและเอกสาร")]
charter_fields = [
    *ro(pick(proposal_fields, "projectName", "agencyName", "ministry", "ministryOther"), "c1"),
    F("sponsorName", "ผู้สนับสนุนโครงการ (Sponsor)", "text", required=True, page="c1", width=6),
    F("sponsorPosition", "ตำแหน่งผู้สนับสนุนโครงการ", "text", required=True, page="c1", width=6),
    F("pmName", "ผู้จัดการโครงการ (PM)", "text", required=True, page="c1", width=6),
    F("pmPosition", "ตำแหน่งผู้จัดการโครงการ", "text", required=True, page="c1", width=6),
    F("pmMobile", "เบอร์โทรศัพท์มือถือ PM", "text", required=True, page="c1", width=6, **MOBILE),
    F("pmEmail", "อีเมล PM", "text", required=True, page="c1", width=6, **MAIL),
    F("charterStart", "วันที่เริ่มโครงการ", "date", required=True, page="c1", width=6),
    F("charterEnd", "วันที่สิ้นสุดโครงการ", "date", required=True, page="c1", width=6),
    F("charterBackground", "ความเป็นมา", "textarea", required=True, page="c2"),
    F("charterObjectives", "วัตถุประสงค์และผลลัพธ์ที่คาดหวัง", "table", required=True, page="c2", columns=[F("objective", "วัตถุประสงค์", "textarea")]),
    F("charterInScope", "ขอบเขตงาน (In scope)", "textarea", required=True, page="c2"),
    F("charterOutScope", "ไม่อยู่ในขอบเขต (Out of scope)", "textarea", page="c2"),
    F("deliverables", "สิ่งส่งมอบ (Deliverables)", "table", required=True, page="c3", columns=[
        F("deliverable", "สิ่งส่งมอบ", "textarea"), F("acceptance", "เกณฑ์การตรวจรับ", "textarea")]),
    F("milestones", "แผนงานหลัก (Milestones) และงวดงาน", "table", required=True, page="c3", columns=[
        F("milestone", "งวด / Milestone", "textarea"), F("output", "ผลงานที่ส่งมอบ", "textarea"), F("dueDate", "กำหนดแล้วเสร็จ", "date")]),
    F("charterCostItems", "งบประมาณโดยละเอียด", "table", required=True, page="c4", columns=[
        F("category", "หมวดงบ", "select", options=CATEGORIES), F("item", "รายการ", "textarea"), F("amount", "จำนวนเงิน (ล้านบาท)", "number", total=True)]),
    F("planSection", "แผนการใช้จ่ายงบประมาณรายไตรมาส (ล้านบาท) — ใช้เทียบกับผลเบิกจ่ายในการติดตามผล", "section", page="c4"),
    *[F(f"planQ{i}", f"ไตรมาส {i}", "number", required=True, min=0, page="c4", width=3) for i in range(1, 5)],
    F("charterKpis", "ตัวชี้วัดความสำเร็จ", "table", required=True, page="c5", columns=[
        F("kind", "ประเภท", "select", options=KPI_KINDS_SHORT), F("kpi", "ตัวชี้วัด (ระบุสิ่งที่วัดและวิธีวัดให้ชัดเจน ใช้ข้อความเดียวกันทั้ง Charter และรายงาน)", "textarea"), F("direction", "เกณฑ์", "select", options=KPI_DIRECTIONS),
        F("target", "ค่าเป้าหมาย", "number"), F("unit", "หน่วยวัด", "text")],
      help="ตัวชี้วัดชุดนี้จะถูกยกไปไว้ในแบบรายงานผลทุกไตรมาส"),
    F("team", "ทีมงานและบทบาท", "table", required=True, page="c6", columns=[
        F("name", "ชื่อ-สกุล", "text"), F("role", "บทบาท", "text"), F("duty", "หน้าที่รับผิดชอบ", "textarea")]),
    F("charterPartners", "หน่วยงานร่วมและผู้มีส่วนได้ส่วนเสีย", "table", page="c6", columns=[
        F("partner", "หน่วยงาน / ผู้เกี่ยวข้อง", "textarea"), F("scope", "บทบาทในโครงการ", "textarea")]),
    F("riskItems", "ความเสี่ยงและแผนรับมือ", "table", required=True, page="c7", columns=[
        F("risk", "ความเสี่ยง", "textarea"), F("likelihood", "โอกาสเกิด", "select", options=LEVELS), F("impact", "ผลกระทบ", "select", options=LEVELS),
        F("mitigation", "แผนรับมือ", "textarea"), F("riskOwner", "ผู้รับผิดชอบ", "text")]),
    F("assumptions", "สมมติฐานและข้อจำกัด", "textarea", page="c7"),
    F("charterFile", "ไฟล์ Project Charter ที่ลงนามแล้ว (ถ้ามี)", "file", page="c7"),
]
AMOUNTS = lambda page: ro([F("requestedAmount", "งบประมาณที่ขอ (ล้านบาท)", "number", width=6),
                           F("allocatedAmount", "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "number", width=6)], page)


CHARTER_VIEW = view_lines(charter_fields)
charter_summary = lambda page: ro([F("charterRevision", "Project Charter ฉบับที่", "display", width=3), *charter_fields], page)


progress_pages = [P("m1", "1. ข้อมูลโครงการ"), P("m2", "2. ความก้าวหน้า"), P("m3", "3. การเบิกจ่าย"),
                  P("m4", "4. ตัวชี้วัด"), P("m5", "5. ปัญหาและเอกสาร")]
progress_fields = [
    F("progressNote", "สิ่งที่ สพร. ขอให้แก้ไข", "display", page="m1", **when("progressNote", op="filled")),
    F("projectName", "ชื่อโครงการ", "text", required=True, page="m1"),
    F("agencyName", "ชื่อหน่วยงาน", "text", required=True, page="m1", width=6),
    F("ministry", "สังกัด/กระทรวง", "select", required=True, options=MINISTRIES, page="m1", width=6),
    F("budgetYear", "ปีงบประมาณ", "select", required=True, options=YEARS, page="m1", width=6),
    F("quarter", "ไตรมาสที่รายงาน", "select", required=True, options=QUARTERS, page="m1", width=6),
    F("reporterName", "ผู้รายงาน", "text", required=True, page="m1", width=6),
    F("reporterMobile", "เบอร์โทรศัพท์ผู้รายงาน", "text", required=True, page="m1", width=6, **MOBILE),
    F("projectStatus", "สถานะโครงการ", "radio", required=True, options=STATUSES, page="m2"),
    F("plannedPct", "ความก้าวหน้าตามแผน (ร้อยละ)", "number", required=True, min=0, max=100, page="m2", width=6),
    F("progressPct", "ความก้าวหน้าจริง (ร้อยละ)", "number", required=True, min=0, max=100, page="m2", width=6),
    F("milestoneResults", "ผลการดำเนินงานตามแผนงานหลัก", "table", page="m2", columns=[
        F("milestone", "งวด / Milestone", "textarea"), F("dueDate", "กำหนดแล้วเสร็จ", "date"), F("donePct", "ผลงาน (%)", "number"),
        F("doneDate", "วันที่แล้วเสร็จจริง", "date"), F("note", "หมายเหตุ", "textarea")]),
    F("workDone", "สรุปผลการดำเนินงานในไตรมาสนี้", "textarea", required=True, page="m2"),
    F("allocatedAmount", "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "number", required=True, min=0, page="m3", width=4),
    F("committed", "ก่อหนี้ผูกพันสะสม (ล้านบาท)", "number", min=0, help="ใส่ 0 หากไม่มี", page="m3", width=4),
    F("disbursed", "ผลการเบิกจ่ายสะสม (ล้านบาท)", "number", required=True, min=0, page="m3", width=4),
    F("planSection", "แผนการใช้จ่ายจาก Project Charter (ล้านบาท)", "section", page="m3"),
    *ro([F(f"planQ{i}", f"แผนไตรมาส {i}", "number", width=3) for i in range(1, 5)], "m3"),
    F("disburseNote", "เหตุผลกรณีเบิกจ่ายไม่เป็นไปตามแผน", "textarea", page="m3"),
    F("kpiResults", "ผลตัวชี้วัด", "table", required=True, page="m4", columns=[
        F("kind", "ประเภท", "select", options=KPI_KINDS_SHORT), F("kpi", "ตัวชี้วัด (ระบุสิ่งที่วัดและวิธีวัดให้ชัดเจน ใช้ข้อความเดียวกันทั้ง Charter และรายงาน)", "textarea"), F("direction", "เกณฑ์", "select", options=KPI_DIRECTIONS),
        F("target", "ค่าเป้าหมาย", "number"), F("actual", "ผลที่ได้", "number"), F("unit", "หน่วยวัด", "text"), F("note", "คำอธิบายผล", "textarea")],
      help="ยกมาจาก Project Charter กรอกช่องผลที่ได้ ตัวชี้วัดบังคับและค่าเป้าหมายต้องคงไว้ เพิ่มตัวชี้วัดของหน่วยงานได้ ระบบจะเทียบผลกับเป้าหมายให้เมื่อส่งรายงาน"),
    F("issues", "ปัญหาอุปสรรค", "textarea", page="m5"),
    F("remedy", "แนวทางแก้ไข", "textarea", page="m5"),
    F("nextPlan", "แผนการดำเนินงานไตรมาสถัดไป", "textarea", page="m5"),
    F("evidence", "เอกสารหลักฐาน", "file", page="m5"),
]
KPI_COMPARE = F("kpiCompare", "ผลเทียบเป้าหมายรายตัวชี้วัด", "table", readOnly=True, columns=[
    F("kpi", "ตัวชี้วัด", "display"), F("direction", "เกณฑ์", "display"), F("target", "เป้าหมาย", "display"), F("actual", "ผลที่ได้", "display"), F("unit", "หน่วยวัด", "display"),
    F("achieved", "ร้อยละของเป้าหมาย", "display"), F("result", "ผลประเมิน", "display")])


PLAN_FIELDS = [F(f"planQ{i}", f"แผนไตรมาส {i}", "number", width=3) for i in range(1, 5)]
PROGRESS_READ = [f for f in progress_fields if f["key"] not in ("progressNote", "kpiResults")]
PROGRESS_VIEW = view_lines(PROGRESS_READ)
progress_summary = lambda page: ro([
    F("kpiMetPct", "ตัวชี้วัดที่บรรลุเป้าหมาย (ร้อยละ)", "display", width=4),
    F("disbursedPct", "เบิกจ่ายต่อวงเงินจัดสรร (ร้อยละ)", "display", width=4),
    F("plannedDisbursed", "แผนเบิกจ่ายสะสมถึงไตรมาสนี้ (ล้านบาท)", "number", width=4),
    KPI_COMPARE, F("charterKpis", "ตัวชี้วัดตาม Project Charter (ใช้เทียบว่ารายงานครบ)", "table", columns=[
        F("kpi", "ตัวชี้วัด", "display"), F("target", "ค่าเป้าหมาย", "display"), F("unit", "หน่วยวัด", "display")]), *PROGRESS_READ], page)


SCORE = " + ".join(f"(q{i} == \"1\" ? 1 : 0)" for i in range(1, 8))
ADVICE = "filter([" + ", ".join(
    f'{{"topic": {lit(f"{i}. {q}")}, "advice": {lit(a)}, "ready": q{i} == "1"}}' for i, (q, a) in enumerate(READINESS, 1)) + "], {!.ready})"
TODAY = '(now().UTC() + duration("7h")).Format("2006-01-02")'

# ---- the request flow (annex B)
Y, D, LOW = 100, 170, 320
CUM = lambda n: " + ".join(["0"] + [f"sum(actionPlan ?? [], {{.b{i} ?? 0}})" for i in range(1, n + 1)])  # % of budget used up to quarter n
req_nodes = [
    {"id": "start", "type": "startEvent", "name": "หน่วยงานเริ่มยื่นคำขอ", "x": 0, "y": Y},
    task("assess", "ประเมินความพร้อมเบื้องต้น", D, Y, "agency", "dbis-readiness-v2", "P3D"),
    script("score", "สรุปผลประเมินและเตรียมแบบฟอร์ม", 2*D, Y, [
        "adviceItems = " + ADVICE,
        "readinessNext = nil",
        *[f"{k} = {k} ?? 0" for k in ("opexAmount", "capexAmount", "subsidyAmount", "otherAmount")],
        "budgetApproach = budgetApproach ?? " + lit("เป้าหมายที่ 1 : แนวทางที่ 1.2 การจัดทำโครงสร้างพื้นฐานเพื่อรองรับการให้บริการแก่หน่วยงานภาครัฐ"),
        "kpis = kpis ?? " + lit(KPI_ROWS),
        "beneficiaries = beneficiaries ?? " + lit(BENEFICIARY_ROWS),
        "actionPlan = actionPlan ?? " + lit(PLAN_ROWS),
        "costItems = costItems ?? " + lit(COST_ROWS),
        "checklist = checklist ?? " + lit(CHECK_ROWS)]),
    {"id": "gw_ready", "type": "exclusiveGateway", "name": "ผ่านเกณฑ์ 5 คะแนน?", "x": 3*D, "y": Y, "attrs": {"default": "r_no"}},
    task("readiness_result", "รับทราบผลประเมินและคำแนะนำ", 3*D, LOW, "agency", "dbis-readiness-result", "P14D"),
    {"id": "gw_retry", "type": "exclusiveGateway", "name": "ประเมินใหม่?", "x": 4*D, "y": LOW, "attrs": {"default": "t_stop"}},
    {"id": "not_ready", "type": "endEvent", "name": "ยังไม่พร้อม — กลับไปทบทวน", "x": 5*D, "y": LOW},
    task("proposal", "กรอกแบบฟอร์มคำของบประมาณ (e-Form)", 4*D, Y, "agency", "dbis-proposal-v2", "P14D"),
    script("save_rev", "บันทึกฉบับคำขอ (Rev.)", 5*D, Y, [
        "revision = (revision ?? 0) + 1",
        'revisions = concat(revisions ?? [], [{"rev": revision, "date": ' + TODAY + ', "amount": toJSON(requestedAmount), '
        '"reason": screenResult == "revise" ? screenNote : checkResult == "incomplete" ? checkNote : headDecision == "revise" ? headComment : "ยื่นครั้งแรก"}])',
        "headDecision = nil", "headComment = nil", "checkResult = nil", "checkNote = nil", "screenResult = nil", "screenNote = nil", "screenScore = nil",
        *REQUEST_VIEW,
        'actionPlanView = concat(actionPlanView, [{"activity": "รวมทั้งสิ้น", ' + ", ".join(
            f'"{c}": toJSON(round(sum(actionPlan ?? [], {{.{c} ?? 0}}) * 100) / 100)' for c in ("q1", "q2", "q3", "q4", "b1", "b2", "b3", "b4")) + "}])",
        'costItemsView = concat(costItemsView, [{"item": "วงเงินรวม", "amount": toJSON(requestedAmount)}])']),
    task("head_approve", "หัวหน้าส่วนราชการพิจารณาคำขอ", 6*D, Y, "agency-head", "dbis-head-approval-v2", "P3D"),
    {"id": "gw_head", "type": "exclusiveGateway", "name": "อนุมัติส่งคำขอ?", "x": 7*D, "y": Y, "attrs": {"default": "h_back"}},
    task("dga_check", "สพร. ตรวจสอบข้อมูลคำขอ (Project Profile)", 8*D, Y, "dga-officer", "dbis-project-profile", "P5D"),
    {"id": "gw_check", "type": "exclusiveGateway", "name": "ครบถ้วน?", "x": 9*D, "y": Y, "attrs": {"default": "c_back"}},
    script("save_profile", "บันทึก Project Profile", 9.8*D, Y, ["checkNote = nil", *PROFILE_VIEW]),
    task("screening", "กลั่นกรองโครงการ (คณะทำงาน + สพร.)", 10*D, Y, "dga-officer", "dbis-screening-v2", "P10D"),
    {"id": "gw_screen", "type": "exclusiveGateway", "name": "ผลกลั่นกรอง", "x": 11*D, "y": Y, "attrs": {"default": "s_cancel"}},
    task("ack_cancel", "หน่วยงานรับทราบคำขอยกเลิก", 11*D, LOW, "agency", "dbis-ack-cancel", "P7D"),
    {"id": "cancelled", "type": "endEvent", "name": "ยกเลิกคำขอ", "x": 12*D, "y": LOW},
    script("prep_charter", "ยกข้อมูลคำขอไปตั้งต้น Project Charter", 12*D, Y, [
        "sponsorName = headName", "sponsorPosition = headPosition",
        "pmName = ownerName", "pmPosition = ownerPosition", "pmMobile = ownerMobile", "pmEmail = ownerEmail",
        "charterStart = startDate", "charterEnd = endDate", "charterBackground = rationale",
        "charterObjectives = objectives ?? []",
        'charterKpis = map(filter(kpis ?? [], {trim(string(.kpi ?? "")) != ""}), {{"kind": .kind, "kpi": .kpi, "direction": "min", "target": .target, "unit": "ร้อยละ"}})',
        'charterCostItems = map(filter(costItems ?? [], {(.amount ?? 0) > 0}), {{"category": .category, "item": .item, "amount": .amount}})',
        "charterPartners = partners ?? []",
        'milestones = map(filter(actionPlan ?? [], {(.activity ?? "") != ""}), {{"milestone": .activity}})',
        'team = [{"name": ownerName, "role": "ผู้จัดการโครงการ", "duty": "บริหารโครงการ"}, {"name": coordName, "role": "ผู้ประสานงานโครงการ", "duty": "ประสานงานกับ สพร. และหน่วยงานร่วม"}]',
        'riskItems = (risks ?? "") == "" ? [] : [{"risk": risks, "mitigation": riskPlan}]',
        # quarter i = rounded total up to i less the one before, so the four add up
        *[f"planQ{i} = round(round(({CUM(i)}) * requestedAmount * 100) - round(({CUM(i - 1)}) * requestedAmount * 100)) / 10000" for i in range(1, 5)]]),
    task("charter", "หน่วยงานจัดเตรียมเอกสาร Project Charter", 13*D, Y, "agency", "dbis-charter-v2", "P7D"),
    script("file_charter", "บันทึก Project Charter ฉบับแรก", 13.9*D, Y, ["charterRevision = 1", *CHARTER_VIEW]),
    task("summary", "สรุปข้อมูลคำขอ (Report และ Raw Data)", 13.92*D, Y, "dga-officer", "dbis-summary", "P7D"),
    task("announce", "ประกาศผลให้หน่วยงานรับทราบอย่างเป็นทางการ", 13.94*D, Y, "dga-officer", "dbis-announce", "P7D"),
    task("prep_docs", "หน่วยงานจัดเตรียมเอกสารให้เรียบร้อย", 13.96*D, Y, "agency", "dbis-prep-docs", "P7D"),
    task("allocation", "บันทึกและประกาศผลพิจารณาจัดสรรให้หน่วยงานรับทราบ", 14*D, Y, "dga-officer", "dbis-allocation-v2", "P30D"),
    {"id": "gw_alloc", "type": "exclusiveGateway", "name": "ได้รับจัดสรร?", "x": 15*D, "y": Y, "attrs": {"default": "a_no"}},
    script("clear_amount", "ล้างวงเงินจัดสรร", 15*D, LOW, ["allocatedAmount = nil"]),
    task("ack_no_alloc", "หน่วยงานรับทราบผลไม่ได้รับจัดสรร", 15.8*D, LOW, "agency", "dbis-ack-no-allocation", "P7D"),
    {"id": "not_allocated", "type": "endEvent", "name": "ไม่ได้รับจัดสรร", "x": 16*D, "y": LOW},
    script("set_amount", "ตั้งวงเงินที่ได้รับจัดสรร", 15.8*D, Y, ["grantedAmount = allocatedAmount", *view_lines([F("allocatedAmount", "", "number")])]),
    task("adjust", "ปรับแก้ไขข้อมูล (Project Charter โดยละเอียด)", 16*D, Y, "agency", "dbis-adjust-v2", "P7D"),
    script("save_charter", "บันทึกฉบับ Charter", 17*D, Y, [
        "charterRevision = (charterRevision ?? 1) + 1", *CHARTER_VIEW,
        "headConfirm = nil", "headConfirmNote = nil", "finalResult = nil", "finalNote = nil"]),
    task("head_confirm", "หัวหน้าส่วนราชการอนุมัติการเปลี่ยนแปลงข้อมูล", 18*D, Y, "agency-head", "dbis-head-confirm", "P3D"),
    {"id": "gw_confirm", "type": "exclusiveGateway", "name": "อนุมัติ?", "x": 19*D, "y": Y, "attrs": {"default": "hc_back"}},
    task("final_check", "สพร. ตรวจสอบข้อมูลทั้งหมด", 20*D, Y, "dga-officer", "dbis-final-check", "P5D"),
    {"id": "gw_final", "type": "exclusiveGateway", "name": "ถูกต้อง?", "x": 21*D, "y": Y, "attrs": {"default": "fc_back"}},
    task("follow_up", "ติดตามผลโครงการจนปิดโครงการ", 22*D, Y, "dga-officer", "dbis-close-project", "P365D"),
    {"id": "end", "type": "endEvent", "name": "ปิดโครงการ", "x": 23*D, "y": Y},
]
req_flows = [
    ("f1", "start", "assess"), ("f1b", "assess", "score"), ("f2", "score", "gw_ready"),
    ("r_yes", "gw_ready", "proposal", "${readinessScore >= 5}"), ("r_no", "gw_ready", "readiness_result"),
    ("t1", "readiness_result", "gw_retry"), ("t_again", "gw_retry", "assess", "${readinessNext == \"again\"}"), ("t_stop", "gw_retry", "not_ready"),
    ("f3", "proposal", "save_rev"), ("f3b", "save_rev", "head_approve"), ("f4", "head_approve", "gw_head"),
    ("h_ok", "gw_head", "dga_check", "${headDecision == \"approve\"}"), ("h_back", "gw_head", "proposal"),
    ("f5", "dga_check", "gw_check"),
    ("c_ok", "gw_check", "save_profile", "${checkResult == \"complete\"}"), ("c_back", "gw_check", "proposal"),
    ("f5b", "save_profile", "screening"), ("f6", "screening", "gw_screen"),
    ("s_pass", "gw_screen", "prep_charter", "${screenResult == \"pass\"}"),
    ("s_rev", "gw_screen", "proposal", "${screenResult == \"revise\"}"), ("s_cancel", "gw_screen", "ack_cancel"),
    ("x1", "ack_cancel", "cancelled"),
    ("f7a", "prep_charter", "charter"), ("f7", "charter", "file_charter"), ("f7b", "file_charter", "summary"), ("f7c", "summary", "announce"), ("f7d", "announce", "prep_docs"), ("f7e", "prep_docs", "allocation"), ("f8", "allocation", "gw_alloc"),
    ("a_go", "set_amount", "adjust"), ("a_yes", "gw_alloc", "set_amount", "${allocated == \"yes\"}"), ("a_no", "gw_alloc", "clear_amount"), ("a_no2", "clear_amount", "ack_no_alloc"), ("a_no3", "ack_no_alloc", "not_allocated"),
    ("f9", "adjust", "save_charter"), ("f9b", "save_charter", "head_confirm"), ("f10", "head_confirm", "gw_confirm"),
    ("hc_ok", "gw_confirm", "final_check", "${headConfirm == \"approve\"}"), ("hc_back", "gw_confirm", "adjust"),
    ("f11", "final_check", "gw_final"),
    ("fc_ok", "gw_final", "follow_up", "${finalResult == \"complete\"}"), ("fc_back", "gw_final", "adjust"),
    ("f12", "follow_up", "end"),
]

# ---- the monitoring flow (annex C)
PLANNED = ('planQ1 == nil || quarter == nil ? nil : (planQ1 ?? 0) + (quarter in ["q2", "q3", "q4"] ? (planQ2 ?? 0) : 0)'
           ' + (quarter in ["q3", "q4"] ? (planQ3 ?? 0) : 0) + (quarter == "q4" ? (planQ4 ?? 0) : 0)')
MET = '((.direction ?? "min") == "max" ? .actual <= .target : .actual >= .target)'
mon_nodes = [
    {"id": "start", "type": "startEvent", "name": "สพร. ติดตามรวบรวมผล", "x": 0, "y": Y},
    script("prep_report", "ยกตัวชี้วัดและแผนจาก Project Charter", D, Y, [
        'kpiResults = kpiResults ?? map(charterKpis ?? [], {{"kind": .kind, "kpi": .kpi, "direction": .direction, "target": .target, "unit": .unit}})',
        'milestoneResults = milestoneResults ?? map(milestones ?? [], {{"milestone": .milestone, "dueDate": .dueDate}})',
        "plannedDisbursed = " + PLANNED, *view_lines(PLAN_FIELDS)]),
    task("report", "รายงานผลโครงการ / ตัวชี้วัด", 2*D, Y, "agency", "dbis-progress-v2", "P15D"),
    script("compare", "เทียบผลกับเป้าหมาย", 3*D, Y, [
        'kpiCompare = map(kpiResults ?? [], {{"kpi": .kpi, "direction": .direction == "max" ? "ไม่เกิน" : "ไม่น้อยกว่า", "target": .target, "actual": .actual, "unit": .unit, '
        '"achieved": .actual == nil || .target == nil ? nil : (.direction ?? "min") == "max" ? (.actual > 0 ? round(.target * 10000 / .actual) / 100 : 100) : (.target > 0 ? round(.actual * 10000 / .target) / 100 : 100), '
        '"result": .actual == nil || .target == nil ? "ยังไม่มีผล" : ' + MET + ' ? "บรรลุเป้าหมาย" : "ไม่บรรลุเป้าหมาย"}})',
        "progressCheck = nil", "progressNote = nil",
        "plannedDisbursed = " + PLANNED, *view_lines([F("plannedDisbursed", "", "number")]), *PROGRESS_VIEW]),
    task("verify", "พิจารณาตรวจสอบความถูกต้องครบถ้วน", 4*D, Y, "dga-officer", "dbis-progress-check-v2", "P5D"),
    {"id": "gw_verify", "type": "exclusiveGateway", "name": "ผ่าน?", "x": 5*D, "y": Y, "attrs": {"default": "v_back"}},
    task("compile", "รวบรวมจัดทำรายงานเสนอ", 6*D, Y, "dga-officer", "dbis-compile-v2", "P7D"),
    {"id": "end", "type": "endEvent", "name": "รายงานเสนอคณะกรรมการ", "x": 7*D, "y": Y},
]
mon_flows = [
    ("m1", "start", "prep_report"), ("m1b", "prep_report", "report"), ("m2", "report", "compare"), ("m2b", "compare", "verify"),
    ("m3", "verify", "gw_verify"),
    ("v_ok", "gw_verify", "compile", "${progressCheck == \"pass\"}"), ("v_back", "gw_verify", "report"),
    ("m4", "compile", "end"),
]

decide = lambda key, label, *o: F(key, label, "radio", required=True, options=opts(*o), page="decision")

forms = {
    "dbis-readiness-v2": ("แบบประเมินความพร้อมเบื้องต้น (Readiness Self-Assessment)", [
        F("intro", "ตอบทุกข้อ: ได้คะแนนรวม 5–7 ผ่านเกณฑ์ และเข้าสู่การยื่นคำขอได้; 0–4 ยังไม่ผ่าน", "section"),
        F("projectName", "ชื่อโครงการ", "text", required=True),
        F("agencyName", "ชื่อหน่วยงาน", "text", required=True, width=6),
        F("agencyOrg", "หน่วยงานในทะเบียน (ถ้ามี)", "org", width=6,
          help="เลือกหน่วยงานของท่านเอง คำขอและรายงานติดตามผลจะเป็นของหน่วยงานนี้"),
        F("ministry", "สังกัด/กระทรวง", "select", required=True, options=MINISTRIES, width=6),
        F("budgetYear", "ปีงบประมาณ", "select", required=True, options=YEARS[:2], width=6),
        *[F(f"q{i}", f"{i}. {q}", "radio", required=True, options=YESNO) for i, (q, _) in enumerate(READINESS, 1)]]),
    "dbis-readiness-result": ("ผลประเมินความพร้อมและคำแนะนำ", [
        F("notReady", "ยังไม่ผ่านเกณฑ์ (ต้องได้ 5 คะแนนขึ้นไป) จึงยังเข้าหน้ายื่นคำของบประมาณไม่ได้ โปรดนำโครงการกลับไปทบทวนตามคำแนะนำ", "section"),
        F("projectName", "ชื่อโครงการ", "display", width=8),
        F("readinessScore", "คะแนนที่ได้ (เต็ม 7)", "display", width=4),
        ADVICE_TABLE,
        F("readinessNext", "ดำเนินการต่อ", "radio", required=True,
          options=opts(("again", "ปรับปรุงแล้ว ประเมินใหม่"), ("stop", "ปิดคำขอนี้ไว้ก่อน")))]),
    "dbis-proposal-v2": ("แบบฟอร์มการยื่นข้อเสนอโครงการ (คำของบประมาณ)",
                      [F(f"part{i}", name, "section", page=f"p{i}") for i, (_, name) in enumerate(PARTS, 1)] + proposal_fields, proposal_pages),
    "dbis-head-approval-v2": ("ความเห็นหัวหน้าส่วนราชการ", [
        decide("headDecision", "ผลการพิจารณา", ("approve", "อนุมัติให้ยื่นคำขอ"), ("revise", "ส่งกลับให้ปรับแก้")),
        F("headComment", "ความเห็น", "textarea", page="decision", help="ต้องกรอกเมื่อส่งกลับ"),
        *request_summary("request")], [P("decision", "ผลการพิจารณา"), P("request", "ข้อมูลคำขอ")]),
    "dbis-project-profile": ("แบบฟอร์ม Project Profile", [
        *request_summary("request"), *profile_fields,
        decide("checkResult", "ผลการตรวจสอบ", ("complete", "ครบถ้วน ถูกต้อง"), ("incomplete", "ไม่ครบถ้วน ส่งกลับปรับแก้ (Rev.)")),
        F("checkNote", "สิ่งที่ต้องแก้ไข", "textarea", required=True, page="decision", **when("checkResult", "incomplete"))],
        [P("request", "1. ข้อมูลโครงการจากคำขอ"), P("profile", "2. วิเคราะห์โครงการ (สพร.)"), P("decision", "3. ผลการตรวจสอบ")]),
    "dbis-screening-v2": ("ผลการกลั่นกรองโครงการ", [
        decide("screenResult", "ผลกลั่นกรอง", ("pass", "ผ่านการกลั่นกรอง"), ("revise", "ปรับแก้ / ขอข้อมูลเพิ่มเติม"), ("cancel", "ไม่ผ่าน — ยกเลิกคำขอ")),
        F("screenScore", "คะแนนกลั่นกรอง (0-100)", "number", min=0, max=100, page="decision"),
        F("screenNote", "ความเห็นคณะทำงาน", "textarea", required=True, page="decision"),
        *ro(profile_fields, "profile"), *request_summary("request")],
        [P("decision", "ผลการกลั่นกรอง"), P("profile", "Project Profile"), P("request", "ข้อมูลคำขอ")]),
    "dbis-summary": ("สรุปข้อมูลคำขอ (Report และ Raw Data)", [
        F("summaryText", "สรุปข้อมูลคำขอเพื่อประกอบการพิจารณา", "textarea", required=True, page="decision",
          help="ตัวเลขภาพรวมดูได้จากแดชบอร์ด D-BIS และส่งออกข้อมูลดิบได้จากเมนู Reports"),
        F("summaryFiles", "รายงานสรุปและไฟล์ข้อมูลดิบ (Raw Data)", "file", page="decision"),
        *charter_summary("charter")], [P("decision", "สรุปข้อมูลคำขอ"), P("charter", "Project Charter")]),
    "dbis-announce": ("ประกาศให้หน่วยงานรับทราบ", [
        F("projectName", "ชื่อโครงการ", "display"),
        F("announceDate", "วันที่ประกาศ", "date", required=True, width=6),
        F("announceNote", "ข้อความประกาศและเอกสารที่หน่วยงานต้องเตรียม", "textarea", required=True),
        F("announceFile", "ไฟล์ประกาศ", "file")]),
    "dbis-prep-docs": ("จัดเตรียมเอกสารให้เรียบร้อย", [
        F("projectName", "ชื่อโครงการ", "display"), F("announceDate", "วันที่ประกาศ", "display", width=6),
        F("announceNote", "ข้อความประกาศจาก สพร.", "display"), F("announceFile", "ไฟล์ประกาศ", "file", readOnly=True, **when("announceFile", op="filled")),
        F("prepNote", "สรุปเอกสารที่จัดเตรียม", "textarea", required=True), F("prepFiles", "เอกสารที่จัดเตรียม", "file")]),
    "dbis-ack-no-allocation": ("รับทราบผลไม่ได้รับจัดสรร", [
        F("projectName", "ชื่อโครงการ", "display"), F("allocationDate", "วันที่ประกาศผล", "display"), F("allocationNote", "มติ / เหตุผล", "display"),
        F("allocationFile", "ไฟล์ประกาศ", "file", readOnly=True, **when("allocationFile", op="filled")),
        F("allocationAck", "การรับทราบ", "radio", required=True, options=opts(("yes", "รับทราบผลการพิจารณา")))]),
    "dbis-ack-cancel": ("รับทราบคำขอยกเลิก", [
        F("projectName", "ชื่อโครงการ", "display"), F("screenNote", "เหตุผลจากคณะทำงานกลั่นกรอง", "display"),
        F("cancelAck", "การรับทราบ", "radio", required=True, options=opts(("yes", "รับทราบการยกเลิกคำขอ")))]),
    "dbis-charter-v2": ("แบบฟอร์ม Project Charter", [*charter_fields, *ro([F("requestedAmount", "งบประมาณที่ขอ (ล้านบาท) — ผลรวมงบประมาณโดยละเอียดและแผนรายไตรมาสต้องเท่ากับยอดนี้", "number")], "c4")], charter_pages),
    "dbis-allocation-v2": ("ผลการพิจารณาจัดสรรงบประมาณ", [
        *ro([F("requestedAmount", "งบประมาณที่ขอ (ล้านบาท)", "number")], "decision"),
        decide("allocated", "ผลการพิจารณา", ("yes", "ได้รับจัดสรร"), ("no", "ไม่ได้รับจัดสรร")),
        F("allocatedAmount", "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "number", required=True, min=0.0001, message="ต้องมากกว่า 0", page="decision", **when("allocated", "yes")),
        F("allocationDate", "วันที่ประกาศผล", "date", required=True, page="decision", width=6),
        F("allocationNote", "ข้อความประกาศ มติ หรือเหตุผล", "textarea", required=True, page="decision", help="หน่วยงานจะเห็นข้อความนี้"),
        F("allocationFile", "ไฟล์ประกาศ", "file", page="decision"),
        *charter_summary("charter")], [P("decision", "ผลการพิจารณา"), P("charter", "Project Charter")]),
    "dbis-adjust-v2": ("แบบฟอร์ม Project Charter (ปรับแก้ตามวงเงินที่ได้รับจัดสรร)", [
        *AMOUNTS("adj"),
        F("allocationDate", "วันที่ประกาศผล", "display", page="adj", **when("allocationDate", op="filled")),
        F("allocationNote", "มติ / หมายเหตุการจัดสรร", "display", page="adj", **when("allocationNote", op="filled")),
        F("allocationFile", "ไฟล์ประกาศ", "file", readOnly=True, page="adj", **when("allocationFile", op="filled")),
        F("headConfirmNote", "ความเห็นหัวหน้าส่วนราชการ", "display", page="adj", **when("headConfirmNote", op="filled")),
        F("finalNote", "สิ่งที่ สพร. ขอให้แก้ไข", "display", page="adj", **when("finalNote", op="filled")),
        F("adjustNote", "สรุปการปรับแก้", "textarea", required=True, page="adj",
          help="ปรับงบประมาณโดยละเอียดและแผนใช้จ่ายรายไตรมาสในหน้า 4 ให้รวมเท่ากับวงเงินที่ได้รับจัดสรร"),
        *charter_fields], [P("adj", "วงเงินและการปรับแก้"), *charter_pages]),
    "dbis-head-confirm": ("อนุมัติการเปลี่ยนแปลงข้อมูล", [
        *AMOUNTS("decision"),
        F("allocationNote", "มติ / หมายเหตุการจัดสรร", "display", page="decision", **when("allocationNote", op="filled")),
        *ro([F("adjustNote", "สรุปการปรับแก้", "textarea")], "decision"),
        decide("headConfirm", "ผลการพิจารณา", ("approve", "อนุมัติการเปลี่ยนแปลงข้อมูล"), ("revise", "ส่งกลับให้ปรับแก้")),
        F("headConfirmNote", "ความเห็น", "textarea", page="decision", help="ต้องกรอกเมื่อส่งกลับ"),
        *charter_summary("charter")], [P("decision", "ผลการพิจารณา"), P("charter", "Project Charter")]),
    "dbis-final-check": ("ผลการตรวจสอบข้อมูลทั้งหมดโดย สพร.", [
        *AMOUNTS("decision"),
        F("allocationNote", "มติ / หมายเหตุการจัดสรร", "display", page="decision", **when("allocationNote", op="filled")),
        *ro([F("adjustNote", "สรุปการปรับแก้", "textarea")], "decision"),
        decide("finalResult", "ผลการตรวจสอบ", ("complete", "ครบถ้วน ถูกต้อง"), ("incomplete", "ไม่ครบถ้วน ส่งกลับปรับแก้")),
        F("finalNote", "สิ่งที่ต้องแก้ไข", "textarea", required=True, page="decision", **when("finalResult", "incomplete")),
        *charter_summary("charter")], [P("decision", "ผลการตรวจสอบ"), P("charter", "Project Charter")]),
    "dbis-close-project": ("ปิดโครงการ", [
        F("closeIntro", "เปิดรายงานติดตามผลรายไตรมาสได้จากปุ่ม “เปิดรายงานติดตามผล” ในหน้าคำขอ ส่งแบบฟอร์มนี้เมื่อโครงการสิ้นสุดเท่านั้น", "section"),
        F("closeResult", "ผลสุดท้ายของโครงการ", "radio", required=True, options=opts(("done", "แล้วเสร็จ"), ("stopped", "ยุติโครงการ"))),
        F("closeNote", "สรุปผลการปิดโครงการ", "textarea", required=True)]),
    "dbis-progress-v2": ("แบบฟอร์มการติดตามรายงานผลโครงการ", progress_fields, progress_pages),
    "dbis-progress-check-v2": ("ผลการตรวจสอบรายงาน", [
        decide("progressCheck", "ผลการตรวจสอบ", ("pass", "ถูกต้องครบถ้วน"), ("revise", "ไม่ผ่าน ส่งกลับปรับแก้")),
        F("progressNote", "สิ่งที่ต้องแก้ไข", "textarea", required=True, page="decision", **when("progressCheck", "revise")),
        *progress_summary("report")], [P("decision", "ผลการตรวจสอบ"), P("report", "รายงานผลและการเทียบเป้าหมาย")]),
    "dbis-compile-v2": ("รวบรวมจัดทำรายงานเสนอ", [
        F("reportNote", "สรุปสำหรับผู้บริหาร (Executive Summary)", "textarea", required=True, page="decision"),
        F("reportFile", "รายงานสรุปผล", "file", page="decision"),
        *progress_summary("report")], [P("decision", "รายงานเสนอ"), P("report", "รายงานผลและการเทียบเป้าหมาย")]),
    "dbis-open-monitoring-v2": ("เปิดรายงานติดตามผล", [
        F("title", "ชื่อรายงาน", "text", required=True, default="รายงานติดตามผลโครงการ"),
        F("quarter", "ไตรมาสที่รายงาน", "select", required=True, options=QUARTERS,
          help="เปิดรายงานไตรมาสละ 1 ฉบับต่อโครงการ รายงานซ้ำจะถูกนับยอดซ้ำในแดชบอร์ด"),
        F("agencyOrg", "หน่วยงานในทะเบียน", "org", help="เลือกเมื่อคำขอไม่ได้ระบุหน่วยงานในทะเบียนไว้ มิฉะนั้นหน่วยงานอาจไม่เห็นรายงานนี้")]),
}

screens = {
    "dbis-task": {"name": "หน้างาน D-BIS", "kind": "task", "layout": {"rows": [
        {"cols": [{"width": 12, "widget": "form"}]},
        {"cols": [{"width": 12, "widget": "caseInfo"}]},
        {"cols": [{"width": 6, "widget": "attachments"}, {"width": 6, "widget": "history"}]}]}},
    "dbis-review": {"name": "หน้าพิจารณาคำขอ", "kind": "task", "roles": ["dga-officer", "agency-head"], "layout": {"rows": [
        {"cols": [{"width": 12, "widget": "form"}]},
        {"cols": [{"width": 12, "widget": "caseInfo"}]},
        {"cols": [{"width": 6, "widget": "attachments"}, {"width": 6, "widget": "history"}]}]}},
    "dbis-overview": {"name": "ภาพรวมคำขอ", "kind": "case", "layout": {"rows": [
        {"cols": [{"width": 12, "widget": "caseInfo"}]},
        {"cols": [{"width": 12, "widget": "flow"}]},
        {"cols": [{"width": 6, "widget": "subCases"}, {"width": 6, "widget": "history"}]}]}},
}

def spread(nodes):
    """Even spacing on the main row; side steps sit half a
    step to the right of the one they had the same x as, so that lines run clear of the boxes."""
    at = {x: i * D for i, x in enumerate(sorted({n["x"] for n in nodes if n["y"] == Y}))}
    for n in nodes:
        n["x"] = at[n["x"]] + (90 if n["y"] == LOW else 0)


spread(req_nodes)


# every task opens on a full-width screen (the tables need it)
def bindings(nodes):
    return [{"nodeId": n["id"], "ui": "form", "formKey": n["attrs"]["cm:form"],
             "screenKey": "dbis-task" if n["attrs"]["cm:role"] == "agency" else "dbis-review"}
            for n in nodes if n["type"] == "userTask"]


bindings_req, bindings_mon = bindings(req_nodes), bindings(mon_nodes)


# ---- case data and rules. A rule that cannot be evaluated is skipped by the
# server, so number columns are checked for type before any sum uses them.
def R(cond, check, message):
    return {"when": cond, "check": check, "message": message}


num = lambda c: f'(type(.{c}) == "nil" || (type(.{c}) in ["float", "int"] && .{c} >= 0))'
has = lambda c: f'(trim(string(.{c} ?? "")) != "")'
same = lambda a, b: f"abs(({a}) - ({b})) < 0.00005"  # amounts have 4 decimals
asked = "usesCloud != nil && requestedAmount != nil"  # filled in on this version of the form (1.0 had no cloud question)
chartered = "charterInScope != nil"       # the charter has been filled in
PLAN_SUM = "(planQ1 ?? 0) + (planQ2 ?? 0) + (planQ3 ?? 0) + (planQ4 ?? 0)"
COST_SUM = "sum(charterCostItems ?? [], {.amount ?? 0})"
MONTHS = "(date(endDate).Year() - date(startDate).Year()) * 12 + int(date(endDate).Month()) - int(date(startDate).Month())"

FOUR = lambda x: f"abs(({x}) * 10000 - round(({x}) * 10000)) < 0.001"  # at most 4 decimals
WHOLE = lambda k: f'(({k} ?? "") == "" ? 0 : int({k}))'
BUDGETS = ("opexAmount", "capexAmount", "subsidyAmount", "otherAmount")
no_null = lambda *ts: [R("true", f"none({t} ?? [], {{# == nil}})", "ตารางมีแถวที่ไม่มีข้อมูล") for t in ts]
MANDATORY = [k for k in KPI_ROWS if k["kind"] == "mandatory"]

model_req = {
    "stages": [
        {"key": "readiness", "name": "ประเมินความพร้อม", "kind": "primary", "steps": ["assess", "score", "gw_ready", "readiness_result", "gw_retry"]},
        {"key": "proposal", "name": "ยื่นคำของบประมาณ", "kind": "primary", "sla": "P21D",
         "steps": ["proposal", "save_rev", "head_approve", "gw_head"]},
        {"key": "review", "name": "ตรวจสอบและกลั่นกรอง", "kind": "primary", "sla": "P20D",
         "steps": ["dga_check", "gw_check", "save_profile", "screening", "gw_screen", "prep_charter", "charter", "file_charter"]},
        {"key": "allocation", "name": "พิจารณาจัดสรร", "kind": "primary", "steps": ["summary", "announce", "prep_docs", "allocation", "gw_alloc", "set_amount", "clear_amount"]},
        {"key": "finalize", "name": "ปรับแก้ตามวงเงิน", "kind": "primary",
         "steps": ["adjust", "save_charter", "head_confirm", "gw_confirm", "final_check", "gw_final"]},
        {"key": "monitoring", "name": "ติดตามผลโครงการ", "kind": "primary", "steps": ["follow_up"]},
        {"key": "closed", "name": "ปิดโครงการ", "kind": "resolution", "steps": ["end"]},
        # other ways to end, apart so that the dashboard can tell them from finished projects
        {"key": "x_not_ready", "name": "ไม่ผ่านความพร้อม", "kind": "alternate", "entry": "not_ready", "steps": ["not_ready"]},
        {"key": "x_cancelled", "name": "ยกเลิกคำขอ", "kind": "alternate", "entry": "ack_cancel", "steps": ["ack_cancel", "cancelled"]},
        {"key": "x_not_allocated", "name": "ไม่ได้รับจัดสรร", "kind": "alternate", "entry": "ack_no_alloc", "steps": ["ack_no_alloc", "not_allocated"]},
    ],
    "data": [
        {"key": "projectName", "label": "ชื่อโครงการ", "type": "text", "required": True, "summary": True, "searchable": True},
        {"key": "agencyName", "label": "หน่วยงาน", "type": "text", "summary": True, "searchable": True},
        {"key": "ministry", "label": "กระทรวง", "type": "enum", "options": MINISTRIES, "summary": True, "searchable": True},
        {"key": "agencyOrg", "label": "หน่วยงานในทะเบียน", "type": "org", "caseOrganization": True},
        {"key": "budgetApproach", "label": "แนวทางการของบประมาณ", "type": "text", "searchable": True},
        {"key": "budgetYear", "label": "ปีงบประมาณ", "type": "enum", "options": YEARS, "summary": True},
        {"key": "readinessScore", "label": "คะแนนความพร้อม (เต็ม 7)", "type": "number", "calc": SCORE, "summary": True},
        {"key": "revision", "label": "ฉบับคำขอ (Rev.)", "type": "number", "summary": True},
        {"key": "requestedAmount", "label": "งบประมาณที่ขอ (ล้านบาท)", "type": "number", "summary": True},
        *[{"key": k, "label": n + " (ล้านบาท)", "type": "number"} for k, n in (("opexAmount", "งบดำเนินงาน"), ("capexAmount", "งบลงทุน"),
                                                                              ("subsidyAmount", "งบอุดหนุน"), ("otherAmount", "งบรายจ่ายอื่น"))],
        {"key": "cloudTotal", "label": "ค่าใช้บริการคลาวด์ (บาท)", "type": "money",
         "calc": 'usesCloud == "yes" ? sum(cloudItems ?? [], {.total ?? 0}) : nil'},
        {"key": "allocatedAmount", "label": "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "type": "number", "summary": True},
        {"key": "allocationNote", "label": "มติ / หมายเหตุการจัดสรร", "type": "longtext"},
        {"key": "projectType", "label": "ลักษณะโครงการ", "type": "enum", "options": PROJECT_TYPES},
        {"key": "strategies", "label": "ยุทธศาสตร์", "type": "list", "options": STRATEGIES},
        {"key": "duplicateCheck", "label": "ผลตรวจความซ้ำซ้อน", "type": "enum",
         "options": opts(("none", "ไม่พบโครงการซ้ำซ้อน"), ("found", "พบโครงการที่อาจซ้ำซ้อน"))},
        {"key": "screenScore", "label": "คะแนนกลั่นกรอง", "type": "number"},
        {"key": "charterRevision", "label": "ฉบับ Project Charter", "type": "number"},
        {"key": "closeResult", "label": "ผลสุดท้ายของโครงการ", "type": "enum", "options": opts(("done", "แล้วเสร็จ"), ("stopped", "ยุติโครงการ"))},
    ],
    "rules": [
        *no_null("objectives", "kpis", "partners", "beneficiaries", "actionPlan", "costItems", "cloudItems", "checklist", "charterObjectives",
                 "deliverables", "milestones", "charterCostItems", "charterKpis", "team", "charterPartners", "riskItems"),
        R("pdpaConsent != nil", "pdpaConsent == true", "ต้องกดรับทราบคำประกาศความเป็นส่วนตัวก่อนยื่นคำขอ"),
        R(asked, FOUR("requestedAmount"),
          "งบประมาณที่ขอรับจัดสรรมีทศนิยมได้ไม่เกิน 4 ตำแหน่ง"),
        R(asked, same("requestedAmount", "(opexAmount ?? 0) + (capexAmount ?? 0) + (subsidyAmount ?? 0) + (otherAmount ?? 0)"),
          "งบประมาณที่ขอรับจัดสรรต้องเท่ากับผลรวมของงบดำเนินงาน งบลงทุน งบอุดหนุน และงบรายจ่ายอื่น"),
        R(asked, "all(costItems ?? [], {" + num("amount") + "})", "รายการค่าใช้จ่าย: จำนวนเงินต้องเป็นตัวเลขและไม่ติดลบ"),
        R(asked, " && ".join(FOUR(f"{k} ?? 0") for k in BUDGETS) + " && all(costItems ?? [], {" + FOUR(".amount ?? 0") + "})",
          "งบแต่ละประเภทและทุกรายการค่าใช้จ่ายมีทศนิยมได้ไม่เกิน 4 ตำแหน่ง"),
        R(asked, 'usesCloud == "yes" || all(costItems ?? [], {!(string(.item ?? "") startsWith "1.2.7") || (.amount ?? 0) == 0})',
          "มีค่าใช้บริการคลาวด์ในข้อ 1.2.7 ต้องเลือก “ใช้” และกรอกตารางคลาวด์"),
        R(asked, "all(beneficiaries ?? [], {" + num("count") + "})", "กลุ่มเป้าหมาย: จำนวนต้องเป็นตัวเลขและไม่ติดลบ"),
        R(asked, "all(costItems ?? [], {(.amount ?? 0) == 0 || (" + has("category") + " && " + has("item") + ")})",
          "รายการค่าใช้จ่าย: รายการที่มีจำนวนเงินต้องระบุหมวดงบและชื่อรายการ"),
        *[R(asked, same(f'sum(filter(costItems ?? [], {{.category == "{k}"}}), {{.amount ?? 0}})', f"{f} ?? 0"),
            f"ส่วนที่ 6: ผลรวมรายการหมวด{n}ต้องเท่ากับยอด{n}ในส่วนที่ 1")
          for k, f, n in (("opex", "opexAmount", "งบดำเนินงาน"), ("capex", "capexAmount", "งบลงทุน"),
                          ("subsidy", "subsidyAmount", "งบอุดหนุน"), ("other", "otherAmount", "งบรายจ่ายอื่น"))],
        R(asked, 'all(costItems ?? [], {!(.category in ["capex", "other"]) || (.amount ?? 0) == 0 || ' + has("note") + "})",
          "ส่วนที่ 6: งบลงทุนและงบรายจ่ายอื่นต้องระบุรายละเอียด"),
        R(asked, "any(objectives ?? [], {" + has("objective") + "})", "ต้องระบุวัตถุประสงค์โครงการอย่างน้อย 1 ข้อ"),
        R(asked, "any(partners ?? [], {" + has("partner") + "})", "ต้องระบุหน่วยงานร่วมบูรณาการอย่างน้อย 1 หน่วยงาน"),
        R(asked, "any(beneficiaries ?? [], {" + has("detail") + " || (.count ?? 0) != 0})", "ต้องระบุรายละเอียดกลุ่มเป้าหมายอย่างน้อย 1 กลุ่ม"),
        R(asked, 'all(kpis ?? [], {(.kind != "mandatory" && !' + has("kpi") + " && .target == nil) || (" + has("kpi") + ' && type(.target) in ["float", "int"] && .target >= 0)})',
          "ตัวชี้วัดทุกข้อต้องมีรายละเอียดและค่าเป้าหมายเป็นตัวเลข"),
        R(asked, " && ".join(f'any(kpis ?? [], {{.kind == "mandatory" && string(.kpi ?? "") contains {lit(k["kpi"])} && (.target ?? 0) >= {k["target"]}}})' for k in MANDATORY),
          "ต้องมีตัวชี้วัดตามที่แผนงานกำหนด (บังคับ) ครบ 2 ข้อ คงข้อความตามแบบ และเป้าหมายไม่ต่ำกว่า 100 และ 10"),
        R('usesCloud != nil && (startDate ?? "") != "" && (endDate ?? "") != ""', "endDate >= startDate", "วันที่สิ้นสุดโครงการต้องไม่ก่อนวันที่เริ่มดำเนินการ"),
        R('usesCloud != nil && (startDate ?? "") != "" && (goLiveDate ?? "") != ""', "goLiveDate >= startDate", "วันที่เริ่มให้บริการต้องไม่ก่อนวันที่เริ่มดำเนินการ"),
        R('usesCloud != nil && (startDate ?? "") != "" && (endDate ?? "") != "" && ((durationYears ?? "") != "" || (durationMonths ?? "") != "")',
          f"abs({WHOLE('durationYears')} * 12 + {WHOLE('durationMonths')} - ({MONTHS})) <= 1", "ระยะเวลาทำโครงการ (ปี/เดือน) ไม่ตรงกับวันที่เริ่มและวันที่สิ้นสุด"),
        R(asked, "all(actionPlan ?? [], {" + " && ".join(f"{num(c)} && (.{c} ?? 0) <= 100" for c in ("q1", "q2", "q3", "q4", "b1", "b2", "b3", "b4")) + "})",
          "แผนการดำเนินโครงการ: ทุกช่องต้องเป็นตัวเลข 0-100"),
        R(asked, "sum(actionPlan ?? [], {(.b1 ?? 0) + (.b2 ?? 0) + (.b3 ?? 0) + (.b4 ?? 0)}) <= 100.001", "แผนการใช้งบประมาณรวมทุกไตรมาสต้องไม่เกินร้อยละ 100"),
        R('usesCloud == "yes"', "len(cloudItems ?? []) > 0 && all(cloudItems ?? [], {" + has("item") + " && " + has("provider") + ' && type(.total) in ["float", "int"] && .total >= 0})',
          "รายการคลาวด์ทุกแถวต้องระบุรายการ ผู้จัดหา และรวมเงิน (บาท)"),
        R('usesCloud == "yes"', "all(cloudItems ?? [], {" + " && ".join(num(c) for c in ("qty", "days", "unitPrice")) + "})",
          "รายการคลาวด์: จำนวน จำนวนวัน และราคาต่อหน่วยต้องเป็นตัวเลขและไม่ติดลบ"),
        R('usesCloud == "yes" && requestedAmount != nil', "sum(cloudItems ?? [], {.total ?? 0}) <= requestedAmount * 1000000 + 0.5", "ค่าใช้บริการคลาวด์รวมต้องไม่เกินงบประมาณที่ขอ"),
        R("usesCloud != nil && nationalPlan != nil", '!("none" in nationalPlan) || len(nationalPlan) == 1', "เลือก “ไม่ได้บรรจุ” พร้อมกับแผนอื่นไม่ได้"),
        R("usesCloud != nil && nationalPlan != nil", '!("other" in nationalPlan) || trim(string(nationalPlanOther ?? "")) != ""', "โปรดระบุชื่อแผนอื่นๆ ที่ได้รับการบรรจุ"),
        R("usesCloud != nil && docTypes != nil", '!("none" in docTypes) || len(docTypes) == 1', "เลือก “ไม่มีเอกสารประกอบ” พร้อมกับเอกสารอื่นไม่ได้"),
        R("usesCloud != nil && docTypes != nil", '!("other" in docTypes) || trim(string(docOther ?? "")) != ""', "โปรดระบุชื่อเอกสารอื่นๆ"),
        R("usesCloud != nil && docTypes != nil", '"none" in docTypes || len(documents ?? []) > 0', "โปรดแนบเอกสารประกอบตามที่เลือกไว้"),
        R("usesCloud != nil", 'all([startDate, endDate, goLiveDate, charterStart, charterEnd, announceDate, allocationDate], {(# ?? "") < "2400"}) && all(milestones ?? [], {(.dueDate ?? "") < "2400"})',
          "วันที่ต้องใช้ปี ค.ศ. เช่น 2026"),
        # reviews
        R('headDecision == "revise"', 'trim(string(headComment ?? "")) != ""', "โปรดระบุความเห็นเมื่อส่งกลับให้ปรับแก้"),
        R('headConfirm == "revise"', 'trim(string(headConfirmNote ?? "")) != ""', "โปรดระบุความเห็นเมื่อส่งกลับให้ปรับแก้"),
        R('checklist != nil && checkResult == "complete"', 'trim(string(profileSummary ?? "")) != "" && duplicateCheck != nil', "Project Profile: ต้องกรอกบทสรุปโครงการและผลตรวจความซ้ำซ้อนก่อนส่งกลั่นกรอง"),
        R('checklist != nil && checkResult == "complete"', 'all(checklist ?? [], {.status in ["ok", "na"]})', "Project Profile: รายการตรวจความครบถ้วนต้องผ่านทุกส่วนก่อนส่งกลั่นกรอง"),
        # charter
        R('(charterStart ?? "") != "" && (charterEnd ?? "") != ""', "charterEnd >= charterStart", "Project Charter: วันที่สิ้นสุดต้องไม่ก่อนวันที่เริ่ม"),
        R(chartered, "any(charterObjectives ?? [], {" + has("objective") + "})", "Project Charter: ต้องระบุวัตถุประสงค์อย่างน้อย 1 ข้อ"),
        R(chartered, "any(deliverables ?? [], {" + has("deliverable") + "})", "Project Charter: ต้องระบุสิ่งส่งมอบอย่างน้อย 1 รายการ"),
        R(chartered, "len(milestones ?? []) > 0 && all(milestones ?? [], {" + has("milestone") + " && " + has("dueDate") + "})", "Project Charter: แผนงานหลักทุกงวดต้องมีชื่อและกำหนดแล้วเสร็จ"),
        R(chartered, "len(charterKpis ?? []) > 0 && all(charterKpis ?? [], {" + has("kpi") + ' && type(.target) in ["float", "int"] && .target >= 0})', "Project Charter: ตัวชี้วัดทุกข้อต้องมีชื่อและค่าเป้าหมายเป็นตัวเลข"),
        R(chartered + " && usesCloud != nil", " && ".join(f'any(charterKpis ?? [], {{.kind == "mandatory" && string(.kpi ?? "") contains {lit(k["kpi"])} && .direction != "max" && (.target ?? 0) >= {k["target"]}}})' for k in MANDATORY),
          "Project Charter: ต้องคงตัวชี้วัดบังคับ 2 ข้อ เกณฑ์ไม่น้อยกว่าเป้าหมาย และเป้าหมายไม่ต่ำกว่า 100 และ 10"),
        R(chartered, "all(charterCostItems ?? [], {(.amount ?? 0) == 0 || (" + has("category") + " && " + has("item") + ")})",
          "Project Charter: รายการงบประมาณที่มีจำนวนเงินต้องระบุหมวดงบและชื่อรายการ"),
        R(chartered, "any(team ?? [], {" + has("name") + "})", "Project Charter: ต้องระบุทีมงานอย่างน้อย 1 คน"),
        R(chartered, "any(riskItems ?? [], {" + has("risk") + " && " + has("mitigation") + "})", "Project Charter: ต้องระบุความเสี่ยงและแผนรับมืออย่างน้อย 1 รายการ"),
        R(chartered, "all(charterCostItems ?? [], {" + num("amount") + "})", "Project Charter: จำนวนเงินต้องเป็นตัวเลขและไม่ติดลบ"),
        R(chartered + " && allocatedAmount == nil", same(COST_SUM, "requestedAmount"), "Project Charter: งบประมาณโดยละเอียดต้องรวมเท่ากับงบประมาณที่ขอ"),
        R(chartered + " && allocatedAmount == nil", same(PLAN_SUM, "requestedAmount"), "Project Charter: แผนใช้จ่ายรายไตรมาสต้องรวมเท่ากับงบประมาณที่ขอ"),
        R('allocated == "no"', 'trim(string(allocationNote ?? "")) != ""', "โปรดระบุมติหรือเหตุผลที่ไม่ได้รับจัดสรร"),
        R('allocated != "no" && allocatedAmount != nil', FOUR("allocatedAmount"), "วงเงินที่ได้รับจัดสรรมีทศนิยมได้ไม่เกิน 4 ตำแหน่ง"),
        R('allocated != "no" && allocatedAmount != nil && requestedAmount != nil', "allocatedAmount <= requestedAmount", "วงเงินที่ได้รับจัดสรรต้องไม่เกินงบประมาณที่ขอ"),
        R(chartered + " && adjustNote != nil && allocatedAmount != nil", same(COST_SUM, "allocatedAmount"), "Project Charter: งบประมาณโดยละเอียดต้องรวมเท่ากับวงเงินที่ได้รับจัดสรร"),
        R(chartered + " && adjustNote != nil && allocatedAmount != nil", same(PLAN_SUM, "allocatedAmount"), "Project Charter: แผนใช้จ่ายรายไตรมาสต้องรวมเท่ากับวงเงินที่ได้รับจัดสรร"),
    ],
    "actions": [
        {"key": "monitor", "label": "เปิดรายงานติดตามผล", "kind": "child", "target": "dbis-monitoring",
         "formKey": "dbis-open-monitoring-v2", "stages": ["monitoring"], "roles": ["dga-officer"],
         "pass": ["agencyOrg", "grantedAmount", "projectName", "agencyName", "ministry", "budgetYear", "allocatedAmount", "charterKpis", "milestones",
                  "planQ1", "planQ2", "planQ3", "planQ4"]},
    ],
}
model_mon = {
    "stages": [
        {"key": "report", "name": "รายงานผล", "kind": "primary", "sla": "P15D", "steps": ["prep_report", "report", "compare"]},
        {"key": "verify", "name": "ตรวจสอบ", "kind": "primary", "steps": ["verify", "gw_verify"]},
        {"key": "compile", "name": "จัดทำรายงานเสนอ", "kind": "primary", "steps": ["compile"]},
        {"key": "closed", "name": "ปิด", "kind": "resolution", "steps": ["end"]},
    ],
    "data": [
        {"key": "projectName", "label": "ชื่อโครงการ", "type": "text", "required": True, "summary": True, "searchable": True},
        {"key": "agencyName", "label": "หน่วยงาน", "type": "text", "summary": True, "searchable": True},
        {"key": "agencyOrg", "label": "หน่วยงานในทะเบียน", "type": "org", "caseOrganization": True},
        {"key": "ministry", "label": "กระทรวง", "type": "enum", "options": MINISTRIES, "summary": True},
        {"key": "budgetYear", "label": "ปีงบประมาณ", "type": "enum", "options": YEARS, "summary": True},
        {"key": "quarter", "label": "ไตรมาส", "type": "enum", "summary": True, "options": QUARTERS},
        {"key": "period", "label": "ปีงบประมาณและไตรมาส", "type": "text",
         "calc": 'budgetYear == nil || quarter == nil ? nil : string(budgetYear) + " ไตรมาส " + trimPrefix(quarter, "q")'},
        {"key": "allocatedAmount", "label": "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "type": "number", "summary": True},
        {"key": "plannedDisbursed", "label": "แผนเบิกจ่ายสะสม (ล้านบาท)", "type": "number",
         "calc": PLANNED},
        {"key": "disbursed", "label": "เบิกจ่ายสะสม (ล้านบาท)", "type": "number", "summary": True},
        {"key": "disbursedPct", "label": "ร้อยละการเบิกจ่าย", "type": "number",
         "calc": "(allocatedAmount ?? 0) > 0 && disbursed != nil ? round(disbursed * 10000 / allocatedAmount) / 100 : nil"},
        {"key": "plannedPct", "label": "ความก้าวหน้าตามแผน (ร้อยละ)", "type": "number"},
        {"key": "progressPct", "label": "ความก้าวหน้า (ร้อยละ)", "type": "number", "summary": True},
        {"key": "kpiTotal", "label": "จำนวนตัวชี้วัด", "type": "number", "calc": "len(kpiResults ?? [])"},
        {"key": "kpiMet", "label": "ตัวชี้วัดที่บรรลุเป้าหมาย", "type": "number",
         "calc": "count(kpiResults ?? [], {.actual != nil && .target != nil && " + MET + "})"},
        {"key": "kpiMetPct", "label": "ตัวชี้วัดที่บรรลุ (ร้อยละ)", "type": "number", "calc": "(kpiTotal ?? 0) > 0 ? round(kpiMet * 10000 / kpiTotal) / 100 : nil"},
        {"key": "projectStatus", "label": "สถานะโครงการ", "type": "enum", "summary": True, "options": STATUSES},
    ],
    "rules": [
        *no_null("kpiResults", "milestoneResults"),
        R("grantedAmount != nil && allocatedAmount != nil", same("allocatedAmount", "grantedAmount"), "วงเงินที่ได้รับจัดสรรต้องตรงกับที่ สพร. บันทึกไว้"),
        R("progressPct != nil && charterKpis != nil", 'all(filter(charterKpis, {.kind == "mandatory"}), {(string(.kpi) + "|" + toJSON(.target) + "|" + (.direction == "max" ? "max" : "min")) in '
          'map(kpiResults ?? [], {string(.kpi ?? "") + "|" + toJSON(.target) + "|" + (.direction == "max" ? "max" : "min")})})', "ต้องรายงานตัวชี้วัดบังคับ เกณฑ์ และค่าเป้าหมายตาม Project Charter ให้ครบทุกข้อ"),
        R("progressPct != nil", 'all(milestoneResults ?? [], {(.dueDate ?? "") < "2400" && (.doneDate ?? "") < "2400"})', "วันที่ต้องใช้ปี ค.ศ. เช่น 2026"),
        R("disbursed != nil && allocatedAmount != nil", "disbursed <= allocatedAmount", "ผลการเบิกจ่ายต้องไม่เกินวงเงินที่ได้รับจัดสรร"),
        R("committed != nil && allocatedAmount != nil", "committed <= allocatedAmount", "ยอดก่อหนี้ผูกพันต้องไม่เกินวงเงินที่ได้รับจัดสรร"),
        R("progressPct != nil", "len(kpiResults ?? []) > 0 && all(kpiResults ?? [], {" + has("kpi") + ' && type(.target) in ["float", "int"] && type(.actual) in ["float", "int"]})',
          "ตัวชี้วัดทุกข้อต้องมีชื่อ ค่าเป้าหมาย และผลที่ได้เป็นตัวเลข"),
        R("progressPct != nil", "all(milestoneResults ?? [], {" + num("donePct") + " && (.donePct ?? 0) <= 100})", "ผลงานตามแผนงานหลักต้องเป็นตัวเลข 0-100"),
        R('projectStatus == "delayed" || projectStatus == "stopped"', 'trim(string(issues ?? "")) != "" && trim(string(remedy ?? "")) != ""',
          "โครงการล่าช้าหรือยุติ ต้องระบุปัญหาอุปสรรคและแนวทางแก้ไข"),
    ],
    "actions": [],
}


# The whole application: both micro apps under one address with a menu, a
# first page and rights for each role. Who may open it, and which roles of the
# organisation have the roles below, is chosen where it is installed.
def rule(role, create=False, see="", manage=False):
    return {k: v for k, v in {"role": role, "create": create, "see": see, "manage": manage}.items() if v}


def entry(key, th, en, kind, ref=None, roles=None, group=None):
    m = {"key": key, "label": {"th": th, "en": en}, "kind": kind}
    m.update({k: v for k, v in {"ref": ref, "roles": roles, "group": group}.items() if v})
    return m


DGA, AGENCY = ["dga-officer"], ["agency", "agency-head"]
FIGURES = {"th": "ผลการดำเนินงาน", "en": "Results"}
app = {"key": "dbis", "content": {
    "name": {"th": "D-BIS แผนงานบูรณาการรัฐบาลดิจิทัล", "en": "D-BIS Digital Budget Integration"},
    "description": "ยื่นคำของบประมาณ พิจารณา และติดตามผลโครงการ",
    "parts": [
        {"process": "dbis-budget-request", "prefix": "DBISREQ",
         "rules": [rule("agency", create=True, see="org"), rule("agency-head", see="org"), rule("dga-officer", see="all", manage=True)]},
        {"process": "dbis-monitoring", "prefix": "DBISMON",
         "rules": [rule("agency", see="org"), rule("agency-head", see="org"), rule("dga-officer", see="all", manage=True)]}],
    "roles": [{"key": "agency", "name": {"th": "เจ้าหน้าที่หน่วยงาน", "en": "Agency officer"}, "roles": ["agency"]},
              {"key": "agency-head", "name": {"th": "หัวหน้าส่วนราชการ", "en": "Head of agency"}, "roles": ["agency-head"]},
              {"key": "dga-officer", "name": {"th": "เจ้าหน้าที่ สพร.", "en": "DGA officer"}, "roles": ["dga-officer"]}],
    "menu": [
        entry("work", "งานของฉัน", "My work", "work"),
        entry("new", "ยื่นคำของบประมาณ", "New budget request", "new", "dbis-budget-request", ["agency"]),
        entry("mine", "คำขอและรายงานของหน่วยงาน", "Our requests and reports", "cases", roles=AGENCY),
        entry("all", "คำขอและรายงานทั้งหมด", "All requests and reports", "cases", roles=DGA),
        entry("agency-figures", "สรุปของหน่วยงาน", "Our figures", "dashboard", "dbis-agency", AGENCY, FIGURES),
        entry("figures", "ภาพรวมแผนงาน", "Programme overview", "dashboard", "dbis-executive", DGA, FIGURES)],
    "homes": [{"kind": "work"}],
    "notice": {"title": {"th": "ประกาศความเป็นส่วนตัว D-BIS", "en": "D-BIS privacy notice"}, "body": (
        "ร่างจากข้อความ PDPA ในแบบคำขอของ TOR: สพร. ต้องตรวจและเติมส่วนใน [ ] ก่อนใช้งานจริง\n\n"
        "ผู้ควบคุมข้อมูลส่วนบุคคล: สำนักงานพัฒนารัฐบาลดิจิทัล (องค์การมหาชน)\n"
        "ข้อมูลที่เก็บ: ชื่อ-นามสกุล ตำแหน่ง เบอร์โทรศัพท์มือถือ และอีเมล ของเจ้าของโครงการ ผู้ประสานงาน หัวหน้าส่วนราชการ และผู้มีอำนาจลงนาม\n"
        "ใช้เพื่อ: ติดต่อประสานงานที่เกี่ยวข้องกับกระบวนการจัดทำงบประมาณ\n"
        "เปิดเผยต่อ: หน่วยงาน และคณะทำงานที่เกี่ยวข้อง\n"
        "ระยะเวลาเก็บ: ไม่เกิน 5 ปี นับจากวันที่หน่วยงานยื่นเสนอโครงการแล้วเสร็จ จากนั้นลบหรือทำลาย\n"
        "ฐานทางกฎหมาย: [ระบุ]\n"
        "ติดต่อเจ้าหน้าที่คุ้มครองข้อมูลส่วนบุคคล: [ระบุ]")},
}}


def main():
    files = {
        "flows/dbis-budget-request.bpmn": bpmn("dbis_budget_request", "คำของบประมาณบูรณาการรัฐบาลดิจิทัล", req_nodes, req_flows),
        "flows/dbis-monitoring.bpmn": bpmn("dbis_monitoring", "ติดตามแผนงานบูรณาการรัฐบาลดิจิทัล", mon_nodes, mon_flows),
        "bindings/dbis-budget-request.json": json.dumps(bindings_req, ensure_ascii=False, indent=2),
        "bindings/dbis-monitoring.json": json.dumps(bindings_mon, ensure_ascii=False, indent=2),
        "models/dbis-budget-request.json": json.dumps(model_req, ensure_ascii=False, indent=2),
        "models/dbis-monitoring.json": json.dumps(model_mon, ensure_ascii=False, indent=2),
    }
    files["app.json"] = json.dumps(app, ensure_ascii=False, indent=2)
    for name in os.listdir(os.path.join(HERE, "dashboards")):  # edited by hand; the file name is the id
        with open(os.path.join(HERE, "dashboards", name), encoding="utf-8") as f:
            files["dashboards/" + name] = f.read()
    for k, spec in forms.items():
        name, fields = spec[0], spec[1]
        schema = {"fields": fields}
        if len(spec) > 2:
            schema["pages"] = spec[2]
        files[f"forms/{k}.json"] = json.dumps({"key": k, "name": name, "schema": schema}, ensure_ascii=False, indent=2)
    for k, s in screens.items():
        files[f"screens/{k}.json"] = json.dumps(dict(key=k, **s), ensure_ascii=False, indent=2)
    files["manifest.json"] = json.dumps({
        "name": "D-BIS (DGA Digital Budget Integration System)", "version": "1.2.0", "app": "app.json",
        "processes": [
            {"key": "dbis-budget-request", "name": "คำของบประมาณบูรณาการรัฐบาลดิจิทัล", "category": "budget", "numberPrefix": "DBISREQ",
             "bpmn": "flows/dbis-budget-request.bpmn", "bindings": "bindings/dbis-budget-request.json",
             "model": "models/dbis-budget-request.json"},
            {"key": "dbis-monitoring", "name": "ติดตามผลโครงการบูรณาการรัฐบาลดิจิทัล", "category": "budget", "numberPrefix": "DBISMON",
             "bpmn": "flows/dbis-monitoring.bpmn", "bindings": "bindings/dbis-monitoring.json",
             "model": "models/dbis-monitoring.json"}],
        "forms": ["forms/*.json"], "screens": ["screens/*.json"], "dashboards": ["dashboards/*.json"]}, ensure_ascii=False, indent=2)
    for d in ("forms", "screens"):  # a form taken out here leaves no file behind
        for old in os.listdir(os.path.join(HERE, d)) if os.path.isdir(os.path.join(HERE, d)) else []:
            if f"{d}/{old}" not in files:
                os.remove(os.path.join(HERE, d, old))
    for name, body in files.items():
        p = os.path.join(HERE, name)
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "w", encoding="utf-8") as f:
            f.write(body)
    out = os.path.join(HERE, "..", "dbis.cmpack")
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        for name in sorted(files):
            z.write(os.path.join(HERE, name), name)
    print("wrote", os.path.normpath(out))


if __name__ == "__main__":
    main()
