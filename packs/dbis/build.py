#!/usr/bin/env python3
"""Builds the D-BIS pack (Digital Budget Integration System, from the DGA TOR):

  dbis-budget-request  readiness self-assessment (annex E) -> budget request
                       e-Form, 7 parts + PDPA consent (annex D) -> review flow
                       of annex B (head of agency, DGA check, screening,
                       Project Charter, allocation, revision to the allocation)
  dbis-monitoring      progress and indicator report (annex C), opened from an
                       allocated request or on its own

    python3 build.py          # writes the pack files and ../dbis.cmpack
"""
import json, os, sys, zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "purchase-request"))
from build import bpmn, task  # same flow writer and layout as the sample pack


def F(key, label, type_, **kw):
    d = {"key": key, "label": label, "type": type_}
    d.update(kw)
    return d


def opts(*pairs):
    return [{"value": v, "label": l} for v, l in pairs]


YESNO = opts(("1", "มีความพร้อม (1 คะแนน)"), ("0", "ยังไม่พร้อม (0 คะแนน)"))
MINISTRIES = opts(
    ("des", "กระทรวงดิจิทัลเพื่อเศรษฐกิจและสังคม"), ("moi", "กระทรวงมหาดไทย"),
    ("mof", "กระทรวงการคลัง"), ("moph", "กระทรวงสาธารณสุข"), ("moe", "กระทรวงศึกษาธิการ"),
    ("mol", "กระทรวงแรงงาน"), ("moac", "กระทรวงเกษตรและสหกรณ์"), ("opm", "สำนักนายกรัฐมนตรี"),
    ("other", "หน่วยงานอื่น"))
STRATEGIES = opts(
    ("s1", "ยุทธศาสตร์ที่ 1: ยกระดับการเปลี่ยนผ่านดิจิทัลภาครัฐ"),
    ("s2", "ยุทธศาสตร์ที่ 2: พัฒนาบริการที่สะดวกเข้าถึงง่าย"),
    ("s3", "ยุทธศาสตร์ที่ 3: สร้างมูลค่าเพิ่มและอำนวยความสะดวกแก่ภาคธุรกิจ"),
    ("s4", "ยุทธศาสตร์ที่ 4: ส่งเสริมการมีส่วนร่วมของประชาชนและเปิดเผยข้อมูลภาครัฐ"))
PROJECT_TYPES = opts(("new", "โครงการใหม่"), ("cont_plan", "โครงการต่อเนื่องภายใต้แผนงานบูรณาการฯ"),
                     ("cont_agency", "โครงการต่อเนื่องจากการดำเนินงานของหน่วยงาน"))
YEARS = opts(*[(str(y), f"ปีงบประมาณ {y}") for y in range(2570, 2563, -1)])
MILLION = "ล้านบาท (ทศนิยม 4 ตำแหน่ง)"

