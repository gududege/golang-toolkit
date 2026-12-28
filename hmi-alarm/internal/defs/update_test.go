package defs

import (
	"path/filepath"
	"testing"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/tia"
)

func TestUpdateAddedUpdatedRemoved(t *testing.T) {
	old := []Row{
		{ComponentType: "U1", SymbolicName: "A", Type: "Bool", HMI: true, AlarmText: "A alarm", AlarmSeverity: "Error", TIAComment: "old comment"},
		{ComponentType: "U1", SymbolicName: "B", Type: "Bool", HMI: true, AlarmText: "B alarm", AlarmSeverity: "Warning"},
		{ComponentType: "U2", SymbolicName: "Old", Type: "Bool", HMI: true, AlarmText: "Old", AlarmSeverity: "Error"},
	}
	src := &tia.Source{UDTs: []tia.UDT{{Name: "U1", Members: []tia.Member{
		{Name: "A", Type: "Bool", Comment: "new comment"},
		{Name: "C", Type: "Bool"},
	}}}}
	res, err := Update(old, src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Updated != 1 || res.Summary.Added != 1 || res.Summary.Removed != 2 || res.Summary.Unchanged != 0 {
		t.Fatalf("summary = %#v", res.Summary)
	}
	if len(res.Rows) != 2 {
		t.Fatalf("removed rows must not be written: %#v", res.Rows)
	}
	a := res.Rows[0]
	if a.SymbolicName != "A" || a.UpdateStatus != UpdateUpdated || a.TIAComment != "new comment" || a.AlarmText != "A alarm" || !a.HMI {
		t.Fatalf("updated row = %#v", a)
	}
	c := res.Rows[1]
	if c.SymbolicName != "C" || c.UpdateStatus != UpdateAdded || c.HMI || c.AlarmText != "" {
		t.Fatalf("added row = %#v", c)
	}
	removed, added, updated := 0, 0, 0
	for _, ch := range res.Changes {
		switch ch.Change {
		case "removed":
			removed++
			if ch.ComponentType != "" || len(ch.Columns) != 0 || ch.SymbolicName == "" {
				t.Fatalf("removed change must only carry symbolicName: %#v", ch)
			}
		case "added":
			added++
			if ch.ComponentType != "" || len(ch.Columns) != 0 || ch.SymbolicName == "" {
				t.Fatalf("added change must only carry symbolicName: %#v", ch)
			}
		case "updated":
			updated++
			if ch.ComponentType == "" || len(ch.Columns) != 1 {
				t.Fatalf("updated change = %#v", ch)
			}
			c := ch.Columns[0]
			if c.Column != "TIA_Comment" || c.OldValue != "old comment" || c.NewValue != "new comment" {
				t.Fatalf("updated columns = %#v", ch.Columns)
			}
		}
	}
	if removed != 2 || added != 1 || updated != 1 {
		t.Fatalf("changes removed=%d added=%d updated=%d: %#v", removed, added, updated, res.Changes)
	}

	again, err := Update(res.Rows, src)
	if err != nil {
		t.Fatal(err)
	}
	if again.Summary.Added != 0 || again.Summary.Updated != 0 || again.Summary.Removed != 0 || again.Summary.Unchanged != 2 {
		t.Fatalf("second update is not clean: %#v", again.Summary)
	}
	for _, r := range again.Rows {
		if r.UpdateStatus != "" {
			t.Fatalf("unchanged row must have blank UpdateStatus: %#v", r)
		}
	}
}

func TestUpdateTypeChangeIsUpdated(t *testing.T) {
	old := []Row{{ComponentType: "U1", SymbolicName: "A", Type: "Bool", HMI: true, AlarmText: "A", AlarmSeverity: "Error"}}
	src := &tia.Source{UDTs: []tia.UDT{{Name: "U1", Members: []tia.Member{{Name: "A", Type: "Word"}}}}}
	res, err := Update(old, src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Updated != 1 || len(res.Rows) != 1 || res.Rows[0].UpdateStatus != UpdateUpdated || res.Rows[0].Type != "Word" {
		t.Fatalf("result = %#v", res)
	}
	if res.Rows[0].AlarmText != "A" {
		t.Fatalf("manual fields lost: %#v", res.Rows[0])
	}
}

func TestWorkbookRoundTrip(t *testing.T) {
	rows := []Row{
		{ComponentType: "U", SymbolicName: "A", Type: "Bool", SCADA: true, HMI: true, AlarmText: "A", AlarmSeverity: "Error", TIAComment: "c", UpdateStatus: UpdateUpdated},
		{ComponentType: "U", SymbolicName: "B", Type: "Bool"},
	}
	dir := t.TempDir()
	initPath := filepath.Join(dir, "init.xlsx")
	if err := WriteRows(initPath, rows); err != nil {
		t.Fatal(err)
	}
	got, err := ReadRows(initPath, SheetName)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].UpdateStatus != "" {
		t.Fatalf("init rows = %#v", got)
	}

	updatePath := filepath.Join(dir, "update.xlsx")
	if err := WriteUpdateRows(updatePath, rows, InitTableStyle()); err != nil {
		t.Fatal(err)
	}
	got, err = ReadRows(updatePath, SheetName)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].UpdateStatus != UpdateUpdated || got[0].TIAComment != "c" {
		t.Fatalf("update rows = %#v", got)
	}
}
