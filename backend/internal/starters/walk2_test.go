package starters_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/starters"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The modules monitor, filehub and portal, walked to every end by people who
// hold nothing but the roles of the module.

var secondModules = []string{"monitor", "filehub", "portal"}

// The flows are what the stage editor makes of the stages beside them, so a
// module opens there like a case type somebody made by hand.
func TestSecondModulesAreMadeOfStages(t *testing.T) {
	for _, key := range secondModules {
		b, err := starters.Default.Bundle(key)
		if err != nil {
			t.Fatal(err)
		}
		if len(b.Warnings) > 0 {
			t.Errorf("%s: %v", key, b.Warnings)
		}
		for _, p := range b.Processes {
			if !strings.HasPrefix(p.Key, key+"-") {
				t.Errorf("%s: case type %s", key, p.Key)
			}
			if p.Model.Lifecycle == nil || p.Model.Lifecycle.Detached {
				t.Errorf("%s has no stages to edit", p.Key)
				continue
			}
			xml, m, _, err := app.GenerateBPMN(p.Key, p.Name, p.Model.Lifecycle)
			if err != nil {
				t.Fatalf("%s: %v", p.Key, err)
			}
			if xml != p.BPMN || !reflect.DeepEqual(m.Stages, p.Model.Stages) {
				t.Errorf("%s: the flow is not what its stages say; run build2.py again", p.Key)
			}
		}
		for _, f := range b.Forms {
			if !strings.HasPrefix(f.Key, key+"-") {
				t.Errorf("%s: form %s", key, f.Key)
			}
		}
		for _, f := range b.Screens {
			if !strings.HasPrefix(f.Key, key+"-") {
				t.Errorf("%s: page %s", key, f.Key)
			}
		}
	}
}

// Everything a module brought can be opened, asked, changed and saved again,
// the reports can be read, and a second import does no harm.
func TestSecondModulesCanBeChanged(t *testing.T) {
	for _, key := range secondModules {
		t.Run(key, func(t *testing.T) {
			k := begin(t, key)
			d, err := k.s.AppDetail(k.ctx, walkMaker, key)
			k.ok(err)
			for _, c := range d.Checks {
				// left to the organisation: who has the roles, and why it keeps personal data, and its own names in the texts
				if c.Level == "error" || !slices.Contains([]string{"role-empty", "no-purpose", "site-contact", "unfilled-notice", "unfilled-site", "unfilled-page"}, c.Code) {
					t.Errorf("app: %+v", c)
				}
			}
			ds, err := k.s.S.ListDashboards(k.ctx)
			k.ok(err)
			if len(ds) != 1 || len(ds[0].Widgets) < 5 || len(ds[0].Widgets) > 8 {
				t.Errorf("dashboards: %d", len(ds))
			}
			for _, d := range ds {
				for _, w := range d.Widgets {
					if _, err := k.s.Query(k.ctx, walkMaker, w, app.DashFilter{Days: d.Days}); err != nil {
						t.Errorf("%s: %v", w.Title, err)
					}
				}
				if _, err := k.s.SaveDashboard(k.ctx, walkMaker, d); err != nil {
					t.Errorf("%s: %v", d.Name, err)
				}
			}
			ps, err := k.s.S.ListScreens(k.ctx)
			k.ok(err)
			for _, p := range ps {
				if _, err := k.s.SaveScreen(k.ctx, walkMaker, *p); err != nil {
					t.Errorf("%s: %v", p.Name, err)
				}
			}
			b, err := starters.Default.Bundle(key)
			k.ok(err)
			if len(b.Reports) == 0 {
				t.Error("no report")
			}
			for _, r := range b.Reports {
				doc, err := k.s.RunReportDoc(k.ctx, walkMaker, &r, nil)
				k.ok(err)
				for _, x := range doc.Blocks {
					if x.Err != "" {
						t.Errorf("%s, %s: %s %s", r.Name, x.ID, x.Err, x.Text)
					}
				}
			}
			if _, err := importer.Commit(k.ctx, k.s, walkMaker, b, key); err != nil {
				t.Errorf("again: %v", err)
			}

			// taken out as a file and brought into another organisation, nothing stays behind
			was, err := k.s.S.GetApp(k.ctx, key)
			k.ok(err)
			raw, name, err := k.s.ExportWholeApp(k.ctx, walkMaker, key)
			k.ok(err)
			x, err := importer.Parse(name, raw, importer.Options{})
			k.ok(err)
			if len(x.Processes) != len(b.Processes) || len(x.Forms) != len(b.Forms) || len(x.Screens) != len(b.Screens) || len(x.Lists) != len(b.Lists) || len(x.Dashboards) != len(b.Dashboards) || len(x.Reports) != len(b.Reports) {
				t.Errorf("the file holds %v, the module %v", x.Summary(), b.Summary())
			}
			other := app.New(walkStore(t), nil, []byte("x"))
			_, err = importer.Commit(k.ctx, other, walkMaker, x, name)
			k.ok(err)
			got, err := other.S.GetApp(k.ctx, key)
			k.ok(err)
			if !reflect.DeepEqual(got.Draft.Site, was.Draft.Site) || len(got.Draft.Menu) != len(was.Draft.Menu) || len(got.Draft.Lists) != len(was.Draft.Lists) || !reflect.DeepEqual(got.Draft.Notice, was.Draft.Notice) {
				t.Errorf("after an import: %+v", got.Draft)
			}
		})
	}
}

