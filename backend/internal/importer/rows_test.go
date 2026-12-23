package importer

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/xuri/excelize/v2"
)

// A small file must not take the memory of the server.
func TestRows(t *testing.T) {
	book := func(rows int, col string) []byte {
		f := excelize.NewFile()
		for i := range rows {
			_ = f.SetCellValue("Sheet1", fmt.Sprintf("A%d", i+1), "x")
			_ = f.SetCellValue("Sheet1", fmt.Sprintf("%s%d", col, i+1), i)
		}
		var b bytes.Buffer
		if err := f.Write(&b); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	rows, err := Rows("a.xlsx", book(3, "C"))
	if err != nil || len(rows) != 3 || len(rows[1]) != 3 || rows[1][2] != "1" {
		t.Fatalf("%v %v", rows, err)
	}
	if _, err := Rows("a.xlsx", book(200, "XFD")); err == nil {
		t.Fatal("200 rows of 16,384 columns were read")
	}
}
