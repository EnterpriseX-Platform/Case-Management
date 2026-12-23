// A loan of equipment carried through its steps, and its form as PDF and
// Word, by a program that knows nothing of the case system: no database, no
// server, only the free parts of backend/pkg.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/report"
)

const way = `<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="loan">
<startEvent id="s"/><userTask id="ok" name="อนุมัติการยืม"/><exclusiveGateway id="g" default="no"/>
<userTask id="give" name="จ่ายครุภัณฑ์"/><endEvent id="done"/><endEvent id="refused"/>
<sequenceFlow id="a" sourceRef="s" targetRef="ok"/><sequenceFlow id="b" sourceRef="ok" targetRef="g"/>
<sequenceFlow id="yes" sourceRef="g" targetRef="give"><conditionExpression>${approved == true}</conditionExpression></sequenceFlow>
<sequenceFlow id="no" sourceRef="g" targetRef="refused"/><sequenceFlow id="c" sourceRef="give" targetRef="done"/></process></definitions>`

func main() {
	ps, err := bpmn.ParseString(way)
	must(err)
	n, ctx := 0, context.Background()
	e := engine.New(nil, func() string { n++; return strconv.Itoa(n) })
	loan, todo, err := e.Start(ctx, ps[0], "loan-1", "1", "", map[string]any{"value": 12000.0})
	must(err)
	answers := []map[string]any{{"approved": true}, nil}
	for i := 0; len(todo.NewWork) > 0; i++ {
		fmt.Println("รอทำ:", todo.NewWork[0].Name)
		todo, err = e.CompleteTask(ctx, ps[0], loan, loan.Tokens[0].ID, "somebody", answers[i])
		must(err)
	}
	fmt.Println("สถานะ:", loan.Status)

	p := &report.Paper{Title: "ใบยืมครุภัณฑ์", Head: &report.PaperHead{Org: "กองพัสดุ"}, Words: report.PaperWords{Page: "หน้า", Signed: "ลงชื่อ", None: "ไม่มีข้อมูล"},
		Parts: []report.Part{
			{Kind: "table", Title: "รายการที่ยืม", Table: &report.Table{Columns: []string{"รายการ", "จำนวน", "มูลค่า"}, Rows: [][]any{{"กล้องถ่ายภาพ", 1.0, 12000.0}}, Right: []bool{false, true, true}}},
			{Kind: "sign", Signers: []report.Signer{{Role: "ผู้ยืม"}, {Role: "ผู้จ่าย"}}}}}
	pdf, err := p.PDF()
	must(err)
	word, err := p.DOCX()
	must(err)
	dir := os.TempDir()
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	must(os.WriteFile(dir+"/loan.pdf", pdf, 0o644))
	must(os.WriteFile(dir+"/loan.docx", word, 0o644))
	fmt.Println("เอกสาร:", len(pdf), len(word), "ไบต์ ที่", dir)
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