func TestMonitorIncident(t *testing.T) {
	k := begin(t, "monitor")
	ann := k.as("ann")
	duty, team, head := k.as("duty", "monitor-duty"), k.as("team", "monitor-team"), k.as("head", "monitor-head")
	const typ = "monitor-incident"
	said := data{"incident_title": "เข้าระบบสารบรรณไม่ได้", "service": "edoc", "detail": "ขึ้นข้อความผิดพลาดทุกครั้ง", "found_date": k.day(0), "found_time": "09:30",
		"effect": "all", "usable": "stopped", "reporter_phone": "1234"}
	fixed := data{"cause": "software", "fix_kind": "fixed", "fix_detail": "เริ่มบริการใหม่และเพิ่มพื้นที่", "down_minutes": 45.0}

	c := k.start(ann, typ)
	k.no(ann, c, "report", with(said, "found_time", "9.30"), "24")
	k.no(ann, c, "report", with(said, "service", "nothing"), "")
	k.do(ann, c, "report", said)
	k.stage(c, "sort", false)
	if v := k.at(c).Instance.Vars; v["suggested_urgency"] != "วิกฤต" || v["service_owner"] != "งานระบบสารสนเทศ" {
		t.Errorf("suggested %v, owner %v", v["suggested_urgency"], v["service_owner"])
	}
	if err := k.try(team, c, "triage", data{"accepted": true, "urgency": "critical"}); err == nil {
		t.Error("the team sorted a fault")
	}
	// back to the reporter, who says more
	k.back(duty, c, "triage", "report", "ขอภาพหน้าจอเพิ่ม")
	k.do(ann, c, "report", with(said, "usable", "partly"))
	if v := k.at(c).Instance.Vars["suggested_urgency"]; v != "ด่วน" {
		t.Errorf("suggested %v", v)
	}
	k.do(duty, c, "triage", data{"accepted": true, "urgency": "high"})
	k.stage(c, "fix", false)
	due := k.at(c)
	if n := openNodes(due); fmt.Sprint(n) != "[fix_high]" {
		t.Fatalf("waiting at %v", n)
	}
	// more urgent than thought: other work, other time
	k.ok(k.act(duty, c, "change-urgency", data{"urgency": "critical", "urgency_reason": "ผู้บริหารต้องใช้"}))
	if n := openNodes(k.at(c)); fmt.Sprint(n) != "[fix_critical]" {
		t.Fatalf("waiting at %v", n)
	}
	k.says(duty, "monitor-overview", "p1", map[string]int{"วิกฤต แก้ภายใน 4 ชั่วโมง": 1})
	// nobody does it in four hours: the head is told
	k.now = k.now.AddDate(0, 0, 5)
	_, err := k.s.RunSLA(k.ctx)
	k.ok(err)
	if ns, err := k.s.S.ListNotifications(k.ctx, head.ID, 50); err != nil || !slices.ContainsFunc(ns, func(n *store.Notification) bool { return n.Kind == "escalated" }) {
		t.Errorf("the head was not told: %v", err)
	}
	k.no(team, c, "fix_critical", with(fixed, "fix_kind", "workaround"), "")
	k.do(team, c, "fix_critical", fixed)
	k.stage(c, "confirm", false)
	k.no(ann, c, "check", data{"solved": false}, "ยังมีปัญหา")
	k.do(ann, c, "check", data{"solved": false, "still_wrong": "ยังช้าอยู่"})
	k.stage(c, "fix", false)
	k.do(team, c, "fix_critical", fixed)
	k.do(ann, c, "check", data{"solved": true, "satisfaction": "good"})
	k.stage(c, "closed", true)

	// not a fault at all
	d := k.start(ann, typ)
	k.do(ann, d, "report", with(said, "effect", "one", "usable", "works", "service", "mail"))
	k.no(duty, d, "triage", data{"accepted": false}, "เหตุผล")
	k.no(duty, d, "triage", data{"accepted": true}, "เลือกความเร่งด่วน")
	k.do(duty, d, "triage", data{"accepted": false, "refuse_reason": "เป็นการตั้งค่าของผู้ใช้"})
	k.stage(d, "not-taken", true)

	// one of each urgency reaches its own step
	idle := ""
	for _, u := range []string{"critical", "high", "normal"} {
		x := k.start(ann, typ)
		idle = x
		k.do(ann, x, "report", with(said, "service", "web"))
		k.do(duty, x, "triage", data{"accepted": true, "urgency": u})
		if n := openNodes(k.at(x)); fmt.Sprint(n) != "[fix_"+u+"]" {
			t.Errorf("%s waits at %v", u, n)
		}
	}
	k.says(head, "monitor-overview", "p1", map[string]int{"วิกฤต แก้ภายใน 4 ชั่วโมง": 1, "ด่วน แก้ภายใน 1 วัน": 1, "ปกติ แก้ภายใน 3 วัน": 1})
	k.says(head, "monitor-overview", "p3", map[string]int{"เว็บไซต์หน่วยงาน": 3, "ระบบสารบรรณอิเล็กทรอนิกส์": 1}) // what was not taken is no fault of the mail
	k.says(head, "monitor-overview", "p4", map[string]int{"ระบบสารบรรณอิเล็กทรอนิกส์": 45})
	if n := k.panel(head, "monitor-overview", "p5"); len(n) != 3 {
		t.Errorf("work waiting: %v", n)
	}
	k.rows(team, "monitor_open", 3)
	k.rows(ann, "monitor_mine", 5)
	k.reads(head, "monitor-monthly", "แจ้งเหตุขัดข้อง 5 เรื่อง ปิดเรื่องแล้ว 1 เรื่อง บริการหยุดรวม 45 นาที")

	// who reported does not answer: after the days to check the duty officer closes it
	k.do(team, idle, "fix_normal", fixed)
	for range 12 {
		k.now = k.now.AddDate(0, 0, 1)
		_, err := k.s.RunSLA(k.ctx)
		k.ok(err)
	}
	k.do(duty, idle, "check", data{"solved": true})
	k.stage(idle, "closed", true)

	// who only reports sees their own, not those of others
	if _, err := k.s.ViewCase(k.in(k.as("bob")), k.as("bob"), c); err == nil {
		t.Error("bob reads what ann reported")
	}
}

