"""The register of documents: taking in, changing, borrowing."""

REG, HEAD = "filehub-registrar", "filehub-head"
DOC, SECRET, CHANGE, BORROW = "filehub-document", "filehub-restricted", "filehub-change", "filehub-borrow"
SECRET_CLASSES = [("secret", "ลับ"), ("very", "ลับมาก"), ("top", "ลับที่สุด")]


def make(b):
    T, F, text, area, date, number, choice, pick, file = b.T, b.F, b.text, b.area, b.date, b.number, b.choice, b.pick, b.file
    section, stage, step, rule, eq, cond, ms, menu, row, block, page = (
        b.section, b.stage, b.step, b.rule, b.eq, b.cond, b.m, b.menu, b.row, b.block, b.page)
    M = b.Module(
        "filehub", 25,
        T("ทะเบียนเอกสาร", "Register of documents"),
        T("รับเอกสารเข้าทะเบียนพร้อมประเภท เจ้าของ ชั้นความลับ และอายุการเก็บ ทบทวนตามรอบ ขอแก้ไขหรือถอนออก และขอยืมหรือขออ่านเอกสารลับโดยมีผู้อนุมัติและวันคืน",
          "Documents are taken into a register with their type, owner, class of secrecy and how long they are kept, reviewed from time to time, changed or withdrawn on request, and secret ones are borrowed or read with an approval and a day to give them back."),
        T("แพลตฟอร์มเก็บไฟล์ให้อยู่แล้ว ทั้งรุ่นของไฟล์ ชั้นการเข้าถึง การตรวจไวรัส การระงับการลบ อายุการเก็บของแต่ละประเภทเรื่อง และหน้าเอกสารที่ค้นไฟล์ได้ทุกเรื่อง โมดูลนี้เพิ่มทะเบียนและงานของนายทะเบียนรอบไฟล์เหล่านั้น",
          "The platform already keeps files: versions, classes of access, virus check, holds against deletion, how long each case type is kept, and a documents page that searches the files of all cases. This module adds the register and the registrar's work around them."),
        T("เอกสารลับใช้ประเภทเรื่องแยก เพราะสิทธิ์เห็นกำหนดตามประเภทเรื่อง คำขอแก้ไขที่อนุมัติแล้วไม่เปลี่ยนทะเบียนให้เอง นายทะเบียนต้องแก้ในทะเบียน การยืมไม่เปิดสิทธิ์อ่านไฟล์ในระบบชั่วคราว จึงเป็นการอ่านที่งานทะเบียนหรือยืมต้นฉบับ และกำหนดคืนไม่เกิน 15 วัน เอกสารชั้นลับที่สุดควรตรวจข้อกำหนดของหน่วยงานก่อนแนบไฟล์",
          "Secret documents are a case type of their own, because rights to see are given by case type. An approved change does not alter the register by itself: the registrar does it. Borrowing does not open a file in the system for a time: people read at the registry or borrow the original, for 15 days at most. Check the rules of the organisation before attaching a file of the highest class."))

    M.list("filehub_types", "ประเภทเอกสาร", "อายุการเก็บเป็นตัวอย่าง ให้แก้ตามตารางกำหนดอายุการเก็บเอกสารของหน่วยงาน", [
        ("order", "คำสั่ง ประกาศ และระเบียบ", {"keep_years": 10}), ("contract", "สัญญาและข้อตกลง", {"keep_years": 10}),
        ("minutes", "รายงานการประชุม", {"keep_years": 10}), ("manual", "คู่มือและแนวปฏิบัติ", {"keep_years": 5}),
        ("letter", "หนังสือโต้ตอบ", {"keep_years": 10}), ("finance", "เอกสารการเงินและพัสดุ", {"keep_years": 10}),
        ("report", "รายงานและผลการศึกษา", {"keep_years": 10}), ("other", "อื่น ๆ", {"keep_years": 10}),
    ], columns=[{"key": "keep_years", "name": "เก็บไว้กี่ปี", "type": "number"}])

    def facts(secret):
        fs = [
            section("s_doc", "เอกสาร"),
            text("doc_title", "ชื่อเอกสาร", True, minLen=3),
            pick("doc_type", "ประเภทเอกสาร", "filehub_types", fill={"keep_years": "keep_years"}, width=6),
            number("keep_years", "อายุการเก็บตามประเภท (ปี)", readOnly=True),
            text("doc_no", "เลขที่เอกสาร", width=6, maxLen=60, help="เช่น คำสั่งที่ 12/2569 เว้นว่างได้"),
            date("doc_date", "วันที่ของเอกสาร", True, notAfter="today"),
            F("owner_org", "หน่วยงานเจ้าของ", "org", True, first="org.code", width=6),
            text("owner_name", "ผู้รับผิดชอบเอกสาร", True, first="person.name", width=6, maxLen=120),
            area("doc_summary", "เนื้อหาโดยย่อ", True, minLen=10, maxLen=1000, help="ใช้ค้นหาในทะเบียน" + (" อย่าเขียนเนื้อหาที่เป็นความลับ" if secret else "")),
            section("s_class", "ชั้นของเอกสารและไฟล์"),
        ]
        if secret:
            fs += [choice("secret_class", "ชั้นความลับ", SECRET_CLASSES),
                   area("secret_reason", "เหตุผลที่กำหนดชั้นความลับ", True, minLen=10),
                   text("paper_place", "ที่เก็บต้นฉบับ", True, help="เช่น ตู้นิรภัย ห้องทะเบียน ชั้น 2"),
                   file("secret_file", "ไฟล์เอกสาร", help="แนบเมื่อหน่วยงานอนุญาตให้เก็บเอกสารชั้นนี้ในระบบ ผู้เห็นได้คือผู้ส่ง นายทะเบียน และผู้อนุมัติ")]
        else:
            fs += [choice("open_class", "ใครอ่านได้", [("inside", "ใช้ภายในหน่วยงาน"), ("public", "เผยแพร่ต่อประชาชนได้")], help="เอกสารลับให้ใช้แบบขึ้นทะเบียนเอกสารลับ"),
                   file("doc_file", "ไฟล์เอกสาร", True)]
        return fs

    M.form("filehub-submit", "ส่งเอกสารขึ้นทะเบียน", facts(False))
    M.form("filehub-submit-restricted", "ส่งเอกสารลับขึ้นทะเบียน", facts(True))
    M.form("filehub-check", "ตรวจและลงทะเบียน", [
        text("register_no", "เลขทะเบียน", width=6, maxLen=40, help="กรอกเมื่อรับ ตามบัญชีของงานทะเบียน เช่น ทบ. 15/2569"),
        date("register_date", "วันที่ลงทะเบียน", default="today", notAfter="today"),
        date("keep_until", "เก็บถึงวันที่", notBefore="today", help="กรอกเมื่อรับ นับจากวันที่ของเอกสารตามอายุการเก็บของประเภท"),
        date("next_review", "ทบทวนครั้งแรกวันที่", notBefore="today", help="กรอกเมื่อรับ หลังจากนั้นทบทวนทุก 12 เดือน"),
        area("check_note", "บันทึกของนายทะเบียน"),
        area("refuse_reason", "เหตุผลที่ไม่รับ", help="กรอกเมื่อไม่รับขึ้นทะเบียน"),
    ])
    M.form("filehub-approve", "อนุมัติขึ้นทะเบียน", [area("approve_note", "ความเห็นของผู้อนุมัติ", help="กรอกเมื่อไม่อนุมัติ หรือมีเงื่อนไข")])
    M.form("filehub-review", "ทบทวนเอกสาร", [
        choice("review_result", "ผลการทบทวน", [("keep", "ใช้ต่อได้ตามเดิม"), ("change", "ต้องแก้ไข"), ("withdraw", "ควรถอนออกจากทะเบียน")]),
        area("review_note", "บันทึกการทบทวน", help="หากต้องแก้ไขหรือถอน ให้เปิดคำขอแก้ไขหรือถอนเอกสารต่อ"),
    ])
    M.form("filehub-end", "สิ้นอายุการเก็บ", [
        choice("end_action", "ดำเนินการกับเอกสาร", [("destroy", "ทำลายตามระเบียบ"), ("archive", "ส่งหอจดหมายเหตุแห่งชาติ"), ("keep", "เก็บต่อนอกทะเบียนนี้")]),
        text("end_order", "เลขที่หนังสือหรือคำสั่งอนุมัติ", True, width=6),
        date("end_date", "วันที่ดำเนินการ", True, default="today", notAfter="today"),
        area("end_note", "บันทึก"),
    ])
    M.form("filehub-correct", "แก้ไขรายการในทะเบียน", [
        text("doc_title", "ชื่อเอกสาร", True, minLen=3), text("register_no", "เลขทะเบียน", True, width=6, maxLen=40),
        text("owner_name", "ผู้รับผิดชอบเอกสาร", True, width=6, maxLen=120),
        date("keep_until", "เก็บถึงวันที่", True),
        area("correct_reason", "แก้ไขเพราะเหตุใด", True, help="ระบุเลขที่คำขอแก้ไข หากมี"),
    ])
    M.form("filehub-replace", "เปลี่ยนไฟล์เป็นฉบับใหม่", [
        file("doc_file", "ไฟล์เอกสาร", True, help="ไฟล์เดิมยังอยู่ในเอกสารของเรื่องนี้"),
        area("replace_reason", "เปลี่ยนเพราะเหตุใด", True, help="ระบุเลขที่คำขอแก้ไข หากมี")])
    M.form("filehub-withdraw", "ถอนออกจากทะเบียน", [
        text("withdraw_order", "เลขที่คำขอหรือหนังสืออนุมัติ", True, width=6),
        area("withdraw_reason", "เหตุผลที่ถอน", True), text("replaced_by", "เอกสารที่ใช้แทน")])

    def register(key, name, prefix, form, cls):
        acts = [{"key": "correct", "label": "แก้ไขรายการในทะเบียน", "kind": "update", "formKey": "filehub-correct", "stages": ["in-use"], "roles": [REG]}]
        if form == "filehub-submit":
            acts.append({"key": "replace-file", "label": "เปลี่ยนไฟล์เป็นฉบับใหม่", "kind": "update", "formKey": "filehub-replace", "stages": ["in-use"], "roles": [REG]})
        acts.append({"key": "withdraw", "label": "ถอนออกจากทะเบียน", "kind": "stage", "target": "withdrawn", "formKey": "filehub-withdraw",
                     "stages": ["in-use"], "roles": [REG], "confirm": True})
        M.case_type(
            key, name, prefix,
            [
                stage("submit", "ส่งเอกสาร", step("submit", "กรอกข้อมูลเอกสาร", form=form, doer="requester"), color="1"),
                stage("check", "ตรวจ", step("check", "ตรวจและลงทะเบียน", "approval", REG, "filehub-check", sla="P3D", decisionField="checked",
                                            sendBack="submit", onReject="not-registered"), color="2"),
                stage("approve", "อนุมัติ", step("approve", "อนุมัติขึ้นทะเบียน", "approval", HEAD, "filehub-approve", sla="P3D", decisionField="approved",
                                                 sendBack="check", onReject="not-registered", notSame=["requester"]), color="3"),
                stage("in-use", "อยู่ในทะเบียน",
                      step("review", "ทบทวนเอกสารตามรอบ", role=REG, form="filehub-review",
                           repeat={"every": 12, "unit": "month", "times": 10, "from": "next_review", "within": 30}), color="5"),
                stage("end-of-life", "สิ้นอายุการเก็บ", step("finish", "ดำเนินการเมื่อสิ้นอายุการเก็บ", role=REG, form="filehub-end", sla="P60D"), color="6"),
                stage("not-registered", "ไม่รับขึ้นทะเบียน", kind="alternate"),
                stage("withdrawn", "ถอนออกจากทะเบียนแล้ว", kind="alternate"),
                stage("ended", "สิ้นสุดในทะเบียน", kind="resolution", color="8"),
            ],
            office={"doc_title": {"searchable": True, "summary": True}, "doc_type": {"summary": True}, "doc_no": {"searchable": True},
                    "register_no": {"searchable": True, "summary": True}, cls: {"summary": True}, "owner_name": {"personal": "personal"}},
            extras={"check": {"goal": "P1D"}},
            titleFrom="doc_title",
            rules=[b.reason_when_no("checked", "refuse_reason", "กรอกเหตุผลที่ไม่รับขึ้นทะเบียน"),
                   b.filled_when_yes("checked", ["register_no", "register_date", "keep_until", "next_review"],
                                     "ก่อนรับขึ้นทะเบียน กรอกเลขทะเบียน วันที่ลงทะเบียน วันที่เก็บถึง และวันที่ทบทวนครั้งแรกให้ครบ"),
                   b.reason_when_no("approved", "approve_note", "กรอกเหตุผลที่ไม่อนุมัติ"),
                   rule("next_review != nil && keep_until != nil", "next_review <= keep_until", "วันทบทวนต้องไม่เกินวันสิ้นอายุการเก็บ")],
            reasons=["ไฟล์อ่านไม่ได้หรือไม่ครบหน้า", "ประเภทเอกสารไม่ถูกต้อง", "ชั้นของเอกสารไม่ถูกต้อง", "ไม่ระบุผู้รับผิดชอบ"],
            actions=acts,
            notices=[{"key": "registered", "when": "stage", "stage": "in-use", "to": [{"kind": "requester"}],
                      "subject": T("{{case.number}} ขึ้นทะเบียนแล้ว", "{{case.number}} is in the register"),
                      "body": T("เลขทะเบียน {{register_no}} เก็บถึง {{keep_until}}", "Register number {{register_no}}, kept until {{keep_until}}")}],
        )

    register(DOC, "ขึ้นทะเบียนเอกสาร", "DOC", "filehub-submit", "open_class")
    register(SECRET, "ขึ้นทะเบียนเอกสารลับ", "DOCS", "filehub-submit-restricted", "secret_class")

    # ---- asking for a change
    M.form("filehub-change-ask", "ขอแก้ไขหรือถอนเอกสาร", [
        F("register_doc", "เอกสารในทะเบียน", "case", True, process=DOC, copy={"doc_title": "changed_title", "register_no": "changed_no"}),
        text("changed_title", "ชื่อเอกสาร", readOnly=True, width=6), text("changed_no", "เลขทะเบียน", readOnly=True, width=6),
        choice("change_kind", "ต้องการ", [("edit", "แก้ไขข้อมูลในทะเบียน"), ("new", "ใช้ไฟล์ฉบับใหม่แทน"), ("withdraw", "ถอนออกจากทะเบียน")]),
        area("change_reason", "เหตุผลและสิ่งที่ต้องการแก้ไข", True, minLen=10),
        b.when(file("new_file", "ไฟล์ฉบับใหม่", True), "change_kind", "new"),
        date("wanted_date", "ต้องการให้มีผลภายในวันที่", notBefore="today"),
    ])
    M.form("filehub-change-check", "ตรวจคำขอ", [
        area("change_opinion", "ความเห็นของนายทะเบียน", True, help="มีใครใช้เอกสารนี้อยู่ และกระทบเอกสารอื่นหรือไม่"),
        area("change_refuse", "เหตุผลที่ไม่รับคำขอ", help="กรอกเมื่อไม่รับ")])
    M.form("filehub-change-approve", "อนุมัติการแก้ไข", [area("change_note", "ความเห็นของผู้อนุมัติ", help="กรอกเมื่อไม่อนุมัติ")])
    M.form("filehub-change-done", "บันทึกในทะเบียนแล้ว", [
        F("register_doc", "เอกสารในทะเบียน", "display"),
        F("changed_done", "ข้าพเจ้าแก้ไขหรือถอนรายการนี้ในทะเบียนแล้ว", "checkbox", True, help="เปิดเรื่องของเอกสาร แล้วใช้คำสั่งแก้ไขรายการ เปลี่ยนไฟล์ หรือถอนออกจากทะเบียน"),
        date("changed_date", "วันที่มีผล", True, default="today"), area("changed_note", "บันทึก")])
    M.case_type(
        CHANGE, "ขอแก้ไขหรือถอนเอกสาร", "DCR",
        [
            stage("ask", "ยื่นคำขอ", step("ask", "กรอกคำขอ", form="filehub-change-ask", doer="requester"), color="1"),
            stage("consider", "พิจารณา",
                  step("examine", "ตรวจคำขอ", "approval", REG, "filehub-change-check", sla="P3D", decisionField="examined", sendBack="ask", onReject="refused"),
                  step("allow", "อนุมัติการแก้ไข", "approval", HEAD, "filehub-change-approve", sla="P3D", decisionField="allowed", sendBack="examine", onReject="refused", notSame=["requester"]), color="2"),
            stage("carry-out", "แก้ในทะเบียน", step("record", "แก้ไขหรือถอนในทะเบียน", role=REG, form="filehub-change-done", sla="P2D"), color="3"),
            stage("refused", "ไม่อนุมัติ", kind="alternate"),
            stage("done", "ดำเนินการแล้ว", kind="resolution", color="5"),
        ],
        office={"changed_title": {"searchable": True, "summary": True}, "change_kind": {"summary": True}},
        titleFrom="changed_title",
        rules=[b.reason_when_no("examined", "change_refuse", "กรอกเหตุผลที่ไม่รับคำขอ"), b.reason_when_no("allowed", "change_note", "กรอกเหตุผลที่ไม่อนุมัติ"),
               rule("changed_done != nil", "changed_done == true", "แก้ไขหรือถอนในทะเบียนก่อน แล้วทำเครื่องหมายว่าทำแล้ว")],
        reasons=["เหตุผลไม่ชัดเจน", "เลือกเอกสารไม่ถูกต้อง", "ไฟล์ฉบับใหม่ไม่ครบ"],
    )

    # ---- borrowing and reading
    M.form("filehub-borrow-ask", "ขอยืมหรือขออ่านเอกสารลับ", [
        text("wanted_title", "เอกสารที่ต้องการ", True, minLen=3, help="ชื่อหรือเลขที่เท่าที่ทราบ นายทะเบียนจะค้นให้"),
        area("purpose", "ใช้เพื่อ", True, minLen=10),
        choice("borrow_how", "ต้องการ", [("read", "อ่านที่งานทะเบียน"), ("take", "ยืมต้นฉบับ")]),
        date("from_date", "ตั้งแต่วันที่", True, notBefore="today"), date("until_date", "ถึงวันที่", True, notBefore="=from_date", help="ไม่เกิน 15 วัน"),
        text("borrower_phone", "เบอร์โทรที่ติดต่อได้", True, first="person.phone", width=6, pattern="^[0-9+() -]{4,20}$", message="กรอกเป็นตัวเลข เช่น 02 123 4567 หรือเบอร์ภายใน 4 หลัก"),
    ])
    M.form("filehub-borrow-check", "ตรวจเอกสารและสิทธิ์", [
        F("borrowed_doc", "เอกสารในทะเบียนเอกสารลับ", "case", process=SECRET, help="เลือกเมื่อรับคำขอ", copy={"register_no": "borrowed_no", "secret_class": "borrowed_class"}),
        text("borrowed_no", "เลขทะเบียน", readOnly=True, width=6), F("borrowed_class", "ชั้นความลับ", "select", readOnly=True, width=6, options=[{"value": v, "label": l} for v, l in SECRET_CLASSES]),
        choice("need_to_know", "ผู้ขอจำเป็นต้องทราบเพื่องานในหน้าที่หรือไม่", [("yes", "จำเป็น"), ("no", "ไม่จำเป็น"), ("unsure", "ให้ผู้อนุมัติพิจารณา")]),
        area("borrow_opinion", "ความเห็นของนายทะเบียน"), area("borrow_refuse", "เหตุผลที่ไม่รับคำขอ", help="กรอกเมื่อไม่รับ")])
    M.form("filehub-borrow-approve", "อนุมัติให้ยืมหรืออ่าน", [
        date("granted_until", "ให้ถึงวันที่", notBefore="=from_date", help="กรอกเมื่ออนุมัติ ไม่เกินวันที่ขอ"),
        area("borrow_note", "เงื่อนไขหรือเหตุผล", help="กรอกเมื่อไม่อนุมัติ หรือมีเงื่อนไข")])
    M.form("filehub-borrow-hand", "มอบเอกสาร", [
        date("handed_date", "วันที่มอบ", True, default="today", notAfter="today"),
        F("identity_seen", "ตรวจบัตรเจ้าหน้าที่ของผู้รับแล้ว", "checkbox", True), number("handed_pages", "จำนวนหน้า", True, min=1, max=100000),
        area("handed_note", "สภาพเอกสารและบันทึก")])
    M.form("filehub-borrow-back", "รับคืนเอกสาร", [
        date("back_date", "วันที่คืนหรืออ่านเสร็จ", True, default="today", notAfter="today", notBefore="=handed_date"),
        choice("back_state", "สภาพเมื่อรับคืน", [("whole", "ครบถ้วน"), ("missing", "ไม่ครบหรือชำรุด")]),
        b.when(area("back_problem", "สิ่งที่ขาดหรือชำรุด และการดำเนินการ", True), "back_state", "missing")])
    M.form("filehub-borrow-extend", "เปลี่ยนวันคืน", [date("granted_until", "ให้ถึงวันที่", True, notBefore="today"), area("extend_reason", "เหตุผล", True)])
    M.case_type(
        BORROW, "ขอยืมหรือขออ่านเอกสารลับ", "DBR",
        [
            stage("ask", "ยื่นคำขอ", step("ask", "กรอกคำขอ", form="filehub-borrow-ask", doer="requester"), color="1"),
            stage("consider", "พิจารณา",
                  step("examine", "ตรวจเอกสารและสิทธิ์", "approval", REG, "filehub-borrow-check", sla="P1D", decisionField="examined", sendBack="ask", onReject="refused"),
                  step("allow", "อนุมัติให้ยืมหรืออ่าน", "approval", HEAD, "filehub-borrow-approve", sla="P2D", decisionField="allowed", sendBack="examine", onReject="refused", notSame=["requester", "previous"]), color="2"),
            stage("out", "อยู่กับผู้ยืม",
                  step("hand-over", "มอบเอกสาร", role=REG, form="filehub-borrow-hand", sla="P2D"),
                  step("give-back", "รับคืนเอกสาร", role=REG, form="filehub-borrow-back", sla="P15D"), color="3"),
            stage("refused", "ไม่อนุมัติ", kind="alternate"),
            stage("returned", "คืนแล้ว", kind="resolution", color="5"),
        ],
        extras={"give-back": {"goal": "P12D", "escalate": [
            {"at": "goal", "do": "notify", "target": "requester"},
            {"at": "deadline", "do": "notify", "target": "role:" + HEAD},
            {"at": "deadline", "do": "notify", "target": "requester", "wait": "P1D", "every": "P1D", "times": 10}]}},
        office={"wanted_title": {"summary": True}, "granted_until": {"summary": True}, "borrower_phone": {"personal": "personal"}},
        titleFrom="wanted_title",
        rules=[b.reason_when_no("examined", "borrow_refuse", "กรอกเหตุผลที่ไม่รับคำขอ"), b.reason_when_no("allowed", "borrow_note", "กรอกเหตุผลที่ไม่อนุมัติ"),
               b.filled_when_yes("examined", ["borrowed_doc"], "เลือกเอกสารในทะเบียนก่อนรับคำขอ"),
               b.filled_when_yes("allowed", ["granted_until"], "กรอกวันที่ให้ถึงก่อนอนุมัติ"),
               rule("identity_seen != nil", "identity_seen == true", "ตรวจบัตรเจ้าหน้าที่ของผู้รับก่อนมอบเอกสาร"),
               rule("from_date != nil && until_date != nil", "daysBetween(from_date, until_date) <= 15", "ขอได้ไม่เกิน 15 วัน"),
               rule("granted_until != nil && until_date != nil && extend_reason == nil", "granted_until <= until_date", "วันที่ให้ถึงต้องไม่เกินวันที่ขอ")],
        reasons=["ไม่พบเอกสารตามที่ระบุ", "เหตุผลความจำเป็นไม่ชัดเจน"],
        actions=[{"key": "extend", "label": "เปลี่ยนวันคืน", "kind": "update", "formKey": "filehub-borrow-extend", "stages": ["out"], "roles": [HEAD]}],
        letters=[{"key": "filehub-receipt", "name": "ใบยืมเอกสาร", "stages": ["out", "returned"], "roles": [REG],
                  "body": "## ใบยืมเอกสาร\n\n{{org.name}}\n\nเลขที่คำขอ {{case.number}} วันที่ {{letter.date}}\n\n- เลขทะเบียนเอกสาร {{borrowed_no}} ชั้น {{borrowed_class}}\n"
                          "- ใช้เพื่อ {{purpose}}\n- มอบเมื่อ {{handed_date}} จำนวน {{handed_pages}} หน้า\n- กำหนดคืน {{granted_until}}\n\nผู้รับต้องรักษาเอกสาร ไม่ทำสำเนา และไม่ให้ผู้อื่นอ่าน\n\nผู้มอบ {{letter.by}}"}],
        notices=[{"key": "allowed", "when": "yes", "step": "allow", "to": [{"kind": "requester"}],
                  "subject": T("{{case.number}} อนุมัติแล้ว", "{{case.number}} was approved"),
                  "body": T("ติดต่องานทะเบียนเพื่อรับหรืออ่านเอกสาร ใช้ได้ถึง {{granted_until}}", "Go to the registry to read or collect the document. It is yours until {{granted_until}}.")}],
    )

    # ---- figures
    use = eq("stage", "in-use")
    M.dashboards["filehub-overview"] = {
        "name": "ภาพรวมทะเบียนเอกสาร", "days": 365, "roles": [REG, HEAD], "widgets": [
            {"type": "chart", "title": "เอกสารในทะเบียน ตามประเภท", "w": 6, "chart": "bars", "process": DOC, "dateField": "any", "groupBy": "data.doc_type", "where": [use], "measures": [ms("เอกสาร")]},
            {"type": "chart", "title": "เอกสารลับในทะเบียน ตามชั้น", "w": 6, "chart": "table", "process": SECRET, "dateField": "any", "groupBy": "data.secret_class", "where": [use], "measures": [ms("เอกสาร")]},
            {"type": "chart", "title": "งานที่รอ ตามขั้นตอนและกำหนดเวลา", "w": 6, "chart": "stacked", "source": "work", "dateField": "open", "groupBy": "step", "splitBy": "sla", "where": [cond("processKey", "in", [DOC, SECRET, CHANGE, BORROW])], "measures": [ms("งาน")]},
            {"type": "chart", "title": "คำขอแก้ไขและถอน ตามผล", "w": 6, "chart": "table", "process": CHANGE, "groupBy": "data.change_kind", "splitBy": "stage", "measures": [ms("คำขอ")]},
            {"type": "cases", "title": "เอกสารที่ถึงกำหนดทบทวน", "w": 12, "process": DOC, "dateField": "any", "where": [use, cond("data.next_review", "lte", "today")],
             "columns": ["number", "title", "data.register_no", "data.doc_type", "data.next_review", "data.keep_until"], "sort": "data.next_review", "limit": 20},
            {"type": "cases", "title": "เอกสารลับที่ยังไม่คืน", "w": 12, "process": BORROW, "dateField": "any", "where": [eq("stage", "out")],
             "columns": ["number", "data.borrowed_no", "createdBy", "data.handed_date", "data.granted_until"], "sort": "data.granted_until", "limit": 20},
        ]}
    M.reports["filehub-register"] = {
        "name": "รายงานทะเบียนเอกสารประจำปี", "description": "จำนวนเอกสารที่รับเข้า อยู่ในทะเบียน ถอนออก และการยืมเอกสารลับ", "kind": "document", "roles": [REG, HEAD],
        "head": {"unit": "งานทะเบียนเอกสาร"}, "from": "now-365d",
        "values": [{"id": "vin", "measure": ms("รับเข้า", process=DOC)}, {"id": "vsec", "measure": ms("ลับ", process=SECRET)}, {"id": "vout", "measure": ms("ถอน", process=DOC, where=[eq("stage", "withdrawn")])},
                   {"id": "vbor", "measure": ms("ยืม", process=BORROW)}],
        "blocks": [
            {"id": "h1", "type": "heading", "text": "รายงานทะเบียนเอกสาร"},
            {"id": "t1", "type": "text", "text": "ในช่วง {{period}} รับเอกสารทั่วไป {{vin}} รายการ เอกสารลับ {{vsec}} รายการ ถอนออกจากทะเบียน {{vout}} รายการ และมีคำขอยืมหรืออ่านเอกสารลับ {{vbor}} ครั้ง"},
            {"id": "h2", "type": "heading", "text": "เอกสารทั่วไปตามประเภทและสถานะ"},
            {"id": "d1", "type": "data", "data": {"type": "pivot", "title": "จำนวนเอกสาร", "process": DOC, "groupBy": "data.doc_type", "splitBy": "stage", "measures": [ms("เอกสาร")]}},
            {"id": "h3", "type": "heading", "text": "การยืมและการอ่านเอกสารลับ"},
            {"id": "d2", "type": "data", "data": {"type": "chart", "title": "คำขอตามผล", "chart": "table", "process": BORROW, "groupBy": "stage", "measures": [ms("คำขอ")]}},
            {"id": "sg", "type": "sign", "sign": [{"role": "นายทะเบียน"}, {"role": "ผู้อนุมัติ"}]},
        ]}

    M.screens += [
        page("filehub-home", "หน้าแรก ทะเบียนเอกสาร",
             row(block("greeting")), row(block("newCase")),
             row(block("list", 12, ref="filehub_public", title="เอกสารในทะเบียน"))),
        page("filehub-desk", "หน้างานนายทะเบียน",
             row(block("greeting")), row(block("worklist")),
             row(block("list", 12, ref="filehub_waiting", title="เอกสารที่รอขึ้นทะเบียน")),
             row(block("list", 12, ref="filehub_out", title="เอกสารลับที่ยังไม่คืน"))),
    ]
    STAFF = [REG, HEAD]
    work, look = T("งานทะเบียน", "Registry work"), T("ข้อมูลและรายงาน", "Figures and reports")
    see_all = [{"role": REG, "create": True, "see": "all", "manage": True}, {"role": HEAD, "create": True, "see": "all"}]
    M.app = {
        "name": T("ทะเบียนเอกสาร", "Register of documents"), "description": "ขึ้นทะเบียน ค้นหา ทบทวน และยืมเอกสารของหน่วยงาน",
        "parts": [
            {"process": DOC, "prefix": "DOC", "rules": [{"role": "*", "create": True, "see": "all"}, *see_all]},
            {"process": SECRET, "prefix": "DOCS", "rules": [{"role": "*", "create": True}, *see_all]},
            {"process": CHANGE, "prefix": "DCR", "rules": [{"role": "*", "create": True}, *see_all]},
            {"process": BORROW, "prefix": "DBR", "rules": [{"role": "*", "create": True}, *see_all]},
        ],
        "roles": [{"key": REG, "name": T("นายทะเบียนเอกสาร", "Registrar"), "roles": [REG]}, {"key": HEAD, "name": T("ผู้อนุมัติเอกสาร", "Approver of documents"), "roles": [HEAD]}],
        "homes": [{"roles": STAFF, "kind": "page", "ref": "filehub-desk"}, {"kind": "page", "ref": "filehub-home"}],
        "menu": [
            menu("home", "หน้าแรก", "Home", "home"),
            menu("register", "เอกสารในทะเบียน", "Documents in the register", "list", "filehub_public"),
            menu("mine", "คำขอของฉัน", "My requests", "list", "filehub_mine"),
            menu("submit", "ขึ้นทะเบียนเอกสาร", "Register a document", "new", DOC, group=T("ยื่นเรื่อง", "Ask for")),
            menu("submit-secret", "ขึ้นทะเบียนเอกสารลับ", "Register a secret document", "new", SECRET, group=T("ยื่นเรื่อง", "Ask for")),
            menu("change", "ขอแก้ไขหรือถอนเอกสาร", "Change or withdraw a document", "new", CHANGE, group=T("ยื่นเรื่อง", "Ask for")),
            menu("borrow", "ขอยืมหรืออ่านเอกสารลับ", "Borrow or read a secret document", "new", BORROW, group=T("ยื่นเรื่อง", "Ask for")),
            menu("work", "งานที่รอฉัน", "Work waiting for me", "work", roles=STAFF, group=work),
            menu("waiting", "เอกสารที่รอขึ้นทะเบียน", "Waiting to be registered", "list", "filehub_waiting", STAFF, work, "own"),
            menu("secret", "ทะเบียนเอกสารลับ", "Secret documents", "list", "filehub_secret", STAFF, work),
            menu("out", "เอกสารลับที่ยังไม่คืน", "Secret documents not returned", "list", "filehub_out", STAFF, work),
            menu("figures", "ภาพรวม", "Overview", "dashboard", "filehub-overview", STAFF, look),
            menu("yearly", "รายงานทะเบียนเอกสาร", "Register report", "report", "filehub-register", STAFF, look),
            menu("files", "ค้นหาไฟล์", "Search files", "documents", roles=STAFF, group=look),
        ],
        "lists": [
            {"id": "filehub_public", "name": "เอกสารในทะเบียน", "nameEn": "Documents in the register", "scope": "all", "columns": ["data.register_no", "title", "data.doc_type", "data.owner_org", "data.doc_date", "data.keep_until"],
             "filters": [eq("processKey", DOC), eq("stage", "in-use")], "sortBy": "data.register_no"},
            {"id": "filehub_mine", "name": "คำขอของฉัน", "nameEn": "My requests", "scope": "mine", "columns": ["number", "title", "caseType", "stage", "createdAt"], "filters": [], "sortBy": "createdAt", "sortDesc": True},
            {"id": "filehub_waiting", "name": "เอกสารที่รอขึ้นทะเบียน", "nameEn": "Waiting to be registered", "scope": "all", "roles": STAFF, "columns": ["number", "title", "caseType", "stage", "assignee", "dueAt"],
             "filters": [cond("processKey", "in", [DOC, SECRET]), cond("stage", "in", ["submit", "check", "approve"])], "sortBy": "dueAt"},
            {"id": "filehub_secret", "name": "ทะเบียนเอกสารลับ", "nameEn": "Secret documents", "scope": "all", "roles": STAFF, "columns": ["data.register_no", "title", "data.secret_class", "data.owner_org", "data.paper_place", "data.keep_until"],
             "filters": [eq("processKey", SECRET), eq("stage", "in-use")], "sortBy": "data.register_no"},
            {"id": "filehub_out", "name": "เอกสารลับที่ยังไม่คืน", "nameEn": "Secret documents not returned", "scope": "all", "roles": STAFF, "columns": ["number", "data.borrowed_no", "createdBy", "data.handed_date", "data.granted_until", "late"],
             "filters": [eq("processKey", BORROW), eq("stage", "out")], "sortBy": "data.granted_until"},
        ],
        "notice": b.notice(("จัดทำทะเบียนเอกสารและควบคุมการยืม", "keep the register of documents and control borrowing")),
    }
    return M
