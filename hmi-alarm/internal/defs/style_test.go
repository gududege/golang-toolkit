package defs

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func cellStyle(t *testing.T, f *excelize.File, sheet, cell string) *excelize.Style {
	t.Helper()
	id, err := f.GetCellStyle(sheet, cell)
	if err != nil {
		t.Fatal(err)
	}
	st, err := f.GetStyle(id)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestInitDefaultStyle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "init.xlsx")
	rows := []Row{
		{ComponentType: "U", SymbolicName: "A", Type: "Bool"},
		{ComponentType: "U", SymbolicName: "B", Type: "Bool"},
	}
	if err := WriteRows(path, rows); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := cellStyle(t, f, SheetName, "A1")
	d := cellStyle(t, f, SheetName, "A2")
	if h.Font == nil || !h.Font.Bold || h.Font.Size != 12 || len(h.Border) != 4 {
		t.Fatalf("header style = %#v", h)
	}
	if d.Font == nil || d.Font.Bold || d.Font.Size != 11 || len(d.Border) != 4 {
		t.Fatalf("data style = %#v", d)
	}
	if d := cellStyle(t, f, SheetName, "A12"); d.Font == nil || d.Font.Bold {
		t.Fatalf("row 12 should use data style, got %#v", d)
	}
}

func TestReadTableStyleCopiesCustomStyle(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", SheetName); err != nil {
		t.Fatal(err)
	}
	for i, h := range UpdateHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(SheetName, cell, h)
	}
	_ = f.SetCellValue(SheetName, "A2", "U")
	_ = f.SetCellValue(SheetName, "B2", "A")
	_ = f.SetCellValue(SheetName, "C2", "Bool")
	headerID, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 14},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FFF2CC"}},
	})
	dataID, _ := f.NewStyle(&excelize.Style{
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E2EFDA"}},
	})
	if err := f.SetCellStyle(SheetName, "A1", "J1", headerID); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellStyle(SheetName, "A2", "J2", dataID); err != nil {
		t.Fatal(err)
	}
	_ = f.SetColWidth(SheetName, "A", "A", 55)
	_ = f.SetRowHeight(SheetName, 1, 33)
	_ = f.SetRowHeight(SheetName, 2, 19)
	if err := f.SetPanes(SheetName, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2"}); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(src); err != nil {
		t.Fatal(err)
	}

	st, err := ReadTableStyle(src, SheetName)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.xlsx")
	if err := WriteUpdateRows(out, []Row{
		{ComponentType: "U", SymbolicName: "A", Type: "Bool"},
		{ComponentType: "U", SymbolicName: "B", Type: "Bool"},
	}, st); err != nil {
		t.Fatal(err)
	}
	g, err := excelize.OpenFile(out)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	h := cellStyle(t, g, SheetName, "A1")
	d := cellStyle(t, g, SheetName, "A3")
	if h.Font == nil || !h.Font.Bold || h.Font.Size != 14 || len(h.Fill.Color) == 0 || h.Fill.Color[0] != "FFF2CC" {
		t.Fatalf("copied header style = %#v", h)
	}
	if len(d.Fill.Color) == 0 || d.Fill.Color[0] != "E2EFDA" {
		t.Fatalf("copied data style = %#v", d)
	}
	if w, _ := g.GetColWidth(SheetName, "A"); w != 55 {
		t.Fatalf("width = %v", w)
	}
	if h1, _ := g.GetRowHeight(SheetName, 1); h1 != 33 {
		t.Fatalf("header height = %v", h1)
	}
	if h2, _ := g.GetRowHeight(SheetName, 2); h2 != 19 {
		t.Fatalf("data height = %v", h2)
	}
	if p, _ := g.GetPanes(SheetName); !p.Freeze {
		t.Fatal("freeze pane was not copied")
	}
}