func TestMonitorMaintenance(t *testing.T) {
	k := begin(t, "monitor")
	duty, team, head := k.as("duty", "monitor-duty"), k.as("team", "monitor-team"), k.as("head", "monitor-head")
	both := k.as("both", "monitor-team", "monitor-head")
	const typ = "monitor-maintenance"
	plan := data{"plan_title": "ปรับรุ่นระบบสารบรรณ", "plan_service": "edoc", "plan_kind": "update", "plan_reason": "แก้ช่องโหว่ที่ประกาศ", "start_date": k.day(3), "start_time": "18:00",
		"end_date": k.day(3), "end_time": "22:00", "plan_stop": "stopped", "plan_who": "เจ้าหน้าที่ทุกคน", "back_plan": "คืนข้อมูลสำรองของวันนั้น"}
	result := data{"work_result": "back", "stopped_minutes": 120.0, "work_note": "ติดตั้งไม่ผ่าน กลับไปใช้ของเดิม"}

	c := k.start(team, typ)
	k.no(team, c, "plan", with(plan, "end_time", "17:00"), "เวลาเสร็จ")
	k.no(team, c, "plan", with(plan, "end_date", k.day(1)), "")
	k.do(team, c, "plan", plan)
	k.back(head, c, "approve_plan", "plan", "รายละเอียดไม่พอ")
	k.do(team, c, "plan", plan)
	k.do(head, c, "approve_plan", data{"plan_ok": true})
	k.do(duty, c, "announce", data{"announce_text": "ระบบสารบรรณหยุดให้บริการวันศุกร์ 18:00-22:00 น.", "announce_by": []any{"web", "mail"}, "announce_date": k.day(0)})
	l, err := k.s.IssueLetter(k.in(duty), duty, c, "monitor-announcement")
	k.ok(err)
	if x := letterText(l); !strings.Contains(x, "ปรับรุ่นระบบสารบรรณ") || !strings.Contains(x, "ระบบสารบรรณอิเล็กทรอนิกส์") || strings.Contains(x, "{{") {
		t.Errorf("announcement: %s", x)
	}
	k.later(3)
	k.do(team, c, "carry_out", with(result, "done_date", k.day(0)))
	k.no(head, c, "review", data{"work_ok": false}, "วางแผน")
	k.do(head, c, "review", data{"work_ok": false, "close_note": "ขอแผนใหม่ที่ทดสอบก่อน"})
	k.stage(c, "plan", false)
	plan = with(plan, "start_date", k.day(7), "end_date", k.day(7))
	k.do(team, c, "plan", plan)
	k.do(head, c, "approve_plan", data{"plan_ok": true})
	k.do(duty, c, "announce", data{"announce_text": "ระบบสารบรรณหยุดให้บริการวันศุกร์ 18:00-22:00 น.", "announce_by": []any{"web"}, "announce_date": k.day(0)})
	k.do(team, c, "carry_out", with(result, "done_date", k.day(0), "work_result", "done"))
	k.do(head, c, "review", data{"work_ok": true})
	k.stage(c, "finished", true)

	// refused; nobody approves their own plan; and called off
	x := k.start(team, typ)
	k.do(team, x, "plan", plan)
	k.do(head, x, "approve_plan", data{"plan_ok": false, "plan_note": "ตรงกับวันปิดงบ"})
	k.stage(x, "not-approved", true)
	x = k.start(both, typ)
	k.do(both, x, "plan", plan)
	if err := k.try(both, x, "approve_plan", data{"plan_ok": true}); err == nil {
		t.Error("a plan was approved by who made it")
	}
	if err := k.act(team, x, "cancel-plan", data{"cancel_reason": "เลื่อน"}); err == nil {
		t.Error("the team called a plan off")
	}
	k.says(head, "monitor-overview", "p7", map[string]int{"": 1})
	k.ok(k.act(head, x, "cancel-plan", data{"cancel_reason": "เลื่อนไม่มีกำหนด"}))
	k.stage(x, "cancelled-plan", true)
	k.says(head, "monitor-overview", "p7", map[string]int{"": 0})
}