# ---- the request flow (annex B)
Y, D = 100, 170
req_nodes = [
    {"id": "start", "type": "startEvent", "name": "หน่วยงานเริ่มยื่นคำขอ", "x": 0, "y": Y},
    task("assess", "ประเมินความพร้อมเบื้องต้น", D, Y, "agency", "dbis-readiness", "P3D"),
    {"id": "gw_ready", "type": "exclusiveGateway", "name": "ผ่านเกณฑ์ 5 คะแนน?", "x": 2*D, "y": Y, "attrs": {"default": "r_no"}},
    {"id": "not_ready", "type": "endEvent", "name": "ยังไม่พร้อม — กลับไปทบทวน", "x": 2*D, "y": Y + 200},
    task("proposal", "กรอกแบบฟอร์มคำของบประมาณ (e-Form)", 3*D, Y, "agency", "dbis-proposal", "P14D"),
    task("head_approve", "หัวหน้าส่วนราชการพิจารณาคำขอ", 4*D, Y, "agency-head", "dbis-head-approval", "P3D"),
    {"id": "gw_head", "type": "exclusiveGateway", "name": "อนุมัติส่งคำขอ?", "x": 5*D, "y": Y, "attrs": {"default": "h_back"}},
    task("dga_check", "สพร. ตรวจสอบความครบถ้วน", 6*D, Y, "dga-officer", "dbis-dga-check", "P5D"),
    {"id": "gw_check", "type": "exclusiveGateway", "name": "ครบถ้วน?", "x": 7*D, "y": Y, "attrs": {"default": "c_back"}},
    task("screening", "กลั่นกรองโครงการ (คณะทำงาน + สพร.)", 8*D, Y, "dga-officer", "dbis-screening", "P10D"),
    {"id": "gw_screen", "type": "exclusiveGateway", "name": "ผลกลั่นกรอง", "x": 9*D, "y": Y, "attrs": {"default": "s_cancel"}},
    {"id": "cancelled", "type": "endEvent", "name": "ยกเลิกคำขอ", "x": 9*D, "y": Y + 200},
    task("charter", "หน่วยงานจัดเตรียมเอกสาร Project Charter", 10*D, Y, "agency", "dbis-charter", "P7D"),
    task("allocation", "บันทึกผลพิจารณาจัดสรรงบประมาณ", 11*D, Y, "dga-officer", "dbis-allocation", "P30D"),
    {"id": "gw_alloc", "type": "exclusiveGateway", "name": "ได้รับจัดสรร?", "x": 12*D, "y": Y, "attrs": {"default": "a_no"}},
    {"id": "not_allocated", "type": "endEvent", "name": "ไม่ได้รับจัดสรร", "x": 12*D, "y": Y + 200},
    task("adjust", "ปรับแก้ไขข้อมูลตามวงเงินที่ได้รับ (Project Charter)", 13*D, Y, "agency", "dbis-adjust", "P7D"),
    task("head_confirm", "หัวหน้าส่วนราชการอนุมัติการปรับแก้ไข", 14*D, Y, "agency-head", "dbis-head-approval", "P3D"),
    task("final_check", "สพร. ตรวจสอบข้อมูลครั้งสุดท้าย", 15*D, Y, "dga-officer", "dbis-dga-check", "P5D"),
    {"id": "gw_final", "type": "exclusiveGateway", "name": "ถูกต้อง?", "x": 16*D, "y": Y, "attrs": {"default": "fc_back"}},
    {"id": "end", "type": "endEvent", "name": "ได้รับจัดสรร — เข้าสู่การติดตาม", "x": 17*D, "y": Y},
]
req_flows = [
    ("f1", "start", "assess"), ("f2", "assess", "gw_ready"),
    ("r_yes", "gw_ready", "proposal", "${readinessScore >= 5}"), ("r_no", "gw_ready", "not_ready"),
    ("f3", "proposal", "head_approve"), ("f4", "head_approve", "gw_head"),
    ("h_ok", "gw_head", "dga_check", "${headDecision == \"approve\"}"), ("h_back", "gw_head", "proposal"),
    ("f5", "dga_check", "gw_check"),
    ("c_ok", "gw_check", "screening", "${checkResult == \"complete\"}"), ("c_back", "gw_check", "proposal"),
    ("f6", "screening", "gw_screen"),
    ("s_pass", "gw_screen", "charter", "${screenResult == \"pass\"}"),
    ("s_rev", "gw_screen", "proposal", "${screenResult == \"revise\"}"), ("s_cancel", "gw_screen", "cancelled"),
    ("f7", "charter", "allocation"), ("f8", "allocation", "gw_alloc"),
    ("a_yes", "gw_alloc", "adjust", "${allocated == \"yes\"}"), ("a_no", "gw_alloc", "not_allocated"),
    ("f9", "adjust", "head_confirm"), ("f10", "head_confirm", "final_check"), ("f11", "final_check", "gw_final"),
    ("fc_ok", "gw_final", "end", "${checkResult == \"complete\"}"), ("fc_back", "gw_final", "adjust"),
]

# ---- the monitoring flow (annex C)
mon_nodes = [
    {"id": "start", "type": "startEvent", "name": "สพร. ติดตามรวบรวมผล", "x": 0, "y": Y},
    task("report", "รายงานผลโครงการ / ตัวชี้วัด", D, Y, "agency", "dbis-progress", "P15D"),
    task("verify", "พิจารณาตรวจสอบความถูกต้องครบถ้วน", 2*D, Y, "dga-officer", "dbis-progress-check", "P5D"),
    {"id": "gw_verify", "type": "exclusiveGateway", "name": "ผ่าน?", "x": 3*D, "y": Y, "attrs": {"default": "v_back"}},
    task("compile", "รวบรวมจัดทำรายงานเสนอ", 4*D, Y, "dga-officer", "dbis-compile", "P7D"),
    {"id": "end", "type": "endEvent", "name": "รายงานเสนอคณะกรรมการ", "x": 5*D, "y": Y},
]
mon_flows = [
    ("m1", "start", "report"), ("m2", "report", "verify"), ("m3", "verify", "gw_verify"),
    ("v_ok", "gw_verify", "compile", "${progressCheck == \"pass\"}"), ("v_back", "gw_verify", "report"),
    ("m4", "compile", "end"),
]

# ---- forms
P = lambda key, title: {"key": key, "title": title}
proposal_pages = [P("pdpa", "ความคุ้มครองข้อมูลส่วนบุคคล"), P("p1", "ส่วนที่ 1 ข้อมูลหน่วยงาน"),
                  P("p2", "ส่วนที่ 2 ความสอดคล้องกับยุทธศาสตร์"), P("p3", "ส่วนที่ 3 รายละเอียดโครงการ"),
                  P("p4", "ส่วนที่ 4 แผนการดำเนินการ"), P("p5", "ส่วนที่ 5 ผลผลิตและผลลัพธ์"),
                  P("p6", "ส่วนที่ 6 รายการค่าใช้จ่าย"), P("p7", "ส่วนที่ 7 หลักเกณฑ์สำคัญ")]


