"""Faults and planned maintenance of services."""

DUTY, TEAM, HEAD = "monitor-duty", "monitor-team", "monitor-head"
INC, MNT = "monitor-incident", "monitor-maintenance"

EFFECT = [("all", "ทั้งหน่วยงานหรือประชาชนผู้ใช้บริการ"), ("unit", "ทั้งกองหรือสำนัก"), ("few", "บางคน"), ("one", "คนเดียว")]
USABLE = [("stopped", "ใช้งานไม่ได้เลย"), ("partly", "ใช้ได้บางส่วน หรือช้ามาก"), ("works", "ยังใช้งานได้ แต่ผิดปกติ")]
URGENCY = [("critical", "วิกฤต แก้ภายใน 4 ชั่วโมง"), ("high", "ด่วน แก้ภายใน 1 วัน"), ("normal", "ปกติ แก้ภายใน 3 วัน")]


def make(b):
    T, F, text, area, date, number, choice, pick, file = b.T, b.F, b.text, b.area, b.date, b.number, b.choice, b.pick, b.file
    section, when, stage, step, rule, eq, cond, ms, menu, row, block, page = (
        b.section, b.when, b.stage, b.step, b.rule, b.eq, b.cond, b.m, b.menu, b.row, b.block, b.page)
    M = b.Module(
        "monitor", 10,
        T("แจ้งเหตุขัดข้องและแผนบำรุงรักษา", "Faults and planned maintenance"),
        T("เจ้าหน้าที่แจ้งเมื่อระบบหรือบริการมีปัญหา เจ้าหน้าที่เวรคัดแยกความเร่งด่วน ทีมงานแก้ไข แล้วผู้แจ้งตรวจผลก่อนปิดเรื่อง และใช้วางแผน อนุมัติ และประกาศการปิดปรับปรุงระบบ",
          "Staff report trouble with a system or service, the officer on duty decides how urgent it is, the team solves it and the reporter checks before it is closed. Planned maintenance is approved and announced here too."),
        T("แพลตฟอร์มเฝ้าดูตัวเองอยู่แล้ว ได้แก่ สถานะระบบ บันทึกการทำงาน การแจ้งเตือน และขั้นตอนอัตโนมัติที่ติดขัด ในเมนูผู้ดูแลระบบ โมดูลนี้ไม่ได้ทำซ้ำ แต่เป็นงานของคนเมื่อบริการใดบริการหนึ่งของหน่วยงานมีปัญหา",
          "The platform already watches itself: the state of the system, logs, alerts and automatic steps that got stuck are in the administrator's menu. This module does not repeat them. It is the work people do when any service of the organisation is in trouble."),
        T("การแจ้งเตือนจากเครื่องมือเฝ้าระวังไม่เปิดเรื่องให้เอง คนต้องแจ้ง หรือเชื่อมต่อผ่าน API เวลาแก้ไขตามความเร่งด่วนนับตามปฏิทินการทำงานที่หน่วยงานตั้งไว้ และแก้ได้ที่ขั้นตอนแก้ไขแต่ละระดับ",
          "Alerts of monitoring tools do not open a case by themselves: a person reports it, or another system does through the API. The time to solve follows the calendar of the organisation and is changed on the step of each level of urgency."))

    M.list("monitor_services", "ระบบและบริการที่ดูแล", "ตัวอย่างตั้งต้น ให้แก้เป็นชื่อระบบและบริการของหน่วยงาน", [
        ("web", "เว็บไซต์หน่วยงาน", {"owner": "งานประชาสัมพันธ์และเว็บไซต์"}),
        ("mail", "อีเมล", {"owner": "งานโครงสร้างพื้นฐาน"}),
        ("network", "เครือข่ายและอินเทอร์เน็ต", {"owner": "งานโครงสร้างพื้นฐาน"}),
        ("edoc", "ระบบสารบรรณอิเล็กทรอนิกส์", {"owner": "งานระบบสารสนเทศ"}),
        ("hr", "ระบบบุคลากร", {"owner": "งานระบบสารสนเทศ"}),
        ("finance", "ระบบการเงินและพัสดุ", {"owner": "งานระบบสารสนเทศ"}),
        ("eservice", "บริการออนไลน์สำหรับประชาชน", {"owner": "งานระบบสารสนเทศ"}),
        ("device", "คอมพิวเตอร์และอุปกรณ์", {"owner": "งานบริการผู้ใช้"}),
    ], columns=[{"key": "owner", "name": "หน่วยงานที่ดูแล", "type": "text"}])
    M.list("monitor_causes", "สาเหตุของเหตุขัดข้อง", "ใช้ตอนบันทึกผลการแก้ไข และในรายงาน", [
        ("hardware", "อุปกรณ์ชำรุดหรือหมดอายุ"), ("software", "โปรแกรมทำงานผิดพลาด"), ("change", "เกิดหลังการปรับปรุงระบบ"),
        ("network", "เครือข่ายหรือไฟฟ้า"), ("capacity", "ระบบรับผู้ใช้หรือข้อมูลไม่พอ"), ("security", "ภัยคุกคามทางไซเบอร์"),
        ("supplier", "ผู้ให้บริการภายนอก"), ("use", "ความเข้าใจในการใช้งาน"), ("unknown", "ยังไม่ทราบสาเหตุ"),
    ])

    M.form("monitor-report", "แจ้งเหตุขัดข้อง", [
        section("s_what", "เกิดอะไรขึ้น"),
        text("incident_title", "เรื่องที่แจ้ง", True, minLen=5, maxLen=150, help="สรุปสั้น ๆ เช่น เข้าระบบสารบรรณไม่ได้"),
        pick("service", "ระบบหรือบริการที่มีปัญหา", "monitor_services", fill={"owner": "service_owner"}, width=6),
        text("service_owner", "หน่วยงานที่ดูแล", readOnly=True, width=6),
        area("detail", "รายละเอียด", True, minLen=10, help="ทำอะไรอยู่ เห็นข้อความใดบนหน้าจอ ลองแก้ไขอย่างไรแล้วบ้าง"),
        date("found_date", "วันที่พบ", True, default="today", notAfter="today"),
        text("found_time", "เวลาที่พบ (ชั่วโมง:นาที)", width=6, pattern="^([01][0-9]|2[0-3]):[0-5][0-9]$", message="กรอกเวลาแบบ 24 ชั่วโมง เช่น 09:30"),
        section("s_effect", "ผลกระทบ"),
        choice("effect", "ใครได้รับผลกระทบ", EFFECT),
        choice("usable", "ยังใช้งานได้หรือไม่", USABLE),
        section("s_more", "หลักฐานและการติดต่อกลับ"),
        file("evidence", "ภาพหน้าจอหรือไฟล์ประกอบ", help="ปิดบังรหัสผ่านและข้อมูลส่วนบุคคลของผู้อื่นก่อนแนบ"),
        text("reporter_phone", "เบอร์โทรที่ติดต่อได้", True, first="person.phone", width=6, pattern="^[0-9+() -]{4,20}$", message="กรอกเป็นตัวเลข เช่น 02 123 4567 หรือเบอร์ภายใน 4 หลัก"),
    ])
    M.form("monitor-triage", "คัดแยกเหตุขัดข้อง", [
        F("suggested_urgency", "ความเร่งด่วนที่ระบบเสนอ", "display", help="คิดจากผู้ได้รับผลกระทบและการใช้งานที่เหลืออยู่ แก้สูตรได้ที่ข้อมูลของประเภทเรื่อง"),
        choice("urgency", "ความเร่งด่วน", URGENCY, False, help="เลือกเมื่อรับเรื่อง เวลาแก้ไขเริ่มนับทันที"),
        area("triage_note", "คำแนะนำถึงทีมแก้ไข"),
        area("refuse_reason", "เหตุผลที่ไม่รับ", help="กรอกเมื่อไม่รับเป็นเหตุขัดข้อง ผู้แจ้งจะเห็นข้อความนี้"),
    ])
    M.form("monitor-fix", "บันทึกผลการแก้ไข", [
        pick("cause", "สาเหตุ", "monitor_causes", width=6),
        choice("fix_kind", "ผลการแก้ไข", [("fixed", "แก้ไขแล้ว ใช้งานได้ตามปกติ"), ("workaround", "มีวิธีใช้งานชั่วคราว ต้องแก้ถาวรภายหลัง")]),
        area("fix_detail", "แก้ไขอย่างไร", True, minLen=10),
        number("down_minutes", "ใช้งานไม่ได้รวมกี่นาที", True, min=0, max=100000, help="ใส่ 0 หากบริการไม่ได้หยุด"),
        when(area("permanent_plan", "แผนแก้ไขถาวร", True), "fix_kind", "workaround"),
        file("fix_file", "เอกสารหรือภาพประกอบ"),
    ])
    M.form("monitor-check", "ผู้แจ้งตรวจผล", [
        F("fix_detail", "แก้ไขอย่างไร", "display"),
        area("still_wrong", "ยังมีปัญหาอะไร", help="กรอกเมื่อยังใช้งานไม่ได้ ทีมจะรับเรื่องไปแก้ไขต่อ"),
        choice("satisfaction", "ความพอใจต่อการแก้ไข", [("good", "พอใจ"), ("fair", "พอใช้"), ("poor", "ควรปรับปรุง")], req=False),
    ])
    M.form("monitor-urgency", "เปลี่ยนความเร่งด่วน", [
        choice("urgency", "ความเร่งด่วน", URGENCY, help="ทีมจะได้งานใหม่ และเวลาแก้ไขเริ่มนับใหม่"),
        area("urgency_reason", "เหตุผลที่เปลี่ยน", True),
    ])

    fix = []
    for key, name, sla in (("fix-critical", "แก้ไขเหตุวิกฤต", "PT4H"), ("fix-high", "แก้ไขเหตุด่วน", "P1D"), ("fix-normal", "แก้ไขเหตุปกติ", "P3D")):
        fix.append(step(key, name, role=TEAM, form="monitor-fix", sla=sla, when=f'urgency == "{key[4:]}"', sendBack="triage"))
    M.case_type(
        INC, "แจ้งเหตุขัดข้อง", "INC",
        [
            stage("report", "แจ้งเหตุ", step("report", "แจ้งเหตุขัดข้อง", form="monitor-report", doer="requester"), color="1"),
            stage("sort", "คัดแยก",
                  step("triage", "รับเรื่องและกำหนดความเร่งด่วน", "approval", DUTY, "monitor-triage", sla="PT1H", decisionField="accepted",
                       sendBack="report", onReject="not-taken"), color="2"),
            stage("fix", "แก้ไข", *fix, color="3"),
            stage("confirm", "ผู้แจ้งตรวจผล",
                  step("check", "ตรวจว่าใช้งานได้แล้ว", "approval", form="monitor-check", doer="requester", sla="P2D", decisionField="solved", onReject="fix"), color="4"),
            stage("not-taken", "ไม่รับเป็นเหตุขัดข้อง", kind="alternate"),
            stage("closed", "ปิดเรื่อง", kind="resolution", color="5"),
        ],
        extras={
            "triage": {"goal": "PT30M", "escalate": [
                {"at": "goal", "do": "notify", "target": "role:" + DUTY},
                {"at": "deadline", "do": "notify", "target": "role:" + HEAD}]},
            "fix-critical": {"goal": "PT2H", "urgency": 80, "escalate": [
                {"at": "goal", "do": "notify", "target": "role:" + DUTY},
                {"at": "deadline", "do": "notify", "target": "role:" + HEAD},
                {"at": "deadline", "do": "notify", "target": "role:" + HEAD, "wait": "PT1H", "every": "PT1H", "times": 4}]},
            "fix-high": {"goal": "PT6H", "urgency": 40, "escalate": [
                {"at": "goal", "do": "notify", "target": "assignee"},
                {"at": "deadline", "do": "urgency", "amount": 30},
                {"at": "deadline", "do": "notify", "target": "role:" + HEAD}]},
            "fix-normal": {"goal": "P2D", "escalate": [
                {"at": "goal", "do": "notify", "target": "assignee"},
                {"at": "deadline", "do": "urgency", "amount": 20},
                {"at": "deadline", "do": "notify", "target": "role:" + DUTY}]},
            "check": {"escalate": [
                {"at": "deadline", "do": "notify", "target": "requester"},
                {"at": "deadline", "do": "reassign", "target": "role:" + DUTY, "wait": "P3D", "times": 1}]},
        },
        office={"incident_title": {"searchable": True, "summary": True}, "service": {"searchable": True, "summary": True},
                "urgency": {"summary": True}, "reporter_phone": {"personal": "personal"}},
        titleFrom="incident_title",
        # a formula and not a step of its own: work sent back comes straight to who asked, and the proposal has to follow the new answers
        worked_out=[{"key": "suggested_urgency", "label": "ความเร่งด่วนที่ระบบเสนอ", "type": "text",
                     "calc": 'usable == "stopped" && (effect == "all" || effect == "unit") ? "วิกฤต" : usable == "stopped" || usable == "partly" && effect == "all" ? "ด่วน" : usable == nil ? nil : "ปกติ"'}],
        rules=[b.reason_when_no("accepted", "refuse_reason", "กรอกเหตุผลที่ไม่รับเรื่อง เพื่อให้ผู้แจ้งทราบ"),
               b.filled_when_yes("accepted", ["urgency"], "เลือกความเร่งด่วนก่อนรับเรื่อง"),
               b.reason_when_no("solved", "still_wrong", "บอกว่ายังมีปัญหาอะไร เพื่อให้ทีมแก้ไขต่อได้")],
        reasons=["รายละเอียดไม่พอ", "ไม่ทราบว่าเป็นระบบใด", "ขอภาพหน้าจอเพิ่ม", "ความเร่งด่วนไม่ตรงกับเหตุ"],
        actions=[{"key": "change-urgency", "label": "เปลี่ยนความเร่งด่วน", "kind": "stage", "target": "fix", "formKey": "monitor-urgency",
                  "stages": ["fix"], "roles": [DUTY, HEAD]}],
        notices=[
            {"key": "taken", "when": "yes", "step": "triage", "to": [{"kind": "requester"}],
             "subject": T("รับเรื่อง {{case.number}} แล้ว", "{{case.number}} was taken up"),
             "body": T("ทีมงานกำลังแก้ไขเรื่อง {{incident_title}}", "The team is working on {{incident_title}}")},
            {"key": "to-check", "when": "stage", "stage": "confirm", "to": [{"kind": "requester"}], "mail": True,
             "subject": T("โปรดตรวจผลการแก้ไข {{case.number}}", "Please check {{case.number}}"),
             "body": T("ทีมงานแจ้งว่าแก้ไขแล้ว: {{fix_detail}} โปรดตรวจและยืนยันภายใน 2 วัน", "The team says it is solved: {{fix_detail}} Please check and confirm within 2 days.")},
        ],
    )

    # ---- planned maintenance
    CLOCK = dict(pattern="^([01][0-9]|2[0-3]):[0-5][0-9]$", message="กรอกเวลาแบบ 24 ชั่วโมง เช่น 18:00", width=6)
    M.form("monitor-plan", "แผนปิดปรับปรุงระบบ", [
        section("s_plan", "งานที่จะทำ"),
        text("plan_title", "ชื่องาน", True, minLen=5, maxLen=150),
        pick("plan_service", "ระบบหรือบริการ", "monitor_services", width=6),
        choice("plan_kind", "ประเภทงาน", [("update", "ปรับปรุงรุ่นหรือแก้ช่องโหว่"), ("hardware", "เปลี่ยนหรือซ่อมอุปกรณ์"), ("move", "ย้ายระบบหรือข้อมูล"), ("test", "ทดสอบหรือซ้อมกู้คืน")], type="select", width=6),
        area("plan_reason", "เหตุผลและสิ่งที่จะทำ", True, minLen=10),
        section("s_time", "ช่วงเวลา"),
        date("start_date", "วันที่เริ่ม", True, notBefore="today"),
        text("start_time", "เวลาเริ่ม", True, **CLOCK),
        date("end_date", "วันที่เสร็จ", True, notBefore="=start_date"),
        text("end_time", "เวลาเสร็จ", True, **CLOCK),
        section("s_risk", "ผลกระทบและทางถอย"),
        choice("plan_stop", "ระหว่างทำใช้งานได้หรือไม่", [("stopped", "ใช้งานไม่ได้"), ("slow", "ใช้ได้แต่อาจช้าหรือหลุด"), ("none", "ไม่กระทบผู้ใช้")]),
        text("plan_who", "ผู้ได้รับผลกระทบ", True, help="เช่น เจ้าหน้าที่ทุกหน่วยงาน หรือประชาชนที่ใช้บริการออนไลน์"),
        area("back_plan", "ทำอย่างไรหากไม่สำเร็จ", True, minLen=10, help="ขั้นตอนกลับไปใช้ของเดิม และใครเป็นผู้ตัดสินใจ"),
        file("plan_file", "เอกสารแผนงาน"),
    ])
    M.form("monitor-plan-approve", "พิจารณาแผน", [
        area("plan_note", "ความเห็นของหัวหน้างาน", help="กรอกเมื่อไม่อนุมัติ หรือมีเงื่อนไข"),
    ])
    M.form("monitor-announce", "ประกาศให้ผู้ใช้ทราบ", [
        area("announce_text", "ข้อความประกาศ", True, minLen=20, help="บอกว่าระบบใดหยุด เมื่อใด และติดต่อใครหากมีเรื่องด่วน"),
        F("announce_by", "ช่องทางที่ประกาศแล้ว", "multiselect", True, options=[
            {"value": "web", "label": "เว็บไซต์"}, {"value": "mail", "label": "อีเมล"}, {"value": "news", "label": "ข่าวในระบบนี้"},
            {"value": "board", "label": "หนังสือเวียนหรือป้ายประกาศ"}, {"value": "chat", "label": "กลุ่มสนทนาของหน่วยงาน"}]),
        date("announce_date", "วันที่ประกาศ", True, default="today", notAfter="today"),
    ])
    M.form("monitor-result", "ผลการบำรุงรักษา", [
        choice("work_result", "ผลงาน", [("done", "สำเร็จตามแผน"), ("partly", "สำเร็จบางส่วน"), ("back", "ไม่สำเร็จ กลับไปใช้ของเดิม")]),
        date("done_date", "วันที่ทำจริง", True, default="today", notAfter="today"),
        number("stopped_minutes", "ระบบหยุดจริงกี่นาที", True, min=0, max=100000),
        area("work_note", "สรุปสิ่งที่ทำและสิ่งที่พบ", True, minLen=10),
    ])
    M.form("monitor-close", "ตรวจผลและปิดงาน", [
        area("close_note", "ความเห็นของหัวหน้างาน", help="กรอกเมื่อให้วางแผนทำใหม่"),
    ])
    M.form("monitor-cancel", "ยกเลิกแผน", [area("cancel_reason", "เหตุผลที่ยกเลิก", True)])
    M.case_type(
        MNT, "แผนบำรุงรักษา", "MNT",
        [
            stage("plan", "วางแผน", step("plan", "จัดทำแผน", form="monitor-plan", doer="requester"), color="1"),
            stage("approve", "อนุมัติ", step("approve-plan", "พิจารณาแผน", "approval", HEAD, "monitor-plan-approve", sla="P2D",
                                             decisionField="plan_ok", sendBack="plan", onReject="not-approved", notSame=["requester"]), color="2"),
            stage("announce", "ประกาศ", step("announce", "ประกาศให้ผู้ใช้ทราบ", role=DUTY, form="monitor-announce", sla="P1D"), color="3"),
            stage("work", "ดำเนินการ",
                  step("carry-out", "ดำเนินการและบันทึกผล", form="monitor-result", doer="requester"),
                  step("review", "ตรวจผล", "approval", HEAD, "monitor-close", sla="P3D", decisionField="work_ok", onReject="plan", notSame=["requester"]), color="4"),
            stage("not-approved", "ไม่อนุมัติ", kind="alternate"),
            stage("cancelled-plan", "ยกเลิกแผน", kind="alternate"),
            stage("finished", "เสร็จสิ้น", kind="resolution", color="5"),
        ],
        extras={"announce": {"escalate": [{"at": "deadline", "do": "notify", "target": "role:" + HEAD}]}},
        office={"plan_title": {"searchable": True, "summary": True}, "plan_service": {"searchable": True, "summary": True}, "start_date": {"summary": True}},
        titleFrom="plan_title",
        rules=[b.reason_when_no("plan_ok", "plan_note", "กรอกเหตุผลที่ไม่อนุมัติ"),
               b.reason_when_no("work_ok", "close_note", "บอกว่าต้องวางแผนทำอะไรใหม่"),
               rule('start_date != nil && start_date == end_date && start_time != nil && end_time != nil', "start_time < end_time", "เวลาเสร็จต้องอยู่หลังเวลาเริ่ม")],
        reasons=["ช่วงเวลากระทบผู้ใช้มากเกินไป", "ยังไม่มีทางถอยที่ชัดเจน", "รายละเอียดไม่พอ"],
        actions=[{"key": "cancel-plan", "label": "ยกเลิกแผน", "kind": "stage", "target": "cancelled-plan", "formKey": "monitor-cancel",
                  "stages": ["approve", "announce", "work"], "roles": [DUTY, HEAD], "confirm": True}],
        letters=[{"key": "monitor-announcement", "name": "ประกาศปิดปรับปรุงระบบ", "stages": ["work", "finished"], "roles": [DUTY, HEAD],
                  "body": "## ประกาศ{{org.name}}\n\nเรื่อง ปิดปรับปรุงระบบชั่วคราว\n\nด้วย{{org.name}}จะดำเนินการ {{plan_title}} จึงขอแจ้งปิดปรับปรุง {{plan_service}}\n\n"
                          "- เริ่มวันที่ {{start_date}} เวลา {{start_time}} น.\n- เสร็จวันที่ {{end_date}} เวลา {{end_time}} น.\n- ผู้ได้รับผลกระทบ {{plan_who}}\n\n"
                          "{{announce_text}}\n\nประกาศ ณ วันที่ {{letter.date}}\n\n{{letter.by}}"}],
        notices=[
            {"key": "back-to-plan", "when": "no", "step": "review", "to": [{"kind": "requester"}],
             "subject": T("ต้องวางแผนใหม่ {{case.number}}", "{{case.number}} has to be planned again"),
             "body": T("{{close_note}}", "{{close_note}}")},
        ],
    )

    # ---- figures
    inc, mnt = eq("processKey", INC), eq("processKey", MNT)
    taken = cond("data.urgency", "filled")
    M.dashboards["monitor-overview"] = {
        "name": "ภาพรวมเหตุขัดข้องและการบำรุงรักษา", "days": 90, "roles": [DUTY, TEAM, HEAD], "widgets": [
            {"type": "chart", "title": "เหตุที่ยังไม่ปิด ตามความเร่งด่วน", "w": 6, "chart": "bars", "process": INC, "groupBy": "data.urgency", "dateField": "open",
             "where": [eq("status", "running")], "measures": [ms("จำนวนเรื่อง")], "help": "เรื่องที่ยังไม่คัดแยกอยู่ในกลุ่มที่ยังไม่ระบุ"},
            {"type": "chart", "title": "เวลาตั้งแต่แจ้งจนปิดเรื่อง (ชั่วโมง)", "w": 6, "chart": "table", "process": INC, "groupBy": "data.urgency", "dateField": "closed",
             "where": [eq("status", "completed"), taken, eq("stage", "closed")],
             "measures": [ms("ปิดแล้ว"), ms("ค่ากลาง", "median", "cycleHours"), ms("9 ใน 10 เรื่องไม่เกิน", "p90", "cycleHours")]},
            {"type": "chart", "title": "ระบบที่มีเหตุบ่อย", "w": 6, "chart": "bars", "process": INC, "groupBy": "data.service", "where": [taken],
             "measures": [ms("จำนวนเรื่อง")], "limit": 10},
            {"type": "chart", "title": "บริการหยุดรวม (นาที) ตามระบบ", "w": 6, "chart": "table", "process": INC, "groupBy": "data.service", "where": [cond("data.down_minutes", "gt", 0)],
             "measures": [ms("ครั้ง"), ms("นาทีที่หยุด", "sum", "data.down_minutes")]},
            {"type": "chart", "title": "งานที่ค้าง ตามกำหนดเวลา", "w": 6, "chart": "stacked", "source": "work", "process": INC, "groupBy": "step", "splitBy": "sla", "dateField": "open",
             "measures": [ms("งาน")]},
            {"type": "chart", "title": "เรื่องที่แจ้งรายเดือน", "w": 6, "chart": "bars", "process": INC, "groupBy": "created.month", "measures": [ms("แจ้งใหม่")]},
            {"type": "cases", "title": "แผนบำรุงรักษาที่กำลังจะถึง", "w": 12, "process": MNT, "dateField": "open", "where": [eq("status", "running")],
             "columns": ["number", "title", "data.plan_service", "data.start_date", "data.start_time", "stage"], "sort": "data.start_date", "limit": 10},
        ]}
    M.reports["monitor-monthly"] = {
        "name": "รายงานเหตุขัดข้องประจำเดือน", "description": "สรุปจำนวนเหตุ เวลาแก้ไข และระบบที่หยุด สำหรับเสนอผู้บริหาร", "kind": "document", "roles": [DUTY, HEAD],
        "head": {"unit": "งานดูแลระบบสารสนเทศ"}, "from": "now-30d",
        "values": [
            {"id": "vall", "measure": ms("แจ้งทั้งหมด", process=INC)},
            {"id": "vdone", "measure": ms("ปิดแล้ว", process=INC, where=[eq("stage", "closed")])},
            {"id": "vmin", "measure": ms("นาทีที่หยุด", "sum", "data.down_minutes", process=INC)},
        ],
        "blocks": [
            {"id": "h1", "type": "heading", "text": "รายงานเหตุขัดข้องของระบบและบริการ"},
            {"id": "t1", "type": "text", "text": "ในช่วง {{period}} มีการแจ้งเหตุขัดข้อง {{vall}} เรื่อง ปิดเรื่องแล้ว {{vdone}} เรื่อง บริการหยุดรวม {{vmin}} นาที"},
            {"id": "h2", "type": "heading", "text": "เหตุขัดข้องตามระบบและบริการ"},
            {"id": "d1", "type": "data", "data": {"type": "chart", "title": "จำนวนเรื่องและเวลาแก้ไข", "chart": "table", "process": INC, "groupBy": "data.service",
                                                  "measures": [ms("เรื่อง"), ms("เวลาค่ากลาง (ชั่วโมง)", "median", "cycleHours"), ms("นาทีที่หยุด", "sum", "data.down_minutes")]}},
            {"id": "h3", "type": "heading", "text": "สาเหตุ"},
            {"id": "d2", "type": "data", "data": {"type": "chart", "title": "สาเหตุที่พบ", "chart": "table", "process": INC, "groupBy": "data.cause", "where": [cond("data.cause", "filled")], "measures": [ms("เรื่อง")]}},
            {"id": "h4", "type": "heading", "text": "การบำรุงรักษาตามแผน"},
            {"id": "d3", "type": "data", "data": {"type": "chart", "title": "งานบำรุงรักษาตามผลงาน", "chart": "table", "process": MNT, "groupBy": "data.work_result", "where": [cond("data.work_result", "filled")],
                                                  "measures": [ms("งาน"), ms("นาทีที่หยุดจริง", "sum", "data.stopped_minutes")]}},
            {"id": "sg", "type": "sign", "sign": [{"role": "ผู้จัดทำ"}, {"role": "ผู้ตรวจ"}]},
        ]}

    # ---- pages
    M.screens += [
        page("monitor-home", "หน้าแรก แจ้งเหตุขัดข้อง",
             row(block("greeting")),
             row(block("newCase")),
             row(block("list", 12, ref="monitor_mine", title="เรื่องที่ฉันแจ้ง"))),
        page("monitor-desk", "หน้างานเจ้าหน้าที่ดูแลระบบ",
             row(block("greeting")),
             row(block("worklist")),
             row(block("list", 12, ref="monitor_open", title="เหตุที่ยังไม่ปิด")),
             row(block("list", 12, ref="monitor_planned", title="แผนบำรุงรักษา"))),
    ]
    STAFF = [DUTY, TEAM, HEAD]
    work, look = T("งาน", "Work"), T("ข้อมูลและรายงาน", "Figures and reports")
    M.app = {
        "name": T("แจ้งเหตุขัดข้องและบำรุงรักษา", "Faults and maintenance"),
        "description": "แจ้งและแก้ไขเหตุขัดข้องของระบบ วางแผนและประกาศการบำรุงรักษา",
        "parts": [
            {"process": INC, "prefix": "INC", "rules": [
                {"role": "*", "create": True}, {"role": DUTY, "create": True, "see": "all", "manage": True},
                {"role": TEAM, "create": True, "see": "all"}, {"role": HEAD, "create": True, "see": "all", "manage": True}]},
            {"process": MNT, "prefix": "MNT", "rules": [
                {"role": TEAM, "create": True, "see": "all"}, {"role": DUTY, "create": True, "see": "all"}, {"role": HEAD, "see": "all", "manage": True}]},
        ],
        "roles": [
            {"key": DUTY, "name": T("เจ้าหน้าที่เวร", "Officer on duty"), "roles": [DUTY]},
            {"key": TEAM, "name": T("ทีมแก้ไข", "Solving team"), "roles": [TEAM]},
            {"key": HEAD, "name": T("หัวหน้างานระบบ", "Head of systems"), "roles": [HEAD]},
        ],
        "homes": [{"roles": STAFF, "kind": "page", "ref": "monitor-desk"}, {"kind": "page", "ref": "monitor-home"}],
        "menu": [
            menu("home", "หน้าแรก", "Home", "home"),
            menu("report", "แจ้งเหตุขัดข้อง", "Report a fault", "new", INC),
            menu("mine", "เรื่องที่ฉันแจ้ง", "What I reported", "list", "monitor_mine"),
            menu("work", "งานที่รอฉัน", "Work waiting for me", "work", roles=STAFF, group=work),
            menu("open", "เหตุที่ยังไม่ปิด", "Open faults", "list", "monitor_open", STAFF, work, "own"),
            menu("plan", "วางแผนบำรุงรักษา", "Plan maintenance", "new", MNT, [DUTY, TEAM], work),
            menu("planned", "แผนบำรุงรักษา", "Planned maintenance", "list", "monitor_planned", STAFF, work),
            menu("figures", "ภาพรวม", "Overview", "dashboard", "monitor-overview", STAFF, look),
            menu("monthly", "รายงานประจำเดือน", "Monthly report", "report", "monitor-monthly", [DUTY, HEAD], look),
        ],
        "lists": [
            {"id": "monitor_mine", "name": "เรื่องที่ฉันแจ้ง", "nameEn": "What I reported", "scope": "mine", "columns": ["number", "title", "data.service", "stage", "createdAt"],
             "filters": [], "sortBy": "createdAt", "sortDesc": True},
            {"id": "monitor_open", "name": "เหตุที่ยังไม่ปิด", "nameEn": "Open faults", "scope": "all", "roles": STAFF,
             "columns": ["number", "title", "data.service", "data.urgency", "step", "assignee", "dueAt"],
             "filters": [eq("processKey", INC), eq("status", "running")], "sortBy": "dueAt"},
            {"id": "monitor_planned", "name": "แผนบำรุงรักษา", "nameEn": "Planned maintenance", "scope": "all", "roles": STAFF,
             "columns": ["number", "title", "data.plan_service", "data.start_date", "data.start_time", "data.end_date", "stage"],
             "filters": [eq("processKey", MNT)], "sortBy": "data.start_date", "sortDesc": True},
        ],
        "notice": b.notice(("รับแจ้งและติดต่อกลับเรื่องเหตุขัดข้องของระบบ", "take up faults of systems and get back to you")),
    }
    return M