func (k *walk) docFacts() data {
	return data{"doc_title": "ระเบียบการใช้รถราชการ", "doc_type": "order", "doc_no": "12/2569", "doc_date": k.day(-10), "owner_org": "org1", "owner_name": "สมชาย ใจดี",
		"doc_summary": "หลักเกณฑ์การขอใช้และดูแลรถ", "open_class": "inside"}
}

func (k *walk) checked() data {
	return data{"checked": true, "register_no": "ทบ. 1/2569", "register_date": k.day(0), "keep_until": k.day(3650), "next_review": k.day(365)}
}

func TestFilehubDocument(t *testing.T) {
	k := begin(t, "filehub")
	k.ok(k.s.S.PutOrg(k.ctx, &store.Organization{Code: "org1", Name: "สำนักงานกลาง", Active: true}))
	ann, bob := k.as("ann"), k.as("bob")
	reg, head := k.as("reg", "filehub-registrar"), k.as("head", "filehub-head")

	c := k.start(ann, "filehub-document")
	k.no(ann, c, "submit", k.docFacts(), "")
	facts := with(k.docFacts(), "doc_file", k.file(ann, c, "doc_file", "rule.pdf"))
	k.do(ann, c, "submit", facts)
	if v := k.at(c).Instance.Vars["keep_years"]; fmt.Sprint(v) != "10" {
		t.Errorf("kept for %v years", v)
	}
	k.back(reg, c, "check", "submit", "ชั้นของเอกสารไม่ถูกต้อง")
	k.do(ann, c, "submit", facts)
	k.no(reg, c, "check", with(k.checked(), "next_review", k.day(4000)), "ทบทวน")
	k.do(reg, c, "check", k.checked())
	k.back(head, c, "approve", "check", "ประเภทเอกสารไม่ถูกต้อง")
	k.do(reg, c, "check", k.checked())
	k.do(head, c, "approve", data{"approved": true})
	k.stage(c, "in-use", false)
	k.says(reg, "filehub-overview", "p1", map[string]int{"คำสั่ง ประกาศ และระเบียบ": 1})
	k.says(reg, "filehub-overview", "p5", map[string]int{"": 0})
	if _, err := k.s.ViewCase(k.in(bob), bob, c); err != nil {
		t.Errorf("a document for everybody in the office: %v", err)
	}

	// put right in the register, and not by everybody
	fix := data{"doc_title": "ระเบียบการใช้รถราชการ พ.ศ. 2569", "register_no": "ทบ. 1/2569", "owner_name": "สมหญิง ใจดี", "keep_until": k.day(3650), "correct_reason": "เปลี่ยนผู้รับผิดชอบ"}
	if err := k.act(ann, c, "correct", fix); err == nil {
		t.Error("the register was changed by who sent the document")
	}
	k.ok(k.act(reg, c, "correct", fix))
	k.ok(k.act(reg, c, "replace-file", data{"doc_file": k.file(reg, c, "doc_file", "rule2.pdf"), "replace_reason": "ฉบับปรับปรุง"}))

	// a change somebody asks for
	ask := data{"register_doc": k.at(c).Number, "change_kind": "withdraw", "change_reason": "มีระเบียบใหม่ใช้แทนแล้ว"}
	x := k.start(bob, "filehub-change")
	k.do(bob, x, "ask", ask)
	if v := k.at(x).Instance.Vars; v["changed_no"] != "ทบ. 1/2569" || v["changed_title"] != fix["doc_title"] {
		t.Errorf("copied %v, %v", v["changed_no"], v["changed_title"])
	}
	k.back(reg, x, "examine", "ask", "เหตุผลไม่ชัดเจน")
	k.do(bob, x, "ask", ask)
	k.do(reg, x, "examine", data{"examined": true, "change_opinion": "ไม่มีผู้ใช้แล้ว"})
	k.do(head, x, "allow", data{"allowed": true})
	k.no(reg, x, "record", data{"changed_done": false, "changed_date": k.day(0)}, "ในทะเบียนก่อน")
	k.ok(k.act(reg, c, "withdraw", data{"withdraw_order": k.at(x).Number, "withdraw_reason": "มีระเบียบใหม่"}))
	k.stage(c, "withdrawn", true)
	k.do(reg, x, "record", data{"changed_done": true, "changed_date": k.day(0)})
	k.stage(x, "done", true)
	for _, by := range []string{"examine", "allow"} {
		y := k.start(bob, "filehub-change")
		// the document is out of the register, but it is still there to name
		k.do(bob, y, "ask", ask)
		if by == "examine" {
			k.do(reg, y, "examine", data{"examined": false, "change_opinion": "ถอนไปแล้ว", "change_refuse": "ถอนไปแล้ว"})
		} else {
			k.do(reg, y, "examine", data{"examined": true, "change_opinion": "ให้ผู้อนุมัติดู"})
			k.do(head, y, "allow", data{"allowed": false, "change_note": "ไม่จำเป็น"})
		}
		k.stage(y, "refused", true)
	}

	// one that is to be reviewed today
	due := k.start(ann, "filehub-document")
	k.do(ann, due, "submit", with(facts, "doc_file", k.file(ann, due, "doc_file", "b.pdf")))
	k.do(reg, due, "check", with(k.checked(), "next_review", k.day(0)))
	k.do(head, due, "approve", data{"approved": true})
	k.says(reg, "filehub-overview", "p5", map[string]int{"": 1})
	k.do(reg, due, "review", data{"review_result": "change", "review_note": "ปรับชื่อหน่วยงาน"})
	k.stage(due, "in-use", false)
	k.rows(bob, "filehub_public", 1)
	k.rows(bob, "filehub_mine", 3)
	k.rows(reg, "filehub_waiting", 0)

	// refused by the registrar, and by the head
	for _, by := range []string{"check", "approve"} {
		y := k.start(ann, "filehub-document")
		k.do(ann, y, "submit", with(facts, "doc_file", k.file(ann, y, "doc_file", "a.pdf")))
		if by == "check" {
			k.no(reg, y, "check", data{"checked": false}, "เหตุผล")
			k.no(reg, y, "check", with(k.checked(), "register_no", ""), "กรอกเลขทะเบียน")
			k.do(reg, y, "check", data{"checked": false, "refuse_reason": "เป็นสำเนา"}) // no number and no dates have to be made up
		} else {
			k.do(reg, y, "check", k.checked())
			k.do(head, y, "approve", data{"approved": false, "approve_note": "ไม่ใช่เอกสารของหน่วยงาน"})
		}
		k.stage(y, "not-registered", true)
	}
	k.says(reg, "filehub-overview", "p1", map[string]int{"คำสั่ง ประกาศ และระเบียบ": 1})
	k.says(head, "filehub-overview", "p4", map[string]int{"ถอนออกจากทะเบียน/ดำเนินการแล้ว": 1, "ถอนออกจากทะเบียน/ไม่อนุมัติ": 2})
}