def contact(prefix, title, page):
    return [F(prefix + "Section", title, "section", page=page),
            F(prefix + "Name", "ชื่อ-สกุล", "text", required=True, page=page, width=6),
            F(prefix + "Position", "ตำแหน่ง", "text", required=True, page=page, width=6),
            F(prefix + "Mobile", "เบอร์โทรศัพท์มือถือ", "text", required=True, page=page, width=6,
              pattern="^0[0-9]{8,9}$", message="เบอร์มือถือไม่ถูกต้อง"),
            F(prefix + "Email", "อีเมล", "text", required=True, page=page, width=6,
              pattern="^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", message="อีเมลไม่ถูกต้อง")]


proposal_fields = [
    F("pdpaNotice", "สพร. เก็บชื่อ-นามสกุล ตำแหน่ง เบอร์โทรศัพท์ และอีเมล เพื่อการติดต่อประสานงานในการจัดทำงบประมาณ "
      "และเก็บรักษาไว้ไม่เกิน 5 ปี นับจากวันที่หน่วยงานยื่นเสนอโครงการแล้วเสร็จ", "section", page="pdpa"),
    F("pdpaConsent", "รับทราบเงื่อนไขการเก็บรวบรวม ใช้ และเปิดเผยข้อมูลส่วนบุคคล", "checkbox", required=True, page="pdpa"),
    # part 1
    F("agencyName", "ชื่อหน่วยงาน", "text", required=True, page="p1", width=6),
    F("ministry", "สังกัด/กระทรวง", "select", required=True, options=MINISTRIES, page="p1", width=6),
    F("projectName", "ชื่อโครงการที่เสนอของบประมาณ", "text", required=True, page="p1"),
    F("requestedAmount", "งบประมาณที่ขอรับจัดสรร (" + MILLION + ")", "number", required=True, min=0, page="p1", width=6,
      help="ต้องเท่ากับผลรวมของงบทั้ง 4 ประเภท"),
    F("opexAmount", "งบดำเนินงาน (ล้านบาท)", "number", min=0, page="p1", width=3),
    F("capexAmount", "งบลงทุน (ล้านบาท)", "number", min=0, page="p1", width=3),
    F("subsidyAmount", "งบอุดหนุน (ล้านบาท)", "number", min=0, page="p1", width=3),
    F("otherAmount", "งบรายจ่ายอื่น (ล้านบาท)", "number", min=0, page="p1", width=3),
    *contact("head", "หัวหน้าส่วนราชการ", "p1"),
    *contact("owner", "เจ้าของโครงการ", "p1"),
    *contact("coord", "ผู้ประสานงานโครงการ", "p1"),
    F("saraban", "สารบรรณกลางอิเล็กทรอนิกส์ของหน่วยงาน", "text", required=True, page="p1", width=6),
    F("province", "ที่ตั้งของสำนักงานใหญ่ (จังหวัด)", "text", required=True, page="p1", width=6),
    # part 2
    F("natStrategy", "ยุทธศาสตร์ชาติที่ 6: ด้านการปรับสมดุลและพัฒนาระบบการบริหารจัดการภาครัฐ · แผนแม่บทประเด็นที่ 20 · แผนฯ ฉบับที่ 13 หมุดหมายที่ 13", "section", page="p2"),
    F("strategies", "ความสอดคล้องกับยุทธศาสตร์แผนพัฒนารัฐบาลดิจิทัลฯ พ.ศ. 2566–2570 (เลือกได้มากกว่า 1)",
      "multiselect", required=True, options=STRATEGIES, page="p2"),
    F("cabinetResolution", "มติคณะรัฐมนตรี หรือข้อสั่งการนายกรัฐมนตรีที่เกี่ยวข้อง", "textarea", required=True, page="p2"),
    # part 3
    F("rationale", "หลักการและเหตุผล (ที่มาของโครงการ)", "textarea", required=True, page="p3"),
    F("objectives", "วัตถุประสงค์โครงการ", "table", required=True, page="p3",
      columns=[F("objective", "วัตถุประสงค์", "text")]),
    F("framework", "กรอบแนวคิด (Framework) โครงการ", "textarea", required=True, page="p3"),
    F("architecture", "รายละเอียดรูปแบบโครงสร้างระบบ (แนบภาพโครงสร้างระบบ)", "file", required=True, page="p3"),
    F("projectType", "ลักษณะโครงการที่ดำเนินการ", "radio", required=True, options=PROJECT_TYPES, page="p3"),
    F("startYear", "ปีงบประมาณที่เริ่มดำเนินการ", "select", options=YEARS, page="p3",
      visibleIf="projectType != \"new\""),
    F("benefits", "ประโยชน์ที่คาดว่าจะได้รับจากการดำเนินโครงการ", "textarea", required=True, page="p3"),
    F("kpis", "ตัวชี้วัด", "table", required=True, page="p3", columns=[
        F("kpi", "ตัวชี้วัด", "text"), F("detail", "รายละเอียดตัวชี้วัด", "text"), F("target", "เป้าหมาย (ร้อยละ)", "number")]),
    F("partners", "หน่วยงานร่วมบูรณาการ", "table", page="p3", columns=[
        F("partner", "หน่วยงานร่วมบูรณาการ", "text"), F("scope", "ขอบเขตความรับผิดชอบ", "text")]),
    F("partnersInformed", "หน่วยงานร่วมบูรณาการได้รับทราบโครงการนี้ในเบื้องต้นแล้วหรือไม่", "radio", required=True,
      options=opts(("yes", "รับทราบ"), ("no", "ไม่รับทราบ")), page="p3"),
    F("beneficiaries", "กลุ่มเป้าหมายที่ได้รับประโยชน์", "table", required=True, page="p3", columns=[
        F("group", "กลุ่มเป้าหมาย", "text"), F("detail", "รายละเอียด", "text"), F("count", "จำนวน", "number")]),
    # part 4
    F("delivery", "รูปแบบการดำเนินงาน", "radio", required=True, options=opts(("self", "ดำเนินการเอง"), ("procure", "จัดซื้อจัดจ้าง")), page="p4"),
    F("startDate", "วันที่เริ่มดำเนินการ", "date", required=True, page="p4", width=4),
    F("endDate", "วันที่สิ้นสุดโครงการ", "date", required=True, page="p4", width=4),
    F("goLiveDate", "วันที่เริ่มให้บริการ / ใช้งาน", "date", page="p4", width=4),
    F("actionPlan", "แผนการดำเนินโครงการ (ร้อยละรายไตรมาส)", "table", page="p4", columns=[
        F("activity", "ขั้นตอน / กิจกรรม", "text"),
        F("q1", "ไตรมาส 1 (%)", "number"), F("q2", "ไตรมาส 2 (%)", "number"),
        F("q3", "ไตรมาส 3 (%)", "number"), F("q4", "ไตรมาส 4 (%)", "number"),
        F("b1", "งบ ไตรมาส 1 (%)", "number"), F("b2", "งบ ไตรมาส 2 (%)", "number"),
        F("b3", "งบ ไตรมาส 3 (%)", "number"), F("b4", "งบ ไตรมาส 4 (%)", "number")]),
    # part 5
    F("outputDetail", "รายละเอียดของผลผลิต (Project Output)", "textarea", required=True, page="p5"),
    F("outcome", "ผลลัพธ์ของโครงการ (Project Outcome)", "textarea", required=True, page="p5"),
    F("directBenefit", "ผลประโยชน์ทางตรงในรูปตัวเงิน (ล้านบาท)", "number", min=0, page="p5", width=6),
    F("savings", "ผลประโยชน์ด้านการประหยัด (ล้านบาท)", "number", min=0, page="p5", width=6),
    F("indirectBenefit", "ผลประโยชน์ทางอ้อม", "textarea", page="p5"),
    F("risks", "ความเสี่ยงที่จะทำให้โครงการล่าช้า", "textarea", page="p5"),
    F("riskPlan", "แนวทางการบริหารความเสี่ยง", "textarea", page="p5"),
    F("impactIfNot", "ความเสียหายหรือผลกระทบหากไม่ดำเนินโครงการนี้", "textarea", page="p5"),
    # part 6
    F("costItems", "รายละเอียดจำแนกตามหมวดงบประมาณ", "table", required=True, page="p6", columns=[
        F("category", "หมวดงบ", "select", options=opts(("opex", "งบดำเนินงาน"), ("capex", "งบลงทุน"),
                                                         ("subsidy", "งบเงินอุดหนุน"), ("other", "งบรายจ่ายอื่น"))),
        F("item", "รายการ", "text"), F("amount", "จำนวนเงิน (ล้านบาท)", "number")]),
    F("cloudItems", "สรุปรายการ งบประมาณ และรูปแบบการใช้บริการคลาวด์ ภายใต้โครงการ GDCC", "table", page="p6", columns=[
        F("service", "รายละเอียด", "select", options=opts(("iaas", "IaaS"), ("paas", "PaaS"), ("saas", "SaaS"))),
        F("detail", "รายการ", "text"), F("qty", "จำนวน", "number"), F("unit", "หน่วยนับ", "text"),
        F("days", "ระยะเวลา (วัน)", "number"), F("unitPrice", "ราคาต่อหน่วย (บาท)", "money"),
        F("source", "ที่มาของราคากลาง", "text")]),
    # part 7
    F("integration", "รูปแบบการบูรณาการโครงการ", "select", required=True, page="p7", options=opts(
        ("data", "บูรณาการข้อมูล"), ("process", "บูรณาการกระบวนงาน"), ("infra", "บูรณาการโครงสร้างพื้นฐาน"))),
    F("nationalPlan", "โครงการได้รับการบรรจุในแผนงานระดับชาติ ประจำปี พ.ศ. 2570 หรือไม่", "multiselect", page="p7", options=opts(
        ("nesdc", "โครงการสำคัญตามยุทธศาสตร์ชาติ (สศช.)"), ("dgplan", "แผนพัฒนารัฐบาลดิจิทัลฯ 2566–2570"), ("other", "แผนอื่นๆ"))),
    F("otherSource", "ได้ยื่นข้อเสนอโครงการนี้ในแหล่งงบประมาณอื่นหรือไม่", "radio", required=True, page="p7",
      options=opts(("no", "ไม่ใช่"), ("yes", "ใช่"))),
    F("otherSourceDetail", "โปรดระบุแหล่งงบประมาณอื่น", "text", page="p7", visibleIf="otherSource == \"yes\""),
    F("valueAssessed", "เคยประเมินความคุ้มค่าโครงการหรือไม่", "radio", required=True, page="p7",
      options=opts(("no", "ไม่มี"), ("yes", "มี"))),
    F("documents", "เอกสารยื่นเพิ่มเติม (TOR, ใบเสนอราคา, การประเมินความคุ้มค่า)", "file", page="p7"),
]

