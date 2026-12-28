package template

import (
	"path/filepath"
	"testing"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/alarm"

	"github.com/xuri/excelize/v2"
)

func TestLoadRenderAndUnknownPlaceholders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tpl.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", "CFG"); err != nil {
		t.Fatal(err)
	}
	for i, v := range []string{"ID", "Name", "Text", "Symbol", "Extra"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue("CFG", cell, v)
	}
	for i, v := range []string{"{ID}", "{Symbol}", "{Alarm_Text}", "{Symbol}", "{Foo}"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue("CFG", cell, v)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	tpl, err := Load(path, "CFG")
	if err != nil {
		t.Fatal(err)
	}
	if tpl.IDCol != 0 || tpl.NameCol != 1 || tpl.NCols != 5 {
		t.Fatalf("template = %#v", tpl)
	}
	warns := tpl.CheckPlaceholders()
	if len(warns) != 1 || warns[0].Code != "UNKNOWN_PLACEHOLDER" {
		t.Fatalf("warnings = %#v", warns)
	}
	row := tpl.RenderRow(alarm.Alarm{
		ID: 5, Entry: "E", Symbolic: "Sub.X", FullPath: "DB_E.Sub.X", Name: "DB_E_Sub_X",
		AlarmText: "Alarm text",
	})
	want := []string{"5", "DB_E_Sub_X", "Alarm text", "DB_E.Sub.X", "{Foo}"}
	for i := range want {
		if row[i] != want[i] {
			t.Fatalf("row[%d] = %q, want %q (row=%#v)", i, row[i], want[i], row)
		}
	}
}