// Ten years in the register: a review every year, then the end.
func TestFilehubReviews(t *testing.T) {
	k := begin(t, "filehub")
	k.ok(k.s.S.PutOrg(k.ctx, &store.Organization{Code: "org1", Name: "สำนักงานกลาง", Active: true}))
	ann, reg, head := k.as("ann"), k.as("reg", "filehub-registrar"), k.as("head", "filehub-head")
	c := k.start(ann, "filehub-document")
	k.do(ann, c, "submit", with(k.docFacts(), "doc_file", k.file(ann, c, "doc_file", "rule.pdf")))
	k.do(reg, c, "check", k.checked())
	k.do(head, c, "approve", data{"approved": true})
	if err := k.try(reg, c, "review", data{"review_result": "keep"}); err == nil {
		t.Error("reviewed before its day")
	}
	for i := range 10 {
		k.later(366)
		k.do(reg, c, "review", data{"review_result": "keep", "review_note": fmt.Sprint("ปีที่ ", i+1)})
	}
	k.stage(c, "end-of-life", false)
	k.do(reg, c, "finish", data{"end_action": "archive", "end_order": "กท 1/2579", "end_date": k.day(0)})
	k.stage(c, "ended", true)
}

func TestFilehubBorrow(t *testing.T) {
	k := begin(t, "filehub")
	k.ok(k.s.S.PutOrg(k.ctx, &store.Organization{Code: "org1", Name: "สำนักงานกลาง", Active: true}))
	ann, bob := k.as("ann"), k.as("bob")
	reg, head := k.as("reg", "filehub-registrar"), k.as("head", "filehub-head")
	facts := k.docFacts()
	delete(facts, "open_class")
	facts = with(facts, "doc_title", "แผนรักษาความปลอดภัย", "secret_class", "very", "secret_reason", "เกี่ยวกับความปลอดภัยของอาคาร", "paper_place", "ตู้นิรภัย ห้องทะเบียน")
	doc := k.start(ann, "filehub-restricted")
	k.do(ann, doc, "submit", facts) // the original stays on paper: no file
	k.do(reg, doc, "check", k.checked())
	k.do(head, doc, "approve", data{"approved": true})
	k.stage(doc, "in-use", false)
	k.rows(head, "filehub_secret", 1)
	k.says(head, "filehub-overview", "p2", map[string]int{"ลับมาก": 1})
	if _, err := k.s.ViewCase(k.in(bob), bob, doc); err == nil {
		t.Fatal("a secret document is open to everybody")
	}

	ask := data{"wanted_title": "แผนรักษาความปลอดภัยอาคาร", "purpose": "ตรวจทางหนีไฟ", "borrow_how": "take", "from_date": k.day(0), "until_date": k.day(10), "borrower_phone": "1234"}
	c := k.start(bob, "filehub-borrow")
	k.no(bob, c, "ask", with(ask, "until_date", k.day(20)), "15")
	k.do(bob, c, "ask", ask)
	k.back(reg, c, "examine", "ask", "เหตุผลความจำเป็นไม่ชัดเจน")
	k.do(bob, c, "ask", ask)
	seen := data{"examined": true, "borrowed_doc": k.at(doc).Number, "need_to_know": "yes"}
	k.do(reg, c, "examine", seen)
	if v := k.at(c).Instance.Vars; v["borrowed_class"] != "very" || v["borrowed_no"] != "ทบ. 1/2569" {
		t.Errorf("copied %v, %v", v["borrowed_no"], v["borrowed_class"])
	}
	k.no(head, c, "allow", data{"allowed": true, "granted_until": k.day(12)}, "วันที่ขอ")
	k.do(head, c, "allow", data{"allowed": true, "granted_until": k.day(5)})
	k.do(reg, c, "hand_over", data{"handed_date": k.day(0), "identity_seen": true, "handed_pages": 40.0})
	k.says(reg, "filehub-overview", "p6", map[string]int{"": 1})
	k.rows(reg, "filehub_out", 1)
	l, err := k.s.IssueLetter(k.in(reg), reg, c, "filehub-receipt")
	k.ok(err)
	if x := letterText(l); !strings.Contains(x, "ทบ. 1/2569") || !strings.Contains(x, "ลับมาก") || strings.Contains(x, "{{") {
		t.Errorf("receipt: %s", x)
	}
	k.ok(k.act(head, c, "extend", data{"granted_until": k.day(14), "extend_reason": "งานยังไม่เสร็จ"}))
	k.later(20)
	_, err = k.s.RunSLA(k.ctx)
	k.ok(err)
	if ns, err := k.s.S.ListNotifications(k.ctx, bob.ID, 50); err != nil || !slices.ContainsFunc(ns, func(n *store.Notification) bool { return n.Kind == "escalated" }) {
		t.Errorf("who has the document was not reminded: %v", err)
	}
	k.no(reg, c, "give_back", data{"back_date": k.day(0), "back_state": "missing"}, "")
	k.do(reg, c, "give_back", data{"back_date": k.day(0), "back_state": "whole"})
	k.stage(c, "returned", true)
	k.says(reg, "filehub-overview", "p6", map[string]int{"": 0})

	ask = with(ask, "from_date", k.day(0), "until_date", k.day(5))
	for _, by := range []string{"examine", "allow"} {
		y := k.start(bob, "filehub-borrow")
		k.do(bob, y, "ask", ask)
		if by == "examine" {
			k.no(reg, y, "examine", data{"examined": true, "need_to_know": "yes"}, "เลือกเอกสาร")
			k.do(reg, y, "examine", data{"examined": false, "need_to_know": "no", "borrow_refuse": "ไม่มีเอกสารนี้ในทะเบียน"})
		} else {
			k.do(reg, y, "examine", seen)
			k.no(head, y, "allow", data{"allowed": true}, "กรอกวันที่ให้ถึง")
			k.do(head, y, "allow", data{"allowed": false, "borrow_note": "ให้มาอ่านที่ห้องทะเบียน"})
		}
		k.stage(y, "refused", true)
	}
}

