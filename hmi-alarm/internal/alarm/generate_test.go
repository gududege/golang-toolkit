package alarm

import (
	"testing"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/defs"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/tia"
)

func TestGenerateNestedRelativePathAndFilters(t *testing.T) {
	src := &tia.Source{DBs: []tia.DataBlock{{
		Name: "DB_Status",
		Instances: []tia.Member{
			{Name: "DT01", Type: "U_Parent"},
		},
	}}}
	rows := []defs.Row{
		{ComponentType: "U_Parent", SymbolicName: "Direct", Type: "Bool", HMI: true, AlarmText: "Direct alarm", AlarmSeverity: "Warning"},
		{ComponentType: "U_Parent", SymbolicName: "InfoBit", Type: "Bool", HMI: true, AlarmText: "Just info", AlarmSeverity: "Info"},
		{ComponentType: "U_Parent", SymbolicName: "Sub", Type: "U_Child", HMI: true, AlarmText: "Sub group"},
		{ComponentType: "U_Parent", SymbolicName: "NoFlag", Type: "Bool", HMI: false, AlarmText: "No", AlarmSeverity: "Error"},
		{ComponentType: "U_Parent", SymbolicName: "WordAlarm", Type: "Word", HMI: true, AlarmText: "Word", AlarmSeverity: "Error"},
		{ComponentType: "U_Parent", SymbolicName: "Missing", Type: "U_Missing", HMI: true, AlarmText: "Missing"},
		{ComponentType: "U_Parent", SymbolicName: "Blocked", Type: "U_Blocked", HMI: false},
		{ComponentType: "U_Child", SymbolicName: "Child", Type: "Bool", HMI: true, AlarmText: "Child alarm", AlarmSeverity: "Error"},
		{ComponentType: "U_Blocked", SymbolicName: "Hidden", Type: "Bool", HMI: true, AlarmText: "Hidden", AlarmSeverity: "Error"},
	}
	res := Generate(src, rows)
	if len(res.Alarms) != 2 {
		t.Fatalf("alarms = %#v", res.Alarms)
	}
	if res.Alarms[0].Symbolic != "Direct" || res.Alarms[0].FullPath != "DB_Status_DT01.Direct" {
		t.Fatalf("direct alarm = %#v", res.Alarms[0])
	}
	if res.Alarms[1].Symbolic != "Sub.Child" || res.Alarms[1].FullPath != "DB_Status_DT01.Sub.Child" || res.Alarms[1].Name != "DB_Status_DT01_Sub_Child" {
		t.Fatalf("nested alarm = %#v", res.Alarms[1])
	}
	if res.SkippedInfo != 1 {
		t.Fatalf("skips: %#v", res)
	}
	var nonBool, unknown bool
	for _, w := range res.Warnings {
		if w.Code == "NON_BOOL_ALARM" {
			nonBool = true
		}
		if w.Code == "UNKNOWN_TYPE" && w.SymbolicName == "Missing" {
			unknown = true
		}
	}
	if !nonBool || !unknown {
		t.Fatalf("warnings = %#v", res.Warnings)
	}
}

func TestGenerateFromFlattenedDefinitions(t *testing.T) {
	src := &tia.Source{DBs: []tia.DataBlock{{
		Name:      "DB_Status",
		Instances: []tia.Member{{Name: "DT01", Type: "U1"}},
	}}}
	rows := []defs.Row{
		{ComponentType: "U1", SymbolicName: "Sub", Type: "U2"},
		{ComponentType: "U1", SymbolicName: "Sub.Child", Type: "Bool", HMI: true, AlarmText: "Child alarm", AlarmSeverity: "Error"},
	}
	res := Generate(src, rows)
	if len(res.Alarms) != 1 || len(res.Warnings) != 0 {
		t.Fatalf("alarms = %#v warnings = %#v", res.Alarms, res.Warnings)
	}
	a := res.Alarms[0]
	if a.Symbolic != "Sub.Child" || a.FullPath != "DB_Status_DT01.Sub.Child" || a.Name != "DB_Status_DT01_Sub_Child" {
		t.Fatalf("alarm = %#v", a)
	}
}

func TestGenerateArrayOfUDT(t *testing.T) {
	src := &tia.Source{DBs: []tia.DataBlock{{
		Name:      "DB_Status",
		Instances: []tia.Member{{Name: "DT01", Type: "U1"}},
	}}}
	expanded := []defs.Row{
		{ComponentType: "U1", SymbolicName: "Parts", Type: "Array[0..2] of U2"},
		{ComponentType: "U1", SymbolicName: "Parts.Bit", Type: "Bool", HMI: true, AlarmText: "Array alarm", AlarmSeverity: "Error"},
	}
	res := Generate(src, expanded)
	if len(res.Alarms) != 1 || len(res.Warnings) != 0 {
		t.Fatalf("expanded alarms = %#v warnings = %#v", res.Alarms, res.Warnings)
	}
	if res.Alarms[0].Symbolic != "Parts.Bit" || res.Alarms[0].FullPath != "DB_Status_DT01.Parts.Bit" {
		t.Fatalf("expanded alarm = %#v", res.Alarms[0])
	}

	legacy := []defs.Row{
		{ComponentType: "U1", SymbolicName: "Parts", Type: "Array[0..2] of U2", HMI: true},
		{ComponentType: "U2", SymbolicName: "Bit", Type: "Bool", HMI: true, AlarmText: "Array alarm", AlarmSeverity: "Error"},
	}
	res = Generate(src, legacy)
	if len(res.Alarms) != 1 || len(res.Warnings) != 0 {
		t.Fatalf("legacy alarms = %#v warnings = %#v", res.Alarms, res.Warnings)
	}
	if res.Alarms[0].Symbolic != "Parts.Bit" {
		t.Fatalf("legacy alarm = %#v", res.Alarms[0])
	}
}

func TestGenerateCycleAndEmptyText(t *testing.T) {
	src := &tia.Source{DBs: []tia.DataBlock{{Name: "DB", Instances: []tia.Member{{Name: "E", Type: "Loop"}}}}}
	rows := []defs.Row{
		{ComponentType: "Loop", SymbolicName: "Self", Type: "Loop", HMI: true},
		{ComponentType: "Loop", SymbolicName: "Empty", Type: "Bool", HMI: true, AlarmSeverity: "Error"},
	}
	res := Generate(src, rows)
	if len(res.Alarms) != 0 || res.SkippedEmptyText != 1 {
		t.Fatalf("result = %#v", res)
	}
	found := false
	for _, w := range res.Warnings {
		if w.Code == "UDT_CYCLE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("cycle warning missing: %#v", res.Warnings)
	}
}

func TestSanitizeName(t *testing.T) {
	in := `DB_X#A$B*C%D.E/F;G?H[I]J` + "`" + `K~L"M`
	want := "DB_X_A_B_C_D_E_F_G_H_I_J_K_L_M"
	if got := SanitizeName(in); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
