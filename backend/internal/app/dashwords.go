package app

// The fixed words of print-outs of dashboards in the language of the reader,
// and dates as people of that language write them: Thai ones in the Buddhist era.

import (
	"fmt"
	"strings"
	"time"
)

// fieldWords are the names of the fields every case or piece of work has.
var fieldWords = map[string]string{
	"stage": "Stage", "status": "Status", "processKey": "Case type", "createdBy": "Opened by", "cycleDays": "Days to close",
	"ageDays": "Age of open cases (days)", "created.day": "Opened", "closed.day": "Closed", "created": "Opened", "closed": "Closed", "fiscalYear": "Budget year",
	"org.code": "Organisation", "org.parent": "Parent organisation", "org.type": "Type of organisation",
	"move.from": "From stage", "move.to": "To stage", "move.days": "Days in the stage before",
	"step": "Step", "assignee": "Assignee", "role": "Role or queue", "sla": "Deadline status", "lateDays": "Days late", "urgency": "Urgency", "ageHours": "Age (hours)",
}

var printThai = map[string]string{
	"Stage": "ระยะ", "Status": "สถานะ", "Case type": "ประเภทเรื่อง", "Opened by": "ผู้เปิดเรื่อง", "Days to close": "จำนวนวันจนปิดเรื่อง",
	"Age of open cases (days)": "อายุเรื่องที่ยังไม่ปิด (วัน)", "Opened": "วันที่เปิด", "Closed": "วันที่ปิด", "Budget year": "ปีงบประมาณ",
	"Organisation": "หน่วยงาน", "Parent organisation": "หน่วยงานต้นสังกัด", "Type of organisation": "ประเภทหน่วยงาน",
	"From stage": "จากระยะ", "To stage": "ไประยะ", "Days in the stage before": "จำนวนวันที่อยู่ในระยะก่อนหน้า",
	"Step": "ขั้นตอน", "Assignee": "ผู้รับผิดชอบ", "Role or queue": "บทบาทหรือคิวงาน", "Deadline status": "สถานะกำหนดเสร็จ", "Days late": "จำนวนวันที่เลยกำหนด", "Urgency": "ความเร่งด่วน", "Age (hours)": "อายุ (ชั่วโมง)",
	"Case": "เลขที่เรื่อง", "Title": "ชื่อเรื่อง", "Items": "จำนวนงาน", "SLA": "กำหนดเวลา", "Figure": "ตัวเลข", "Value": "ค่า", "Series": "ชุดข้อมูล", "Time": "เวลา", "Line": "บรรทัด",
	"On time": "ทันเวลา", "Past goal": "เลยเป้าหมาย", "Overdue": "เลยกำหนด", "No SLA": "ไม่มีกำหนดเวลา",
	"running": "กำลังดำเนินการ", "completed": "เสร็จสิ้น", "cancelled": "ยกเลิก", "failed": "หยุดเพราะข้อผิดพลาด",
	"Total": "รวม", "Others": "อื่น ๆ", "All": "ทั้งหมด", "No data": "ไม่มีข้อมูล", "Target": "เป้าหมาย", "Share": "สัดส่วน", "Difference": "ผลต่าง", "Change": "เปลี่ยนแปลง",
	"Not filled in": "ไม่ได้กรอก", "Yes": "ใช่", "No": "ไม่ใช่", "Previous period": "ช่วงก่อนหน้า", "A year before": "ปีก่อน",
	"to": "ถึง", "page": "หน้า", "printed": "พิมพ์เมื่อ", "Could not run": "แสดงไม่ได้", "Page filter not used for": "ตัวกรองของหน้าไม่ได้ใช้กับ", "more groups are not listed": "กลุ่มที่ไม่ได้แสดง",
	"Filter": "ตัวกรอง", "thousand": "พัน", "million": "ล้าน", "from": "ตั้งแต่", "up to": "ไม่เกิน", "contains": "มีคำว่า", "Panel": "ส่วนแสดงผล",
	"only the newest cases are counted": "นับเฉพาะเรื่องล่าสุด", "more rows": "แถวที่ไม่ได้แสดง",
	"day": "วัน", "week": "สัปดาห์", "month": "เดือน", "quarter": "ไตรมาส", "budget year": "ปีงบประมาณ",
}

func say(lang, s string) string {
	if lang == "th" && printThai[s] != "" {
		return printThai[s]
	}
	return s
}

var thaiShort = []string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}

// printDate is a day, with the time when withTime.
func printDate(t time.Time, lang string, withTime bool) string {
	out := t.Format("2 Jan 2006")
	if lang == "th" {
		out = fmt.Sprintf("%d %s %d", t.Day(), thaiShort[t.Month()-1], t.Year()+543)
	}
	if withTime {
		out += t.Format(" 15:04")
	}
	return out
}

// printPeriod is a period in words; whole days go without the time.
func printPeriod(from, to time.Time, lang string) string {
	if from.Equal(startOfDay(from)) && to.Equal(startOfDay(to)) && to.After(from) { // ends where the next one starts
		if last := to.AddDate(0, 0, -1); last.After(from) {
			return printDate(from, lang, false) + " " + say(lang, "to") + " " + printDate(last, lang, false)
		}
		return printDate(from, lang, false)
	}
	return printDate(from, lang, true) + " " + say(lang, "to") + " " + printDate(to, lang, true)
}

// printGroup is the name of a group or value for print: words for what the
// system names itself, dates and years as the language writes them.
func printGroup(field, key, lang string) string {
	switch {
	case key == TotalKey:
		return say(lang, "Total")
	case key == OthersKey:
		return say(lang, "Others")
	case key == "—":
		return say(lang, "Not filled in")
	case field == "status" && lang != "th":
		return firstNonEmpty(statusEnglish[key], key)
	case key == "All", field == "sla", field == "status":
		return say(lang, key)
	case key == "true":
		return say(lang, "Yes")
	case key == "false":
		return say(lang, "No")
	}
	_, unit := timeField(field)
	if unit == "quarter" || unit == "fiscalYear" {
		if lang == "en" {
			y, q, _ := strings.Cut(key, "-")
			return strings.TrimPrefix(q+"/"+y, "/")
		}
		return timeWords(field, key)
	}
	if t, ok := bucketStart(key, unit); ok && lang == "th" && unit != "" {
		switch unit {
		case "month":
			return fmt.Sprintf("%s %d", thaiShort[t.Month()-1], t.Year()+543)
		case "day", "week":
			return printDate(t, lang, false)
		}
	}
	if unit == "" && isDay(key) && (len(key) == 10 || strings.HasPrefix(key[10:], "T")) && lang == "th" {
		if t, ok := dateOf(key); ok {
			return printDate(t, lang, len(key) > 10)
		}
	}
	return key
}

var statusEnglish = map[string]string{"running": "In progress", "completed": "Completed", "cancelled": "Cancelled", "failed": "Stopped by an error"}