// send is a citizen who fills in a service of the site and keeps the code.
func (k *walk) send(process string, d data) *app.Receipt {
	k.t.Helper()
	f, err := k.s.PublicForm(k.ctx, k.key, process)
	k.ok(err)
	sum := ""
	if f.Notice != nil {
		sum = f.Notice.Sum
	}
	r, err := k.s.PublicSend(k.ctx, k.key, process, f.Ticket, sum, d)
	k.ok(err)
	k.jobs()
	if r.Code == "" || r.Due == nil {
		k.t.Errorf("receipt %+v", r)
	}
	return r
}

func (k *walk) byNumber(n string) string {
	k.t.Helper()
	cs, err := k.s.S.FindCases(k.ctx, store.CaseFilter{Number: n, Limit: 1})
	k.ok(err)
	if len(cs) != 1 {
		k.t.Fatalf("no case %s", n)
	}
	return cs[0].ID
}

// letter is the one letter somebody with the code reads.
func (k *walk) letter(code string, words ...string) {
	k.t.Helper()
	p, err := k.s.Track(k.ctx, code)
	k.ok(err)
	if len(p.Letters) != 1 {
		k.t.Fatalf("%s: %d letters", p.Number, len(p.Letters))
	}
	x := letterText(p.Letters[0])
	for _, w := range words {
		if !strings.Contains(x, w) {
			k.t.Errorf("%s: %q is not in the letter: %s", p.Number, w, x)
		}
	}
	if strings.Contains(x, "{{") {
		k.t.Errorf("open places: %s", x)
	}
}

// letterText is a letter as people read it.
func letterText(l *app.Issued) string {
	x := l.Body
	for k, v := range l.Values {
		x = strings.ReplaceAll(x, "{{"+k+"}}", v)
	}
	return x
}

