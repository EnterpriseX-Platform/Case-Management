"""A public site with three services people use without an account."""

OFFICER, HEAD = "portal-officer", "portal-head"
CMP, INFO, BOOK = "portal-complaint", "portal-info-request", "portal-booking"
PHONE = dict(width=6, pattern="^[0-9+() -]{9,20}$", message="กรอกเบอร์โทร เช่น 081 234 5678")
MAIL = dict(width=6, maxLen=120, pattern="^[^@ ]+@[^@ ]+[.][^@ ]+$", message="กรอกอีเมลให้ครบ เช่น name@example.com")
SLOTS = [("morning", "ช่วงเช้า 09:00-12:00 น."), ("afternoon", "ช่วงบ่าย 13:00-16:00 น.")]


def make(b):
    T, F, text, area, date, number, choice, pick, file = b.T, b.F, b.text, b.area, b.date, b.number, b.choice, b.pick, b.file
    section, when, stage, step, rule, eq, cond, ms, menu, row, block, page = (
        b.section, b.when, b.stage, b.step, b.rule, b.eq, b.cond, b.m, b.menu, b.row, b.block, b.page)
    M = b.Module(
        "portal", 60,
        T("เว็บไซต์บริการประชาชน", "Public service site"),
        T("ประชาชนยื่นเรื่องร้องเรียนหรือข้อเสนอแนะ ขอข้อมูลข่าวสารของราชการ และนัดหมายได้จากเว็บไซต์โดยไม่ต้องมีบัญชี ได้รหัสไว้ติดตาม และอ่านหนังสือตอบในหน้าเดียวกัน เจ้าหน้าที่รับเรื่อง ร่างคำตอบ และเสนอหัวหน้าอนุมัติ",
          "People send complaints and suggestions, ask for official information and book a visit on the site without an account. They get a code to follow their case and read the answer there. Officers take the case up, draft the answer and the head approves it."),
        T("แพลตฟอร์มมีตัวสร้างหน้าเว็บ การยื่นเรื่องโดยไม่มีบัญชี รหัสติดตาม หนังสือตอบ ข่าว และข้อมูลเปิดให้ทุกแอปอยู่แล้ว โมดูลนี้เป็นเว็บไซต์ตั้งต้นที่ประกอบจากสิ่งเหล่านั้น",
          "Every app can already have a site with pages of blocks, cases sent in without an account, tracking codes, letters, news and open data. This module is a first site put together from them."),
        T("เปิดให้ประชาชนเห็นเมื่อเผยแพร่แอปพร้อมเว็บไซต์ ก่อนนั้นต้องแทนข้อความในวงเล็บเหลี่ยม และใส่ชื่อ ที่อยู่ เบอร์โทร และประกาศความเป็นส่วนตัวของหน่วยงาน ซึ่งในโมดูลเป็นเพียงร่าง ฝ่ายกฎหมายควรตรวจข้อความในหนังสือตอบ ระบบนัดหมายไม่กันคิวซ้ำ เจ้าหน้าที่เป็นผู้ยืนยันเวลา ประชาชนรับข้อมูลที่ขอที่สำนักงานหรือทางช่องทางที่เลือก ไม่ได้ดาวน์โหลดจากหน้าติดตาม",
          "The public sees it once the app is published with its site. Before that, replace the words in square brackets and put in the name, address and telephone of the organisation and its privacy notice, which is only a draft here, and let your lawyers read the letters. Booking does not keep two people from asking for the same time: an officer confirms it. Information people asked for is handed over at the office or in the way they chose, not downloaded from the tracking page."))

    M.list("portal_topics", "หัวข้อเรื่องจากประชาชน", "ใช้ในแบบรับเรื่องและสถิติ แก้ไขให้ตรงกับภารกิจของหน่วยงาน", [
        ("service", "การให้บริการของเจ้าหน้าที่"), ("place", "สถานที่และสิ่งอำนวยความสะดวก"), ("online", "เว็บไซต์และบริการออนไลน์"),
        ("rule", "กฎ ระเบียบ และขั้นตอน"), ("conduct", "ความประพฤติของเจ้าหน้าที่"), ("project", "โครงการหรืองานของหน่วยงาน"), ("other", "เรื่องอื่น")])
    M.list("portal_visits", "เรื่องที่นัดหมายได้", "แก้ไขให้ตรงกับบริการของหน่วยงาน", [
        ("advice", "ขอคำปรึกษา"), ("papers", "ยื่นหรือรับเอกสาร"), ("read", "ดูข้อมูลข่าวสารของราชการ"), ("meet", "ขอเข้าพบเจ้าหน้าที่"), ("study", "ศึกษาดูงานเป็นคณะ")])
    M.list("portal_grounds", "เหตุที่ไม่เปิดเผยข้อมูล", "สรุปจากพระราชบัญญัติข้อมูลข่าวสารของราชการ พ.ศ. 2540 มาตรา 14 และ 15 ฝ่ายกฎหมายควรตรวจก่อนใช้", [
        ("s14", "มาตรา 14 อาจก่อให้เกิดความเสียหายต่อสถาบันพระมหากษัตริย์"),
        ("s15-1", "มาตรา 15 (1) เสียหายต่อความมั่นคง ความสัมพันธ์ระหว่างประเทศ หรือเศรษฐกิจการคลัง"),
        ("s15-2", "มาตรา 15 (2) ทำให้การบังคับใช้กฎหมายเสื่อมประสิทธิภาพ"),
        ("s15-3", "มาตรา 15 (3) เป็นความเห็นหรือคำแนะนำภายในหน่วยงาน"),
        ("s15-4", "มาตรา 15 (4) เป็นอันตรายต่อชีวิตหรือความปลอดภัยของบุคคล"),
        ("s15-5", "มาตรา 15 (5) รายงานการแพทย์หรือข้อมูลที่รุกล้ำสิทธิส่วนบุคคล"),
        ("s15-6", "มาตรา 15 (6) มีกฎหมายคุ้มครอง หรือผู้ให้ข้อมูลไม่ประสงค์ให้เปิดเผย"),
        ("none", "ไม่มีข้อมูลนี้อยู่ในความครอบครองของหน่วยงาน")])

    def person(must=True):
        return [section("s_who", "ผู้ยื่นเรื่อง"),
                text("person_name", "ชื่อและนามสกุล", must, maxLen=120),
                text("person_phone", "เบอร์โทร", must, **PHONE),
                text("person_email", "อีเมล", False, help="กรอกหากต้องการรับแจ้งความคืบหน้าทางอีเมล", **MAIL)]

    # ---- complaint or suggestion
    M.form("portal-complaint-form", "ร้องเรียนหรือเสนอแนะ", [
        section("s_what", "เรื่องที่ต้องการบอก"),
        choice("matter_kind", "ประเภทเรื่อง", [("complaint", "ร้องเรียน"), ("suggest", "เสนอแนะ"), ("praise", "ชมเชย")]),
        text("subject", "หัวข้อ", True, minLen=5, maxLen=150),
        area("matter", "รายละเอียด", True, minLen=20, help="เกิดอะไรขึ้น ที่ไหน เมื่อใด และต้องการให้หน่วยงานทำอะไร"),
        date("matter_date", "วันที่เกิดเหตุ", notAfter="today"), text("matter_place", "สถานที่", width=6),
        file("matter_file", "ภาพหรือเอกสารประกอบ", accept=["image", "pdf"], maxMB=10),
        *person(),
        F("keep_name", "ขอให้ปกปิดชื่อของข้าพเจ้าจากผู้ที่ถูกกล่าวถึง", "checkbox"),
    ])
    M.form("portal-complaint-take", "รับเรื่อง", [
        pick("topic", "หัวข้อ", "portal_topics", width=6),
        choice("weight", "ความสำคัญ", [("normal", "ทั่วไป"), ("fast", "ต้องตอบโดยเร็ว")], width=6),
        area("take_note", "บันทึกถึงผู้ตรวจสอบ"),
        area("not_taken_reason", "เหตุผลที่ไม่รับเรื่อง", help="กรอกเมื่อไม่รับ ข้อความนี้อยู่ในหนังสือแจ้งผู้ยื่น")])
    M.form("portal-complaint-work", "ตรวจสอบและร่างคำตอบ", [
        area("findings", "ผลการตรวจสอบ", True, minLen=10, help="ใช้ภายในหน่วยงาน ไม่แสดงต่อผู้ยื่น"),
        choice("outcome", "ข้อสรุป", [("fixed", "แก้ไขหรือดำเนินการแล้ว"), ("plan", "จะดำเนินการตามกำหนด"), ("none", "ไม่พบเหตุตามที่ร้องเรียน"), ("thanks", "รับไว้เป็นข้อมูล")]),
        area("answer", "คำตอบถึงผู้ยื่น", True, minLen=20, help="ข้อความนี้อยู่ในหนังสือตอบ")])
    M.form("portal-complaint-approve", "อนุมัติคำตอบ", [
        area("answer", "คำตอบถึงผู้ยื่น", True, minLen=20), area("answer_note", "ความเห็นถึงผู้ร่าง", help="กรอกเมื่อให้แก้ไขคำตอบ")])
    greet = "{{org.name}}\n\nเลขที่ {{letter.no}} วันที่ {{letter.date}}\n\nเรียน คุณ{{person_name}}\n\n"
    close = "\n\nขอแสดงความนับถือ\n\n{{letter.by}}"
    signer = {"kind": "doer"}
    private = {"personal": "personal"}
    M.case_type(
        CMP, "ร้องเรียนและเสนอแนะ", "CMP",
        [
            stage("send", "ยื่นเรื่อง", step("send", "กรอกเรื่อง", form="portal-complaint-form", doer="requester"), color="1", public=T("ส่งเรื่อง", "Sent in")),
            stage("receive", "รับเรื่อง", step("receive", "รับเรื่องและจัดหัวข้อ", "approval", OFFICER, "portal-complaint-take", sla="P1D", decisionField="taken_up", sendBack="send", onReject="not-taken"), color="2", public=T("เจ้าหน้าที่กำลังอ่านเรื่อง", "An officer is reading it")),
            stage("answer", "ตรวจสอบและตอบ",
                  step("look-into", "ตรวจสอบและร่างคำตอบ", role=OFFICER, form="portal-complaint-work", sla="P7D"),
                  step("approve-answer", "อนุมัติคำตอบ", "approval", HEAD, "portal-complaint-approve", sla="P2D", decisionField="answer_ok", sendBack="look-into", onReject="look-into", notSame=["previous"]), color="3", public=T("กำลังตรวจสอบ", "Being looked into")),
            stage("not-taken", "ไม่รับเรื่อง", kind="alternate", public=T("ไม่อยู่ในหน้าที่ของหน่วยงาน", "Not a matter for this organisation")),
            stage("answered", "ตอบแล้ว", kind="resolution", color="5", public=T("ตอบแล้ว", "Answered")),
        ],
        extras={"look-into": {"goal": "P5D", "escalate": [{"at": "goal", "do": "notify", "target": "assignee"}, {"at": "deadline", "do": "notify", "target": "role:" + HEAD}, {"at": "deadline", "do": "urgency", "amount": 30}]}},
        office={"subject": {"searchable": True, "summary": True}, "person_name": private, "person_phone": private, "person_email": private},
        titleFrom="subject",
        rules=[b.reason_when_no("taken_up", "not_taken_reason", "กรอกเหตุผลที่ไม่รับเรื่อง"), b.reason_when_no("answer_ok", "answer_note", "บอกว่าต้องแก้ไขคำตอบอย่างไร")],
        reasons=["รายละเอียดไม่พอ", "ขอวันที่หรือสถานที่เกิดเหตุ", "ขอเอกสารหรือภาพเพิ่ม"],
        letters=[
            {"key": "complaint-answer", "name": "หนังสือตอบเรื่องร้องเรียนและเสนอแนะ", "roles": [OFFICER, HEAD], "stages": ["answered"], "public": True,
             "auto": [{"step": "approve_answer", "when": "yes", "signer": signer}],
             "body": greet + "ตามที่ท่านแจ้งเรื่อง {{subject}} เลขที่ {{case.number}} เมื่อวันที่ {{case.created}} หน่วยงานขอเรียนว่า\n\n{{answer}}" + close},
            {"key": "complaint-refused", "name": "หนังสือแจ้งไม่รับเรื่อง", "roles": [OFFICER, HEAD], "stages": ["not-taken"], "public": True,
             "auto": [{"step": "receive", "when": "no", "signer": signer}],
             "body": greet + "ตามที่ท่านแจ้งเรื่อง {{subject}} เลขที่ {{case.number}} หน่วยงานไม่สามารถรับเรื่องนี้ได้ เนื่องจาก\n\n{{not_taken_reason}}" + close}],
        publicTalk=True,
    )

    # ---- official information
    M.form("portal-info-form", "ขอข้อมูลข่าวสารของราชการ", [
        section("s_what", "ข้อมูลที่ต้องการ"),
        text("info_title", "ชื่อข้อมูลหรือเอกสาร", True, minLen=5, maxLen=200),
        area("info_detail", "รายละเอียดที่ช่วยให้ค้นพบ", True, minLen=10, help="เช่น ปีที่จัดทำ หน่วยงานที่จัดทำ หรือช่วงเวลาของข้อมูล ไม่ต้องบอกเหตุผลที่ขอ"),
        choice("info_form", "ต้องการรับแบบใด", [("read", "ดูที่สำนักงาน"), ("copy", "สำเนากระดาษ"), ("certified", "สำเนาที่มีคำรับรองถูกต้อง"), ("mail", "ไฟล์ทางอีเมล")]),
        section("s_who", "ผู้ยื่นคำขอ"),
        text("person_name", "ชื่อและนามสกุล", True, maxLen=120), text("person_phone", "เบอร์โทร", True, **PHONE),
        text("person_email", "อีเมล", False, help="ใช้แจ้งความคืบหน้า และส่งไฟล์หากเลือกรับทางอีเมล", **MAIL),
        when(area("person_address", "ที่อยู่สำหรับส่งเอกสาร", False, maxLen=500, help="กรอกหากต้องการให้ส่งทางไปรษณีย์"), "info_form", "copy"),
    ])
    M.form("portal-info-take", "รับคำขอข้อมูล", [
        text("info_place", "หน่วยงานที่ถือข้อมูล", width=6, help="กรอกเมื่อรับคำขอ"), area("not_taken_reason", "เหตุผลที่ไม่รับคำขอ", help="กรอกเมื่อไม่รับ เช่น เป็นข้อมูลของหน่วยงานอื่น พร้อมบอกว่าขอได้ที่ใด")])
    M.form("portal-info-decide", "เสนอผลการพิจารณา", [
        choice("info_result", "เสนอให้", [("full", "เปิดเผยทั้งหมด"), ("part", "เปิดเผยบางส่วน"), ("refuse", "ไม่เปิดเผย")]),
        F("info_ground", "เหตุที่ไม่เปิดเผยส่วนใดหรือทั้งหมด", "select", **{"from": {"list": "portal_grounds"}}, help="กรอกเมื่อเปิดเผยบางส่วนหรือไม่เปิดเผย"),
        area("info_reason", "คำอธิบายถึงผู้ขอ", True, minLen=10, help="ข้อความนี้อยู่ในหนังสือตอบ บอกว่ารับข้อมูลได้อย่างไร หรือเหตุใดจึงไม่เปิดเผย"),
        number("info_fee", "ค่าธรรมเนียม (บาท)", min=0, max=1000000, help="ตามอัตราที่หน่วยงานประกาศ เว้นว่างหากไม่มี"),
        file("info_file", "ข้อมูลที่จะมอบ", help="เก็บไว้ในเรื่องนี้ ผู้ขอไม่เห็นไฟล์จากหน้าติดตาม")])
    M.form("portal-info-approve", "พิจารณาคำสั่ง", [
        area("info_reason", "คำอธิบายถึงผู้ขอ", True, minLen=10), area("info_note", "ความเห็นถึงผู้เสนอ", help="กรอกเมื่อให้พิจารณาใหม่")])
    M.form("portal-info-give", "มอบข้อมูล", [
        date("given_date", "วันที่มอบ", True, default="today", notAfter="today"),
        choice("given_how", "มอบโดย", [("office", "ที่สำนักงาน"), ("post", "ไปรษณีย์"), ("mail", "อีเมล"), ("uncollected", "ผู้ขอไม่มารับ")]), area("given_note", "บันทึก")])
    M.case_type(
        INFO, "ขอข้อมูลข่าวสารของราชการ", "INF",
        [
            stage("send", "ยื่นคำขอ", step("send", "กรอกคำขอ", form="portal-info-form", doer="requester"), color="1", public=T("ส่งคำขอ", "Sent in")),
            stage("receive", "รับคำขอ", step("receive", "ตรวจคำขอ", "approval", OFFICER, "portal-info-take", sla="P1D", decisionField="taken_up", sendBack="send", onReject="not-taken"), color="2", public=T("เจ้าหน้าที่กำลังตรวจคำขอ", "An officer is checking it")),
            stage("consider", "พิจารณา",
                  step("find", "ค้นข้อมูลและเสนอผล", role=OFFICER, form="portal-info-decide", sla="P7D"),
                  step("approve-give", "อนุมัติให้เปิดเผย", "approval", HEAD, "portal-info-approve", sla="P3D", decisionField="give_ok", when='info_result != "refuse"', onReject="find", sendBack="find", notSame=["previous"]),
                  step("approve-refuse", "อนุมัติคำสั่งไม่เปิดเผย", "approval", HEAD, "portal-info-approve", sla="P3D", decisionField="refuse_ok", when='info_result == "refuse"', onReject="find", sendBack="find", notSame=["previous"]),
                  color="3", public=T("กำลังพิจารณา", "Being considered")),
            stage("deliver", "มอบข้อมูล", step("give", "มอบข้อมูลและบันทึก", role=OFFICER, form="portal-info-give", sla="P5D", when='info_result != "refuse"'), color="4", public=T("พร้อมให้รับข้อมูล", "Ready for you")),
            stage("not-taken", "ไม่รับคำขอ", kind="alternate", public=T("ไม่ใช่ข้อมูลของหน่วยงานนี้", "Not information of this organisation")),
            stage("finished", "เสร็จสิ้น", kind="resolution", color="5", public=T("พิจารณาเสร็จแล้ว", "Decided")),
        ],
        extras={"find": {"goal": "P5D", "escalate": [{"at": "goal", "do": "notify", "target": "assignee"}, {"at": "deadline", "do": "notify", "target": "role:" + HEAD}, {"at": "deadline", "do": "urgency", "amount": 30}]}},
        office={"info_title": {"searchable": True, "summary": True}, "info_result": {"summary": True}, "person_name": private, "person_phone": private, "person_email": private, "person_address": private},
        titleFrom="info_title",
        rules=[b.reason_when_no("taken_up", "not_taken_reason", "กรอกเหตุผลที่ไม่รับคำขอ"),
               b.filled_when_yes("taken_up", ["info_place"], "กรอกหน่วยงานที่ถือข้อมูลก่อนรับคำขอ"),
               rule('info_result in ["part", "refuse"]', 'info_ground != nil && info_ground != ""', "เลือกเหตุที่ไม่เปิดเผยส่วนใดหรือทั้งหมด"),
               b.reason_when_no("give_ok", "info_note", "บอกว่าต้องพิจารณาเรื่องใดใหม่"), b.reason_when_no("refuse_ok", "info_note", "บอกว่าต้องพิจารณาเรื่องใดใหม่")],
        reasons=["ไม่ทราบว่าเป็นข้อมูลใด", "ขอระบุช่วงเวลาของข้อมูล", "คำขอกว้างเกินไป"],
        letters=[
            {"key": "info-given", "name": "หนังสือแจ้งให้เปิดเผยข้อมูล", "roles": [OFFICER, HEAD], "stages": ["deliver", "finished"], "public": True,
             "auto": [{"step": "approve_give", "when": "yes", "signer": signer}],
             "body": greet + "ตามคำขอข้อมูลข่าวสารของราชการ เรื่อง {{info_title}} เลขที่ {{case.number}} หน่วยงานพิจารณาแล้ว ผลคือ {{info_result}}\n\n{{info_reason}}\n\n"
                     "หากท่านไม่เห็นด้วยกับส่วนที่ไม่เปิดเผย มีสิทธิอุทธรณ์ต่อคณะกรรมการวินิจฉัยการเปิดเผยข้อมูลข่าวสาร ภายใน 15 วันนับแต่วันที่ได้รับแจ้ง ตามมาตรา 18 แห่งพระราชบัญญัติข้อมูลข่าวสารของราชการ พ.ศ. 2540" + close},
            {"key": "info-refused", "name": "หนังสือแจ้งคำสั่งไม่เปิดเผยข้อมูล", "roles": [OFFICER, HEAD], "stages": ["finished"], "public": True,
             "auto": [{"step": "approve_refuse", "when": "yes", "signer": signer}],
             "body": greet + "ตามคำขอข้อมูลข่าวสารของราชการ เรื่อง {{info_title}} เลขที่ {{case.number}} หน่วยงานพิจารณาแล้วไม่อาจเปิดเผยข้อมูลได้ เพราะ {{info_ground}}\n\n{{info_reason}}\n\n"
                     "ท่านมีสิทธิอุทธรณ์คำสั่งนี้ต่อคณะกรรมการวินิจฉัยการเปิดเผยข้อมูลข่าวสาร ภายใน 15 วันนับแต่วันที่ได้รับแจ้ง โดยยื่นที่คณะกรรมการข้อมูลข่าวสารของราชการ ตามมาตรา 18 แห่งพระราชบัญญัติข้อมูลข่าวสารของราชการ พ.ศ. 2540" + close},
            {"key": "info-not-taken", "name": "หนังสือแจ้งไม่รับคำขอข้อมูล", "roles": [OFFICER, HEAD], "stages": ["not-taken"], "public": True,
             "auto": [{"step": "receive", "when": "no", "signer": signer}],
             "body": greet + "ตามคำขอข้อมูลข่าวสารของราชการ เรื่อง {{info_title}} เลขที่ {{case.number}} หน่วยงานไม่สามารถรับคำขอนี้ได้ เนื่องจาก\n\n{{not_taken_reason}}" + close}],
        publicTalk=True,
    )

    # ---- booking
    M.form("portal-booking-form", "นัดหมายเข้ามาที่สำนักงาน", [
        section("s_what", "เรื่องและเวลา"),
        pick("visit_topic", "ต้องการมาเรื่องใด", "portal_visits", width=6), number("visit_people", "มากี่คน", True, min=1, max=100, default=1),
        area("visit_detail", "รายละเอียด", True, minLen=10, maxLen=2000, help="บอกให้เจ้าหน้าที่เตรียมเอกสารหรือคนที่เกี่ยวข้องได้"),
        date("visit_date", "วันที่สะดวก", True, notBefore="today"), choice("visit_slot", "ช่วงเวลา", SLOTS, width=6),
        date("visit_date2", "วันสำรอง", notBefore="today", help="ใช้เมื่อวันแรกเต็ม"),
        text("visit_need", "สิ่งที่ต้องการให้ช่วยจัดเตรียม", help="เช่น ทางลาดสำหรับรถเข็น หรือล่ามภาษามือ"),
        *person(),
    ])
    M.form("portal-booking-confirm", "ยืนยันนัด", [
        F("meet_date", "วันนัด", "date", width=6, notBefore="today", help="กรอกเมื่อยืนยันนัด"),
        text("meet_time", "เวลานัด", width=6, pattern="^([01][0-9]|2[0-3]):[0-5][0-9]$", message="กรอกเวลาแบบ 24 ชั่วโมง เช่น 09:30"),
        text("meet_place", "สถานที่", help="เช่น อาคาร 1 ชั้น 2 ห้องรับรอง"), text("meet_bring", "สิ่งที่ต้องนำมา", default="บัตรประจำตัวประชาชน", help="หากไม่มี ให้เขียนว่าไม่มี"),
        area("no_reason", "เหตุผลที่ไม่รับนัด", help="กรอกเมื่อไม่รับนัด บอกช่องทางอื่นหรือวันที่ว่าง")])
    M.form("portal-booking-result", "ผลการนัด", [
        choice("meet_result", "ผล", [("came", "มาตามนัด"), ("absent", "ไม่มา"), ("moved", "ขอเลื่อน และจะนัดใหม่")]),
        area("meet_note", "สิ่งที่ดำเนินการหรือตกลงกัน")])
    M.case_type(
        BOOK, "นัดหมาย", "APT",
        [
            stage("send", "ขอนัด", step("send", "กรอกคำขอนัด", form="portal-booking-form", doer="requester"), color="1", public=T("ส่งคำขอนัด", "Sent in")),
            stage("confirm", "ยืนยันนัด", step("confirm", "ยืนยันวันและเวลา", "approval", OFFICER, "portal-booking-confirm", sla="P1D", decisionField="booked", sendBack="send", onReject="no-visit"), color="2", public=T("รอเจ้าหน้าที่ยืนยัน", "Waiting for confirmation")),
            stage("visit", "รอวันนัด", step("meet", "พบตามนัดและบันทึกผล", role=OFFICER, form="portal-booking-result"), color="4", public=T("ยืนยันนัดแล้ว", "Confirmed")),
            stage("no-visit", "ไม่รับนัด", kind="alternate", public=T("ไม่สามารถนัดได้", "Could not be booked")),
            stage("finished", "เสร็จสิ้น", kind="resolution", color="5", public=T("เสร็จสิ้น", "Finished")),
        ],
        office={"visit_topic": {"summary": True}, "visit_date": {"summary": True}, "person_name": private, "person_phone": private, "person_email": private},
        rules=[b.reason_when_no("booked", "no_reason", "กรอกเหตุผลที่ไม่รับนัด"),
               rule("booked == true", 'meet_date != nil && trim(string(meet_time ?? "")) != "" && trim(string(meet_place ?? "")) != "" && trim(string(meet_bring ?? "")) != ""', "กรอกวัน เวลา สถานที่ และสิ่งที่ต้องนำมาให้ครบ")],
        reasons=["วันที่ขอเต็มแล้ว โปรดเลือกวันใหม่", "ขอรายละเอียดเพิ่ม"],
        letters=[
            {"key": "booking-confirmed", "name": "ใบยืนยันนัดหมาย", "roles": [OFFICER, HEAD], "stages": ["visit", "finished"], "public": True,
             "auto": [{"step": "confirm", "when": "yes", "signer": signer}],
             "body": greet + "ยืนยันนัดเลขที่ {{case.number}} เรื่อง {{visit_topic}}\n\n- วันที่ {{meet_date}} เวลา {{meet_time}} น.\n- สถานที่ {{meet_place}}\n- สิ่งที่ต้องนำมา {{meet_bring}}\n\nหากมาไม่ได้ โปรดแจ้งในหน้าติดตามเรื่อง" + close},
            {"key": "booking-refused", "name": "หนังสือแจ้งไม่รับนัด", "roles": [OFFICER, HEAD], "stages": ["no-visit"], "public": True,
             "auto": [{"step": "confirm", "when": "no", "signer": signer}],
             "body": greet + "ตามคำขอนัดเลขที่ {{case.number}} หน่วยงานไม่สามารถนัดตามที่ขอได้ เนื่องจาก\n\n{{no_reason}}" + close}],
        publicTalk=True,
    )

    # ---- figures
    every = cond("processKey", "in", [CMP, INFO, BOOK])
    M.dashboards["portal-overview"] = {
        "name": "สถิติบริการประชาชน", "days": 90, "roles": [OFFICER, HEAD], "widgets": [
            {"type": "chart", "title": "เรื่องที่ยังไม่เสร็จ ตามบริการและขั้นตอน", "w": 12, "chart": "table", "dateField": "open", "groupBy": "processKey", "splitBy": "stage", "where": [every, eq("status", "running")], "measures": [ms("เรื่อง")]},
            {"type": "chart", "title": "เรื่องที่ได้รับรายเดือน", "w": 6, "chart": "stacked", "groupBy": "created.month", "splitBy": "processKey", "where": [every], "measures": [ms("เรื่อง")]},
            {"type": "chart", "title": "เวลาตอบ (วัน) ตามบริการ", "w": 6, "chart": "table", "dateField": "closed", "groupBy": "processKey", "where": [every, eq("status", "completed")],
             "measures": [ms("เสร็จแล้ว"), ms("ค่ากลาง", "median", "cycleDays"), ms("9 ใน 10 เรื่องไม่เกิน", "p90", "cycleDays")]},
            {"type": "chart", "title": "เรื่องร้องเรียนและเสนอแนะ ตามหัวข้อ", "w": 6, "chart": "bars", "process": CMP, "groupBy": "data.topic", "splitBy": "data.matter_kind", "where": [cond("data.topic", "filled")], "measures": [ms("เรื่อง")]},
            {"type": "chart", "title": "ผลการขอข้อมูลข่าวสาร", "w": 6, "chart": "table", "process": INFO, "groupBy": "data.info_result", "where": [cond("data.info_result", "filled")], "measures": [ms("คำขอ")]},
            {"type": "chart", "title": "งานที่รอเจ้าหน้าที่ ตามกำหนดเวลา", "w": 6, "chart": "stacked", "source": "work", "dateField": "open", "groupBy": "step", "splitBy": "sla", "where": [every], "measures": [ms("งาน")]},
            {"type": "chart", "title": "ผลการนัดหมาย", "w": 6, "chart": "table", "process": BOOK, "groupBy": "data.meet_result", "where": [cond("data.meet_result", "filled")], "measures": [ms("นัด")]},
        ]}
    M.reports["portal-yearly"] = {
        "name": "รายงานผลการให้บริการประชาชน", "description": "สรุปเรื่องร้องเรียน การขอข้อมูลข่าวสาร และการนัดหมาย", "kind": "document", "roles": [OFFICER, HEAD],
        "head": {"unit": "งานบริการประชาชน"}, "from": "now-365d",
        "values": [{"id": "vcmp", "measure": ms("ร้องเรียน", process=CMP)}, {"id": "vinf", "measure": ms("ขอข้อมูล", process=INFO)}, {"id": "vapt", "measure": ms("นัดหมาย", process=BOOK)}],
        "blocks": [
            {"id": "h1", "type": "heading", "text": "รายงานผลการให้บริการประชาชน"},
            {"id": "t1", "type": "text", "text": "ในช่วง {{period}} หน่วยงานได้รับเรื่องร้องเรียนและเสนอแนะ {{vcmp}} เรื่อง คำขอข้อมูลข่าวสารของราชการ {{vinf}} คำขอ และคำขอนัดหมาย {{vapt}} ครั้ง"},
            {"id": "h2", "type": "heading", "text": "เรื่องร้องเรียนและเสนอแนะ"},
            {"id": "d1", "type": "data", "data": {"type": "chart", "title": "ตามหัวข้อและเวลาที่ใช้ตอบ", "chart": "table", "process": CMP, "groupBy": "data.topic", "where": [cond("data.topic", "filled")], "measures": [ms("เรื่อง"), ms("วันค่ากลาง", "median", "cycleDays")]}},
            {"id": "h3", "type": "heading", "text": "การขอข้อมูลข่าวสารของราชการ"},
            {"id": "d2", "type": "data", "data": {"type": "chart", "title": "ตามผลการพิจารณา", "chart": "table", "process": INFO, "groupBy": "data.info_result", "where": [cond("data.info_result", "filled")], "measures": [ms("คำขอ"), ms("วันค่ากลาง", "median", "cycleDays")]}},
            {"id": "sg", "type": "sign", "sign": [{"role": "ผู้จัดทำ"}, {"role": "ผู้ตรวจ"}]},
        ]}

    # ---- the site and the pages of the staff
    M.screens += [
        page("portal-home", "เว็บไซต์ หน้าแรก",
             row(block("hero", 12, look="search", motif="city", title="ติดต่อหน่วยงานได้จากที่นี่", text="ร้องเรียน เสนอแนะ ขอข้อมูลข่าวสาร หรือนัดหมาย โดยไม่ต้องสมัครบัญชี"), ground="tint", width="full", space="large"),
             row(block("services", 12, look="list", title="บริการที่ยื่นได้")),
             row(block("codebox", 12, title="ติดตามเรื่องที่ยื่นไว้", text="กรอกรหัสที่ได้รับตอนยื่น เพื่อดูความคืบหน้าและอ่านหนังสือตอบ"), ground="tint", space="small"),
             row(block("steps", 12, title="ยื่นแล้วเกิดอะไรขึ้น", items=[
                 {"title": "ยื่นเรื่อง", "text": "กรอกแบบฟอร์มและเก็บรหัสติดตามไว้"}, {"title": "เจ้าหน้าที่ตรวจ", "text": "หากข้อมูลไม่พอ เจ้าหน้าที่จะถามในหน้าติดตาม"},
                 {"title": "ได้รับคำตอบ", "text": "อ่านหนังสือตอบได้จากหน้าติดตาม"}])),
             row(block("figures", 12, title="ผลการให้บริการในหนึ่งปี", items=[
                 {"ref": CMP, "count": "received", "title": "เรื่องร้องเรียนและเสนอแนะ"}, {"ref": INFO, "count": "received", "title": "คำขอข้อมูลข่าวสาร"}, {"ref": CMP, "count": "days", "title": "เวลาที่ใช้ตอบเรื่องร้องเรียน"}]), ground="tint"),
             row(block("news", 12, title="ข่าวและประกาศ", count=4)),
             row(block("faq", 12, title="คำถามที่พบบ่อย", items=[
                 {"title": "ทำรหัสติดตามหาย ทำอย่างไร", "text": "ติดต่อหน่วยงานตามช่องทางด้านล่าง พร้อมบอกเลขที่เรื่องหรือชื่อผู้ยื่น"},
                 {"title": "ขอข้อมูลข่าวสารต้องบอกเหตุผลหรือไม่", "text": "ไม่ต้อง บอกเพียงข้อมูลที่ต้องการให้ชัดพอที่เจ้าหน้าที่จะค้นพบ"},
                 {"title": "ขอปกปิดชื่อได้หรือไม่", "text": "ได้ เลือกในแบบร้องเรียน เจ้าหน้าที่ที่รับเรื่องยังเห็นชื่อเพื่อติดต่อกลับ แต่จะไม่บอกผู้ที่ถูกกล่าวถึง"}])),
             row(block("contact", 12, title="ติดต่อเรา"), ground="tint")),
        page("portal-about", "เว็บไซต์ เกี่ยวกับหน่วยงาน",
             row(block("heading", 12, title="เกี่ยวกับหน่วยงาน", text="[เขียนแนะนำหน่วยงานหนึ่งถึงสองประโยค]"), ground="tint"),
             row(block("markdown", 12, text="## หน้าที่ของหน่วยงาน\n\n- [ภารกิจหลัก]\n- [กลุ่มผู้รับบริการ]\n\n## สิทธิในการขอข้อมูลข่าวสาร\n\nทุกคนขอดูข้อมูลข่าวสารของราชการได้ตามพระราชบัญญัติข้อมูลข่าวสารของราชการ พ.ศ. 2540 "
                                              "หากหน่วยงานไม่เปิดเผย ผู้ขอมีสิทธิอุทธรณ์ภายใน 15 วันนับแต่วันที่ได้รับแจ้ง"), width="text"),
             row(block("contact", 12, title="มาที่สำนักงาน"), ground="tint")),
        page("portal-desk", "หน้างานเจ้าหน้าที่บริการประชาชน",
             row(block("greeting")), row(block("worklist")),
             row(block("list", 12, ref="portal_open", title="เรื่องที่ยังไม่เสร็จ")), row(block("list", 12, ref="portal_visits_next", title="นัดหมายที่จะถึง"))),
    ]
    STAFF = [OFFICER, HEAD]
    work, look = T("งาน", "Work"), T("ข้อมูลและรายงาน", "Figures and reports")
    rules = [{"role": OFFICER, "create": True, "see": "all", "manage": True}, {"role": HEAD, "create": True, "see": "all", "manage": True}]

    def service(th, en, about_th, about_en, days):
        return {"title": T(th, en), "intro": T(about_th, about_en), "days": days, "email": "person_email", "name": "person_name"}

    M.app = {
        "name": T("บริการประชาชน", "Public services"), "description": "เว็บไซต์รับเรื่องจากประชาชน และงานของเจ้าหน้าที่ที่ตอบ",
        "parts": [
            {"process": CMP, "prefix": "CMP", "rules": rules, "public": service("ร้องเรียนหรือเสนอแนะ", "Complaints and suggestions",
             "สำหรับผู้ที่ต้องการร้องเรียน เสนอแนะ หรือชมเชยการทำงานของหน่วยงาน เตรียมวันที่ สถานที่ และภาพถ่ายหากมี", "For anybody who wants to complain about, praise or improve our work. Have the date, the place and pictures at hand if you can.", 10)},
            {"process": INFO, "prefix": "INF", "rules": rules, "public": service("ขอข้อมูลข่าวสารของราชการ", "Ask for official information",
             "ขอดูหรือขอสำเนาข้อมูลของหน่วยงาน ไม่ต้องบอกเหตุผล บอกชื่อเอกสารหรือช่วงเวลาให้ชัดที่สุดเท่าที่ทราบ", "See or get a copy of information we hold. You need not say why. Describe the document or the period as well as you can.", 15)},
            {"process": BOOK, "prefix": "APT", "rules": rules, "public": service("นัดหมาย", "Book a visit",
             "เลือกวันและช่วงเวลาที่สะดวก เจ้าหน้าที่จะยืนยันเวลาและสถานที่ให้", "Choose a day and a time that suit you. An officer confirms the time and the place.", 2)},
        ],
        "roles": [{"key": OFFICER, "name": T("เจ้าหน้าที่บริการประชาชน", "Public service officer"), "roles": [OFFICER]}, {"key": HEAD, "name": T("หัวหน้างานบริการประชาชน", "Head of public services"), "roles": [HEAD]}],
        "homes": [{"kind": "page", "ref": "portal-desk"}],
        "menu": [
            menu("home", "หน้าแรก", "Home", "home"),
            menu("work", "งานที่รอฉัน", "Work waiting for me", "work", group=work),
            menu("open", "เรื่องที่ยังไม่เสร็จ", "Open cases", "list", "portal_open", group=work, count="own"),
            menu("complaints", "ร้องเรียนและเสนอแนะ", "Complaints and suggestions", "list", "portal_complaints", group=work),
            menu("info", "คำขอข้อมูลข่าวสาร", "Requests for information", "list", "portal_infos", group=work),
            menu("visits", "นัดหมายที่จะถึง", "Coming visits", "list", "portal_visits_next", group=work),
            menu("new-complaint", "รับเรื่องแทนผู้มาติดต่อ", "Take a complaint at the counter", "new", CMP, group=T("รับเรื่องที่สำนักงาน", "At the counter")),
            menu("new-info", "รับคำขอข้อมูลที่สำนักงาน", "Take a request for information", "new", INFO, group=T("รับเรื่องที่สำนักงาน", "At the counter")),
            menu("new-visit", "บันทึกนัดหมาย", "Book a visit for somebody", "new", BOOK, group=T("รับเรื่องที่สำนักงาน", "At the counter")),
            menu("figures", "สถิติบริการ", "Figures", "dashboard", "portal-overview", group=look),
            menu("yearly", "รายงานผลการให้บริการ", "Service report", "report", "portal-yearly", group=look),
            menu("news", "ข่าวและประกาศ", "News", "news", group=look),
        ],
        "lists": [
            {"id": "portal_open", "name": "เรื่องที่ยังไม่เสร็จ", "nameEn": "Open cases", "scope": "all", "roles": STAFF, "columns": ["number", "title", "caseType", "step", "assignee", "createdAt", "dueAt"],
             "filters": [eq("status", "running")], "sortBy": "dueAt"},
            {"id": "portal_complaints", "name": "ร้องเรียนและเสนอแนะ", "nameEn": "Complaints and suggestions", "scope": "all", "roles": STAFF, "columns": ["number", "title", "data.matter_kind", "data.topic", "data.outcome", "stage", "createdAt"],
             "filters": [eq("processKey", CMP)], "sortBy": "createdAt", "sortDesc": True},
            {"id": "portal_infos", "name": "คำขอข้อมูลข่าวสาร", "nameEn": "Requests for information", "scope": "all", "roles": STAFF, "columns": ["number", "title", "data.info_form", "data.info_result", "stage", "createdAt"],
             "filters": [eq("processKey", INFO)], "sortBy": "createdAt", "sortDesc": True},
            {"id": "portal_visits_next", "name": "นัดหมายที่จะถึง", "nameEn": "Coming visits", "scope": "all", "roles": STAFF, "columns": ["number", "data.visit_topic", "data.person_name", "data.visit_people", "data.meet_date", "data.meet_time", "data.meet_place", "stage"],
             "filters": [eq("processKey", BOOK), eq("status", "running")], "sortBy": "data.meet_date"},
        ],
        "notice": b.notice(("รับเรื่อง ตอบ และติดต่อกลับ", "take up your case, answer it and get back to you")),
        "site": {
            "on": True, "title": T("บริการประชาชน [ชื่อหน่วยงาน]", "Public services of [name of the organisation]"), "tagline": T("ยื่นเรื่องและติดตามได้ทุกวัน", "Send in and follow your case any day"),
            "home": "portal-home", "pages": [{"key": "portal-about", "title": T("เกี่ยวกับหน่วยงาน", "About us")}],
            "menu": [{"label": T("หน้าแรก", "Home"), "kind": "home"}, {"label": T("บริการ", "Services"), "kind": "services"}, {"label": T("ติดตามเรื่อง", "Follow a case"), "kind": "track"},
                     {"label": T("ข่าว", "News"), "kind": "news"}, {"label": T("เกี่ยวกับหน่วยงาน", "About us"), "kind": "page", "to": "portal-about"}],
            "accounts": "none", "staff": True,
            "contact": {"address": T("[ที่อยู่หน่วยงาน]", "[address of the organisation]"), "phone": "", "email": "", "hours": T("วันจันทร์ถึงศุกร์ 08:30-16:30 น. เว้นวันหยุดราชการ", "Monday to Friday 08:30-16:30, except public holidays")},
        },
    }
    return M
