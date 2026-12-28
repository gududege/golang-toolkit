package defs

import (
	"testing"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/tia"
)

func TestExpandNodesIncludesIntermediateAndLeaf(t *testing.T) {
	src := &tia.Source{
		DBs: []tia.DataBlock{{
			Name:      "DB",
			Instances: []tia.Member{{Name: "E", Type: "U1"}},
		}},
		UDTs: []tia.UDT{
			{Name: "U1", Members: []tia.Member{
				{Name: "A", Type: "Bool", Comment: "A"},
				{Name: "Sub", Type: "U2", Comment: "sub comment"},
				{Name: "Arr", Type: "Array[0..3] of Bool"},
				{Name: "Part", Type: "Struct", Children: []tia.Member{
					{Name: "X", Type: "Bool", Comment: "X"},
				}},
			}},
			{Name: "U2", Members: []tia.Member{
				{Name: "B", Type: "Bool", Comment: "B"},
				{Name: "C", Type: "Word"},
			}},
		},
	}
	rows, summary, warnings, err := InitRows(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v", warnings)
	}
	if summary.Types != 1 {
		t.Fatalf("root types = %d, want 1", summary.Types)
	}
	if len(rows) != 7 {
		t.Fatalf("rows = %#v", rows)
	}
	want := []struct{ name, typ string }{
		{"A", "Bool"},
		{"Sub", "U2"},
		{"Sub.B", "Bool"},
		{"Sub.C", "Word"},
		{"Arr", "Array[0..3] of Bool"},
		{"Part", "Struct"},
		{"Part.X", "Bool"},
	}
	for i, w := range want {
		if rows[i].SymbolicName != w.name || rows[i].Type != w.typ {
			t.Fatalf("row %d = %s/%s, want %s/%s", i, rows[i].SymbolicName, rows[i].Type, w.name, w.typ)
		}
		if rows[i].ComponentType != "U1" {
			t.Fatalf("row %d component = %q, want root U1", i, rows[i].ComponentType)
		}
	}
	if rows[1].TIAComment != "sub comment" || rows[2].TIAComment != "B" {
		t.Fatalf("comments = %q / %q", rows[1].TIAComment, rows[2].TIAComment)
	}
}

func TestArrayExpansionByElementType(t *testing.T) {
	src := &tia.Source{
		DBs: []tia.DataBlock{{Name: "DB", Instances: []tia.Member{{Name: "E", Type: "U1"}}}},
		UDTs: []tia.UDT{
			{Name: "U1", Members: []tia.Member{
				{Name: "Bits", Type: "Array[0..1] of Bool"},
				{Name: "Parts", Type: "Array[0..2] of U2"},
				{Name: "Inline", Type: "Array[0..3] of Struct", Children: []tia.Member{
					{Name: "Flag", Type: "Bool"},
				}},
			}},
			{Name: "U2", Members: []tia.Member{
				{Name: "B", Type: "Bool"},
				{Name: "Sub", Type: "U3"},
			}},
			{Name: "U3", Members: []tia.Member{{Name: "C", Type: "Word"}}},
		},
	}
	rows, summary, warnings, err := InitRows(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v", warnings)
	}
	if summary.Types != 1 {
		t.Fatalf("root types = %d, want 1", summary.Types)
	}
	want := []struct{ name, typ string }{
		{"Bits", "Array[0..1] of Bool"},
		{"Parts", "Array[0..2] of U2"},
		{"Parts.B", "Bool"},
		{"Parts.Sub", "U3"},
		{"Parts.Sub.C", "Word"},
		{"Inline", "Array[0..3] of Struct"},
		{"Inline.Flag", "Bool"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %#v", rows)
	}
	for i, w := range want {
		if rows[i].SymbolicName != w.name || rows[i].Type != w.typ {
			t.Fatalf("row %d = %s/%s, want %s/%s", i, rows[i].SymbolicName, rows[i].Type, w.name, w.typ)
		}
		if rows[i].ComponentType != "U1" {
			t.Fatalf("row %d component = %q, want root U1", i, rows[i].ComponentType)
		}
	}
}

func TestArrayUDTCycle(t *testing.T) {
	src := &tia.Source{
		DBs:  []tia.DataBlock{{Name: "DB", Instances: []tia.Member{{Name: "E", Type: "Loop"}}}},
		UDTs: []tia.UDT{{Name: "Loop", Members: []tia.Member{{Name: "Self", Type: "Array[0..1] of Loop"}}}},
	}
	_, _, warnings, err := InitRows(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || warnings[0].Code != "UDT_CYCLE" {
		t.Fatalf("warnings = %#v", warnings)
	}
}

func TestExpandNodesCycle(t *testing.T) {
	src := &tia.Source{
		DBs:  []tia.DataBlock{{Name: "DB", Instances: []tia.Member{{Name: "E", Type: "Loop"}}}},
		UDTs: []tia.UDT{{Name: "Loop", Members: []tia.Member{{Name: "Self", Type: "Loop"}}}},
	}
	_, _, warnings, err := InitRows(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || warnings[0].Code != "UDT_CYCLE" {
		t.Fatalf("warnings = %#v", warnings)
	}
}

func TestHasNestedTypeReferences(t *testing.T) {
	direct := []Row{
		{ComponentType: "U1", SymbolicName: "Sub", Type: "U2"},
		{ComponentType: "U2", SymbolicName: "B", Type: "Bool"},
	}
	if !HasNestedTypeReferences(direct) {
		t.Fatal("direct-member definitions should be detected")
	}
	expanded := []Row{
		{ComponentType: "U1", SymbolicName: "Sub", Type: "U2"},
		{ComponentType: "U1", SymbolicName: "Sub.B", Type: "Bool"},
	}
	if HasNestedTypeReferences(expanded) {
		t.Fatal("root-only expanded definitions should not be direct")
	}
	if !IsExpandedDefinitions(expanded) {
		t.Fatal("expanded definitions should be detected")
	}
	if IsExpandedDefinitions(direct) {
		t.Fatal("direct definitions should not be expanded")
	}
}