func TestPortal(t *testing.T) {
	k := begin(t, "portal")
	off, head := k.as("officer", "portal-officer"), k.as("head", "portal-head")
	site, err := k.s.Site(k.ctx, "portal")
	k.ok(err)
	if site.Home == nil || len(site.Pages) != 1 || len(site.Services) != 3 {
		t.Fatalf("site: %+v", site)
	}
	if _, err := k.s.SitePage(k.ctx, "portal", "portal-about"); err != nil {
		t.Error(err)
	}
	if n, err := k.s.PublicForm(k.ctx, "portal", "portal-complaint"); err != nil || n.Notice == nil || !strings.Contains(fmt.Sprint(n.Notice), "ร่าง") {
		t.Errorf("the notice does not say it is a draft: %v", err)
	}
	who := data{"person_name": "มานี มีนา", "person_phone": "0812345678", "person_email": "manee@example.test"}

	// complaint: asked for more, answered, sent back by the head, answered again
	said := with(who, "matter_kind", "complaint", "subject", "ไฟทางเดินดับ", "matter", "ไฟหน้าอาคาร 2 ดับมาแล้วสองสัปดาห์ เดินลำบาก", "matter_date", k.day(-1))
	r := k.send("portal-complaint", said)
	c := k.byNumber(r.Number)
	k.stage(c, "receive", false)
	k.back(off, c, "receive", "send", "รายละเอียดไม่พอ")
	p, err := k.s.Track(k.ctx, r.Code)
	k.ok(err)
	i := slices.IndexFunc(p.Steps, func(x app.PublicStep) bool { return x.Schema != nil })
	if i < 0 {
		t.Fatalf("nothing to answer on the tracking page: %+v", p.Steps)
	}
	_, err = k.s.TrackSend(k.ctx, r.Code, p.Steps[i].ID, with(said, "matter_place", "อาคาร 2"))
	k.ok(err)
	k.jobs()
	k.do(off, c, "receive", data{"taken_up": true, "topic": "place", "weight": "normal"})
	draft := data{"findings": "หลอดไฟชำรุดสามดวง", "outcome": "fixed", "answer": "หน่วยงานเปลี่ยนหลอดไฟเรียบร้อยแล้ว ขอบคุณที่แจ้ง"}
	k.do(off, c, "look_into", draft)
	k.no(head, c, "approve_answer", data{"answer_ok": false, "answer": draft["answer"]}, "แก้ไขคำตอบ")
	k.do(head, c, "approve_answer", data{"answer_ok": false, "answer": draft["answer"], "answer_note": "บอกวันที่ซ่อมด้วย"})
	k.do(off, c, "look_into", with(draft, "answer", "หน่วยงานเปลี่ยนหลอดไฟเมื่อวานนี้ ขอบคุณที่แจ้ง"))
	k.do(head, c, "approve_answer", data{"answer_ok": true, "answer": "หน่วยงานเปลี่ยนหลอดไฟเมื่อวานนี้ ขอบคุณที่แจ้ง"})
	k.stage(c, "answered", true)
	k.letter(r.Code, "มานี มีนา", "ไฟทางเดินดับ", "เมื่อวานนี้", r.Number)
	if raw, _ := json.Marshal(tracked(k, r.Code)); strings.Contains(string(raw), "หลอดไฟชำรุดสามดวง") {
		t.Error("the findings of the office are on the tracking page")
	}
	// not a matter of the office
	r = k.send("portal-complaint", said)
	k.no(off, k.byNumber(r.Number), "receive", data{"taken_up": false, "topic": "other", "weight": "normal"}, "เหตุผล")
	k.do(off, k.byNumber(r.Number), "receive", data{"taken_up": false, "topic": "other", "weight": "normal", "not_taken_reason": "เป็นหน้าที่ของเทศบาล"})
	k.stage(k.byNumber(r.Number), "not-taken", true)
	k.letter(r.Code, "เทศบาล")

	// information: given, refused, not taken
	want := with(who, "info_title", "รายงานการประชุมเดือนมกราคม", "info_detail", "รายงานฉบับเต็มของปีนี้", "info_form", "copy", "person_address", "กรุงเทพมหานคร")
	r = k.send("portal-info-request", want)
	c = k.byNumber(r.Number)
	k.do(off, c, "receive", data{"taken_up": true, "info_place": "สำนักงานเลขานุการ"})
	k.no(off, c, "find", data{"info_result": "part", "info_reason": "เปิดเผยเฉพาะมติที่ประชุม"}, "เหตุที่ไม่เปิดเผย")
	give := data{"info_result": "part", "info_ground": "s15-5", "info_reason": "เปิดเผยเฉพาะมติที่ประชุม รับได้ที่สำนักงาน"}
	k.do(off, c, "find", give)
	k.do(head, c, "approve_give", data{"give_ok": false, "info_reason": give["info_reason"], "info_note": "ตรวจชื่อบุคคลอีกครั้ง"})
	k.do(off, c, "find", give)
	k.do(head, c, "approve_give", data{"give_ok": true, "info_reason": give["info_reason"]})
	k.stage(c, "deliver", false)
	k.letter(r.Code, "เปิดเผยบางส่วน", "มาตรา 18")
	k.do(off, c, "give", data{"given_date": k.day(0), "given_how": "office"})
	k.stage(c, "finished", true)

	r = k.send("portal-info-request", want)
	c = k.byNumber(r.Number)
	k.do(off, c, "receive", data{"taken_up": true, "info_place": "สำนักงานเลขานุการ"})
	k.do(off, c, "find", data{"info_result": "refuse", "info_ground": "s15-3", "info_reason": "เป็นความเห็นภายในก่อนมีมติ"})
	k.do(head, c, "approve_refuse", data{"refuse_ok": true, "info_reason": "เป็นความเห็นภายในก่อนมีมติ"})
	k.stage(c, "finished", true)
	k.letter(r.Code, "มาตรา 15 (3)", "อุทธรณ์")

	r = k.send("portal-info-request", want)
	c = k.byNumber(r.Number)
	k.do(off, c, "receive", data{"taken_up": false, "not_taken_reason": "ขอได้ที่กรมที่ดิน"})
	k.stage(c, "not-taken", true)
	k.letter(r.Code, "กรมที่ดิน")

	// booking: confirmed and met, and refused
	visit := with(who, "visit_topic", "advice", "visit_people", 2.0, "visit_detail", "ขอคำปรึกษาเรื่องใบอนุญาต", "visit_date", k.day(2), "visit_slot", "morning")
	r = k.send("portal-booking", visit)
	c = k.byNumber(r.Number)
	k.no(off, c, "confirm", data{"booked": true}, "ให้ครบ")
	k.do(off, c, "confirm", data{"booked": true, "meet_date": k.day(2), "meet_time": "10:00", "meet_place": "อาคาร 1 ชั้น 2", "meet_bring": "ใบอนุญาตเดิม"})
	k.stage(c, "visit", false)
	k.letter(r.Code, "10:00", "อาคาร 1 ชั้น 2")
	k.do(off, c, "meet", data{"meet_result": "came"})
	k.stage(c, "finished", true)
	r = k.send("portal-booking", visit)
	c = k.byNumber(r.Number)
	k.do(off, c, "confirm", data{"booked": false, "no_reason": "วันนั้นปิดทำการ"})
	k.stage(c, "no-visit", true)
	k.letter(r.Code, "ปิดทำการ")
	k.send("portal-booking", visit)

	const dash = "portal-overview"
	k.says(head, dash, "p1", map[string]int{"นัดหมาย/ยืนยันนัด": 1})
	k.says(head, dash, "p4", map[string]int{"สถานที่และสิ่งอำนวยความสะดวก/ร้องเรียน": 1, "เรื่องอื่น/ร้องเรียน": 1})
	k.says(head, dash, "p5", map[string]int{"เปิดเผยบางส่วน": 1, "ไม่เปิดเผย": 1})
	k.says(head, dash, "p7", map[string]int{"มาตามนัด": 1})
	k.rows(off, "portal_open", 1)
	k.rows(off, "portal_visits_next", 1)
	k.rows(off, "portal_complaints", 2)
	k.rows(off, "portal_infos", 3)
	k.reads(head, "portal-yearly", "เสนอแนะ 2 เรื่อง คำขอข้อมูลข่าวสารของราชการ 3 คำขอ และคำขอนัดหมาย 3 ครั้ง")
}