forms = {
    "dbis-readiness": ("แบบประเมินความพร้อมเบื้องต้น (Readiness Self-Assessment)", [
        F("intro", "ตอบทุกข้อ: ได้คะแนนรวม 5–7 ผ่านเกณฑ์ และเข้าสู่การยื่นคำขอได้; 0–4 ยังไม่ผ่าน", "section"),
        F("projectName", "ชื่อโครงการ", "text", required=True),
        F("agencyName", "ชื่อหน่วยงาน", "text", required=True, width=6),
        F("ministry", "สังกัด/กระทรวง", "select", required=True, options=MINISTRIES, width=6),
        F("fiscalYear", "ปีงบประมาณ", "select", required=True, options=YEARS[:2], width=6),
        F("q1", "1. โครงการสอดคล้องกับแผนพัฒนารัฐบาลดิจิทัลฯ พ.ศ. 2566-2570 และยุทธศาสตร์ชาติ", "radio", required=True, options=YESNO),
        F("q2", "2. โครงการมีการบูรณาการข้อมูลหรือกระบวนงานร่วมกับหน่วยงานภาครัฐอื่น", "radio", required=True, options=YESNO),
        F("q3", "3. ออกแบบสอดคล้องกับนโยบาย Cloud First หรือพิจารณาใช้บริการ GDCC", "radio", required=True, options=YESNO),
        F("q4", "4. เตรียมความพร้อมด้านการเปิดเผยข้อมูล (Open Data) หรือการเชื่อมโยงข้อมูล (API)", "radio", required=True, options=YESNO),
        F("q5", "5. มีมาตรการรองรับ PDPA และมาตรฐานความมั่นคงปลอดภัยไซเบอร์", "radio", required=True, options=YESNO),
        F("q6", "6. กำหนดผลผลิต ผลลัพธ์ ตัวชี้วัด และการประเมินความคุ้มค่าอย่างเป็นรูปธรรม", "radio", required=True, options=YESNO),
        F("q7", "7. หน่วยงานมีบุคลากรรับผิดชอบโครงการ และมีร่าง TOR", "radio", required=True, options=YESNO)]),
    "dbis-proposal": ("แบบฟอร์มการยื่นข้อเสนอโครงการ (คำของบประมาณ)", proposal_fields, proposal_pages),
    "dbis-head-approval": ("ความเห็นหัวหน้าส่วนราชการ", [
        F("headDecision", "ผลการพิจารณา", "radio", required=True,
          options=opts(("approve", "อนุมัติให้ยื่น/ยืนยันข้อมูล"), ("revise", "ส่งกลับให้ปรับแก้"))),
        F("headComment", "ความเห็น", "textarea")]),
    "dbis-dga-check": ("ผลการตรวจสอบข้อมูลโดย สพร.", [
        F("checkResult", "ผลการตรวจสอบ", "radio", required=True,
          options=opts(("complete", "ครบถ้วน ถูกต้อง"), ("incomplete", "ไม่ครบถ้วน ส่งกลับปรับแก้ (Rev.)"))),
        F("checkNote", "สิ่งที่ต้องแก้ไข / หมายเหตุ", "textarea", visibleIf="checkResult == \"incomplete\"")]),
    "dbis-screening": ("ผลการกลั่นกรองโครงการ", [
        F("screenResult", "ผลกลั่นกรอง", "radio", required=True, options=opts(
            ("pass", "ผ่านการกลั่นกรอง"), ("revise", "ปรับแก้แล้วยื่นใหม่"), ("cancel", "ไม่ผ่าน — ยกเลิกคำขอ"))),
        F("screenScore", "คะแนนกลั่นกรอง (0-100)", "number", min=0, max=100),
        F("screenNote", "ความเห็นคณะทำงาน", "textarea", required=True)]),
    "dbis-charter": ("เอกสาร Project Charter", [
        F("charterFile", "ไฟล์ Project Charter", "file", required=True),
        F("charterSummary", "สรุปสาระสำคัญ", "textarea", required=True)]),
    "dbis-allocation": ("ผลการพิจารณาจัดสรรงบประมาณ", [
        F("allocated", "ผลการพิจารณา", "radio", required=True, options=opts(("yes", "ได้รับจัดสรร"), ("no", "ไม่ได้รับจัดสรร"))),
        F("allocatedAmount", "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "number", min=0, visibleIf="allocated == \"yes\""),
        F("allocationNote", "มติ / หมายเหตุ", "textarea")]),
    "dbis-adjust": ("ปรับแก้ไขข้อมูลตามวงเงินที่ได้รับจัดสรร", [
        F("allocatedAmount", "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "number", readOnly=True),
        F("adjustedCostItems", "รายการค่าใช้จ่ายที่ปรับแล้ว", "table", required=True, columns=[
            F("item", "รายการ", "text"), F("amount", "จำนวนเงิน (ล้านบาท)", "number")]),
        F("adjustedCharter", "Project Charter ฉบับปรับแก้", "file", required=True),
        F("adjustNote", "สรุปการปรับแก้", "textarea")]),
    "dbis-progress": ("แบบฟอร์มการติดตามรายงานผลโครงการ", [
        F("projectName", "ชื่อโครงการ", "text", required=True),
        F("ministry", "สังกัด/กระทรวง", "select", required=True, options=MINISTRIES, width=6),
        F("quarter", "ไตรมาสที่รายงาน", "select", required=True, width=6,
          options=opts(("q1", "ไตรมาส 1"), ("q2", "ไตรมาส 2"), ("q3", "ไตรมาส 3"), ("q4", "ไตรมาส 4"))),
        F("allocatedAmount", "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "number", required=True, min=0, width=4),
        F("disbursed", "ผลการเบิกจ่ายสะสม (ล้านบาท)", "number", required=True, min=0, width=4),
        F("progressPct", "ความก้าวหน้าโครงการ (ร้อยละ)", "number", required=True, min=0, max=100, width=4),
        F("kpiResults", "ผลตัวชี้วัด", "table", required=True, columns=[
            F("kpi", "ตัวชี้วัด", "text"), F("target", "เป้าหมาย", "number"), F("actual", "ผลที่ได้", "number")]),
        F("projectStatus", "สถานะโครงการ", "radio", required=True, options=opts(
            ("on_track", "เป็นไปตามแผน"), ("delayed", "ล่าช้ากว่าแผน"), ("done", "แล้วเสร็จ"), ("stopped", "ยุติโครงการ"))),
        F("issues", "ปัญหาอุปสรรค", "textarea"),
        F("evidence", "เอกสารหลักฐาน", "file")]),
    "dbis-progress-check": ("ผลการตรวจสอบรายงาน", [
        F("progressCheck", "ผลการตรวจสอบ", "radio", required=True,
          options=opts(("pass", "ถูกต้องครบถ้วน"), ("revise", "ไม่ผ่าน ส่งกลับปรับแก้"))),
        F("progressNote", "หมายเหตุ", "textarea")]),
    "dbis-compile": ("รวบรวมจัดทำรายงานเสนอ", [
        F("reportFile", "รายงานสรุปผล", "file"),
        F("reportNote", "สรุปสำหรับผู้บริหาร (Executive Summary)", "textarea", required=True)]),
    "dbis-open-monitoring": ("เปิดรายงานติดตามผล", [
        F("title", "ชื่อรายงาน", "text", required=True, default="รายงานติดตามผล ไตรมาส 1")]),
}

screens = {
    "dbis-task": {"name": "หน้างาน D-BIS", "kind": "task", "layout": {"rows": [
        {"cols": [{"width": 8, "widget": "form"}, {"width": 4, "widget": "caseInfo"}]},
        {"cols": [{"width": 6, "widget": "attachments"}, {"width": 6, "widget": "history"}]}]}},
    "dbis-review": {"name": "หน้าพิจารณาคำขอ", "kind": "task", "roles": ["dga-officer", "agency-head"], "layout": {"rows": [
        {"cols": [{"width": 12, "widget": "caseInfo"}]},
        {"cols": [{"width": 7, "widget": "form"}, {"width": 5, "widget": "history"}]},
        {"cols": [{"width": 12, "widget": "attachments"}]}]}},
    "dbis-overview": {"name": "ภาพรวมคำขอ", "kind": "case", "layout": {"rows": [
        {"cols": [{"width": 12, "widget": "caseInfo"}]},
        {"cols": [{"width": 12, "widget": "flow"}]},
        {"cols": [{"width": 6, "widget": "subCases"}, {"width": 6, "widget": "history"}]}]}},
}

review_bind = lambda n, f: {"nodeId": n, "ui": "form", "formKey": f, "screenKey": "dbis-review"}
bindings_req = [review_bind("head_approve", "dbis-head-approval"), review_bind("dga_check", "dbis-dga-check"),
                review_bind("screening", "dbis-screening"), review_bind("allocation", "dbis-allocation"),
                review_bind("head_confirm", "dbis-head-approval"), review_bind("final_check", "dbis-dga-check")]
bindings_mon = [review_bind("verify", "dbis-progress-check"), review_bind("compile", "dbis-compile")]

SCORE = " + ".join(f"(q{i} == \"1\" ? 1 : 0)" for i in range(1, 8))
model_req = {
    "stages": [
        {"key": "readiness", "name": "ประเมินความพร้อม", "kind": "primary", "steps": ["assess", "gw_ready"]},
        {"key": "proposal", "name": "ยื่นคำของบประมาณ", "kind": "primary", "sla": "P21D",
         "steps": ["proposal", "head_approve", "gw_head"]},
        {"key": "review", "name": "ตรวจสอบและกลั่นกรอง", "kind": "primary", "sla": "P20D",
         "steps": ["dga_check", "gw_check", "screening", "gw_screen", "charter"]},
        {"key": "allocation", "name": "พิจารณาจัดสรร", "kind": "primary", "steps": ["allocation", "gw_alloc"]},
        {"key": "finalize", "name": "ปรับแก้ตามวงเงิน", "kind": "primary",
         "steps": ["adjust", "head_confirm", "final_check", "gw_final"]},
        {"key": "closed", "name": "ปิดคำขอ", "kind": "resolution",
         "steps": ["end", "not_ready", "cancelled", "not_allocated"]},
    ],
    "data": [
        {"key": "projectName", "label": "ชื่อโครงการ", "type": "text", "required": True, "summary": True, "searchable": True},
        {"key": "agencyName", "label": "หน่วยงาน", "type": "text", "summary": True, "searchable": True},
        {"key": "ministry", "label": "กระทรวง", "type": "enum", "options": MINISTRIES, "summary": True, "searchable": True},
        {"key": "fiscalYear", "label": "ปีงบประมาณ", "type": "enum", "options": YEARS},
        {"key": "readinessScore", "label": "คะแนนความพร้อม (เต็ม 7)", "type": "number", "calc": SCORE, "summary": True},
        {"key": "requestedAmount", "label": "งบประมาณที่ขอ (ล้านบาท)", "type": "number", "summary": True},
        {"key": "allocatedAmount", "label": "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "type": "number", "summary": True},
        {"key": "projectType", "label": "ลักษณะโครงการ", "type": "enum", "options": PROJECT_TYPES},
        {"key": "strategies", "label": "ยุทธศาสตร์", "type": "list"},
        {"key": "screenScore", "label": "คะแนนกลั่นกรอง", "type": "number"},
    ],
    "rules": [
        {"when": "requestedAmount != nil && (opexAmount != nil || capexAmount != nil || subsidyAmount != nil || otherAmount != nil)",
         "check": "abs(requestedAmount - ((opexAmount ?? 0) + (capexAmount ?? 0) + (subsidyAmount ?? 0) + (otherAmount ?? 0))) < 0.0001",
         "message": "งบประมาณที่ขอรับจัดสรรต้องเท่ากับผลรวมของงบดำเนินงาน งบลงทุน งบอุดหนุน และงบรายจ่ายอื่น"},
        {"when": "startDate != nil && endDate != nil", "check": "endDate >= startDate",
         "message": "วันที่สิ้นสุดโครงการต้องไม่ก่อนวันที่เริ่มดำเนินการ"},
        {"when": "allocatedAmount != nil && requestedAmount != nil", "check": "allocatedAmount <= requestedAmount",
         "message": "วงเงินที่ได้รับจัดสรรต้องไม่เกินงบประมาณที่ขอ"},
    ],
    "actions": [
        {"key": "monitor", "label": "เปิดรายงานติดตามผล", "kind": "child", "target": "dbis-monitoring",
         "formKey": "dbis-open-monitoring", "stages": ["finalize"],
         "pass": ["projectName", "agencyName", "ministry", "fiscalYear", "allocatedAmount"]},
    ],
}
model_mon = {
    "stages": [
        {"key": "report", "name": "รายงานผล", "kind": "primary", "sla": "P15D", "steps": ["report"]},
        {"key": "verify", "name": "ตรวจสอบ", "kind": "primary", "steps": ["verify", "gw_verify"]},
        {"key": "compile", "name": "จัดทำรายงานเสนอ", "kind": "primary", "steps": ["compile"]},
        {"key": "closed", "name": "ปิด", "kind": "resolution", "steps": ["end"]},
    ],
    "data": [
        {"key": "projectName", "label": "ชื่อโครงการ", "type": "text", "required": True, "summary": True, "searchable": True},
        {"key": "ministry", "label": "กระทรวง", "type": "enum", "options": MINISTRIES, "summary": True},
        {"key": "quarter", "label": "ไตรมาส", "type": "enum", "summary": True,
         "options": opts(("q1", "ไตรมาส 1"), ("q2", "ไตรมาส 2"), ("q3", "ไตรมาส 3"), ("q4", "ไตรมาส 4"))},
        {"key": "allocatedAmount", "label": "วงเงินที่ได้รับจัดสรร (ล้านบาท)", "type": "number", "summary": True},
        {"key": "disbursed", "label": "เบิกจ่ายสะสม (ล้านบาท)", "type": "number", "summary": True},
        {"key": "disbursedPct", "label": "ร้อยละการเบิกจ่าย", "type": "number",
         "calc": "allocatedAmount != nil && allocatedAmount > 0 && disbursed != nil ? disbursed * 100 / allocatedAmount : nil"},
        {"key": "progressPct", "label": "ความก้าวหน้า (ร้อยละ)", "type": "number", "summary": True},
        {"key": "projectStatus", "label": "สถานะโครงการ", "type": "enum", "summary": True, "options": opts(
            ("on_track", "เป็นไปตามแผน"), ("delayed", "ล่าช้ากว่าแผน"), ("done", "แล้วเสร็จ"), ("stopped", "ยุติโครงการ"))},
    ],
    "rules": [
        {"when": "disbursed != nil && allocatedAmount != nil", "check": "disbursed <= allocatedAmount",
         "message": "ผลการเบิกจ่ายต้องไม่เกินวงเงินที่ได้รับจัดสรร"},
    ],
    "actions": [],
}


def main():
    files = {
        "flows/dbis-budget-request.bpmn": bpmn("dbis_budget_request", "คำของบประมาณบูรณาการรัฐบาลดิจิทัล", req_nodes, req_flows),
        "flows/dbis-monitoring.bpmn": bpmn("dbis_monitoring", "ติดตามแผนงานบูรณาการรัฐบาลดิจิทัล", mon_nodes, mon_flows),
        "bindings/dbis-budget-request.json": json.dumps(bindings_req, ensure_ascii=False, indent=2),
        "bindings/dbis-monitoring.json": json.dumps(bindings_mon, ensure_ascii=False, indent=2),
        "models/dbis-budget-request.json": json.dumps(model_req, ensure_ascii=False, indent=2),
        "models/dbis-monitoring.json": json.dumps(model_mon, ensure_ascii=False, indent=2),
    }
    for k, spec in forms.items():
        name, fields = spec[0], spec[1]
        schema = {"fields": fields}
        if len(spec) > 2:
            schema["pages"] = spec[2]
        files[f"forms/{k}.json"] = json.dumps({"key": k, "name": name, "schema": schema}, ensure_ascii=False, indent=2)
    for k, s in screens.items():
        files[f"screens/{k}.json"] = json.dumps(dict(key=k, **s), ensure_ascii=False, indent=2)
    files["manifest.json"] = json.dumps({
        "name": "D-BIS (DGA Digital Budget Integration System)", "version": "1.0.0",
        "processes": [
            {"key": "dbis-budget-request", "name": "คำของบประมาณบูรณาการรัฐบาลดิจิทัล", "category": "budget",
             "bpmn": "flows/dbis-budget-request.bpmn", "bindings": "bindings/dbis-budget-request.json",
             "model": "models/dbis-budget-request.json"},
            {"key": "dbis-monitoring", "name": "ติดตามผลโครงการบูรณาการรัฐบาลดิจิทัล", "category": "budget",
             "bpmn": "flows/dbis-monitoring.bpmn", "bindings": "bindings/dbis-monitoring.json",
             "model": "models/dbis-monitoring.json"}],
        "forms": ["forms/*.json"], "screens": ["screens/*.json"]}, ensure_ascii=False, indent=2)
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