func tracked(k *walk, code string) *app.PublicCase {
	p, err := k.s.Track(k.ctx, code)
	k.ok(err)
	return p
}

// rows is how many cases a list of the app shows a person.
func (k *walk) rows(by app.Actor, list string, want int) {
	k.t.Helper()
	a, err := k.s.CaseTable(k.in(by), by, app.ListAsk{List: list})
	k.ok(err)
	if a.Total != want {
		k.t.Errorf("%s shows %s %d cases, not %d", list, by.ID, a.Total, want)
	}
}

// reads runs a written report and looks for words in it.
func (k *walk) reads(by app.Actor, report, words string) {
	k.t.Helper()
	ts, err := k.s.S.ListReportTemplates(k.ctx)
	k.ok(err)
	i := slices.IndexFunc(ts, func(r *store.ReportTemplate) bool { return r.ID == report })
	if i < 0 {
		k.t.Fatalf("no report %s", report)
	}
	d, err := k.s.RunReportDoc(k.in(by), by, ts[i], nil)
	k.ok(err)
	all := ""
	for _, b := range d.Blocks {
		x := b.Text
		for v, w := range d.Values {
			x = strings.ReplaceAll(x, "{{"+v+"}}", w)
		}
		all += x + "\n"
	}
	if !strings.Contains(all, words) {
		k.t.Errorf("%s says %s", report, all)
	}
}

// openNodes are the steps a case waits at.
func openNodes(c *store.Case) []string {
	var out []string
	for _, t := range c.Instance.Tokens {
		out = append(out, t.Node)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Whoever refuses must not have to make something up first: what only a yes
// needs is asked by a rule of the case type, not by the form of the step.
func TestRefusingNeedsNothingMadeUp(t *testing.T) {
	for _, key := range append(slices.Clone(firstModules), "monitor", "filehub", "portal") {
		b, err := starters.Default.Bundle(key)
		if err != nil {
			t.Fatal(err)
		}
		forms := map[string][]any{}
		for _, f := range b.Forms {
			forms[f.Key], _ = f.Schema["fields"].([]any)
		}
		for _, p := range b.Processes {
			known := map[string]bool{} // filled in at an earlier step
			for _, st := range p.Model.Lifecycle.Stages {
				for _, step := range st.Steps {
					for _, x := range forms[step.Form] {
						f, _ := x.(map[string]any)
						field, _ := f["key"].(string)
						kind, _ := f["type"].(string)
						easy := slices.Contains([]string{"radio", "select", "textarea"}, kind) || f["default"] != nil || f["visibleIf"] != nil || f["show"] != nil
						if step.Kind == "approval" && f["required"] == true && !known[field] && !easy {
							t.Errorf("%s, step %s: %s (%s) is asked of who refuses too", p.Key, step.Key, field, kind)
						}
						known[field] = true
					}
				}
			}
		}
	}
}
