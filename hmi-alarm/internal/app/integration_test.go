package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/defs"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/logjson"

	"github.com/xuri/excelize/v2"
)

func samplePath(name string) string {
	return filepath.Join("..", "..", name)
}

func requireSamples(t *testing.T) {
	t.Helper()
	for _, n := range []string{"DB_Status.db", "UDT_提取与对比工具.xlsm", "HMI_Alarm_Generator.xlsm"} {
		if _, err := os.Stat(samplePath(n)); err != nil {
			t.Skipf("sample file %s is not available", n)
		}
	}
}

func TestInitOnSample(t *testing.T) {
	requireSamples(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "alarm-defs.xlsx")
	logPath := filepath.Join(dir, "init.json")
	if err := RunInit(InitOptions{
		DBFiles: []string{samplePath("DB_Status.db")},
		OutPath: out,
		LogPath: logPath,
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := defs.ReadRows(out, defs.SheetName)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1288 {
		t.Fatalf("members = %d, want 1288", len(rows))
	}
	commented := 0
	convSWS := 0
	intermediate, leaf := false, false
	for _, r := range rows {
		if r.UpdateStatus != "" || r.SCADA || r.HMI || r.AlarmText != "" || r.RemedyText != "" || r.AlarmSeverity != "" {
			t.Fatalf("initial row is not blank/active: %#v", r)
		}
		if r.TIAComment != "" {
			commented++
		}
		if r.ComponentType == "UDT_Conv_SWS_Status" {
			convSWS++
			if r.SymbolicName == "Roller_Module_1" && r.Type == "UDT_SWS_Roller_Module_Status" {
				intermediate = true
			}
			if r.SymbolicName == "Roller_Module_1.WN_Modbus_Com_Error" && r.Type == "Bool" {
				leaf = true
			}
		}
		if r.ComponentType == "UDT_SWS_Roller_Module_Status" || r.ComponentType == "UDT_SWS_Servo_Status" {
			t.Fatalf("helper UDT must not be a separate root: %#v", r)
		}
	}
	if commented == 0 {
		t.Fatal("expected TIA comments to be copied")
	}
	if convSWS != 349 {
		t.Fatalf("UDT_Conv_SWS_Status nodes = %d, want 349", convSWS)
	}
	if !intermediate || !leaf {
		t.Fatalf("intermediate=%v leaf=%v", intermediate, leaf)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	var il logjson.InitLog
	if err := json.Unmarshal(data, &il); err != nil {
		t.Fatal(err)
	}
	if il.Command != "init" || il.Summary.Types != 29 || il.Summary.Members != 1288 || il.Status != "success" {
		t.Fatalf("log = %#v", il)
	}

	updated := filepath.Join(dir, "updated.xlsx")
	updateLog := filepath.Join(dir, "update.json")
	if err := RunUpdate(UpdateOptions{
		DBFiles:  []string{samplePath("DB_Status.db")},
		DefsPath: out,
		OutPath:  updated,
		LogPath:  updateLog,
	}); err != nil {
		t.Fatal(err)
	}
	ud, err := os.ReadFile(updateLog)
	if err != nil {
		t.Fatal(err)
	}
	var ul logjson.UpdateLog
	if err := json.Unmarshal(ud, &ul); err != nil {
		t.Fatal(err)
	}
	if ul.Summary.Added != 0 || ul.Summary.Removed != 0 || ul.Summary.Updated != 0 || ul.Summary.UDTRemoved != 0 || len(ul.Warnings) != 0 {
		t.Fatalf("update after init is not clean: summary=%#v warnings=%#v", ul.Summary, ul.Warnings)
	}
}

func TestGenerateFromInitializedAllNodeDefinitions(t *testing.T) {
	requireSamples(t)
	dir := t.TempDir()
	initOut := filepath.Join(dir, "alarm-defs.xlsx")
	if err := RunInit(InitOptions{
		DBFiles: []string{samplePath("DB_Status.db")},
		OutPath: initOut,
		LogPath: filepath.Join(dir, "init.json"),
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := defs.ReadRows(initOut, defs.SheetName)
	if err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		r := &rows[i]
		if r.ComponentType != "UDT_Conv_SWS_Status" {
			continue
		}
		if r.SymbolicName == "OL_Manual_Mode" || r.SymbolicName == "Roller_Module_1.WN_Modbus_Com_Error" {
			r.HMI = true
			r.AlarmText = "Test " + r.SymbolicName
			r.AlarmSeverity = "Error"
		}
	}
	filled := filepath.Join(dir, "filled.xlsx")
	if err := defs.WriteRows(filled, rows); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "HMI.xlsx")
	logPath := filepath.Join(dir, "generate.json")
	if err := RunGenerate(GenerateOptions{
		DBFiles:       []string{samplePath("DB_Status.db")},
		DefsPath:      filled,
		DefsSheet:     defs.SheetName,
		TemplatePath:  samplePath("HMI_Alarm_Generator.xlsm"),
		TemplateSheet: "CFG-DiscreteAlarms",
		OutPath:       out,
		LogPath:       logPath,
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	var gl logjson.GenerateLog
	if err := json.Unmarshal(data, &gl); err != nil {
		t.Fatal(err)
	}
	if gl.Counts.Alarms != 8 || gl.Counts.Warnings != 0 {
		t.Fatalf("log = %#v", gl)
	}
	generated := mustRows(t, out, "HMI_Alarms")
	seen := map[string]bool{}
	for _, r := range generated[1:] {
		seen[r[5]] = true
	}
	for _, want := range []string{
		"DB_Status_DT01.OL_Manual_Mode",
		"DB_Status_DT01.Roller_Module_1.WN_Modbus_Com_Error",
		"DB_Status_DT04.Roller_Module_1.WN_Modbus_Com_Error",
	} {
		if !seen[want] {
			t.Fatalf("missing generated path %s", want)
		}
	}
}

func TestUpdateIsIdempotentOnSample(t *testing.T) {
	requireSamples(t)
	dir := t.TempDir()
	out1 := filepath.Join(dir, "defs1.xlsx")
	log1 := filepath.Join(dir, "update1.json")
	if err := RunUpdate(UpdateOptions{
		DBFiles:   []string{samplePath("DB_Status.db")},
		DefsPath:  samplePath("UDT_提取与对比工具.xlsm"),
		DefsSheet: "旧udt",
		OutPath:   out1,
		LogPath:   log1,
	}); err != nil {
		t.Fatal(err)
	}
	out2 := filepath.Join(dir, "defs2.xlsx")
	log2 := filepath.Join(dir, "update2.json")
	if err := RunUpdate(UpdateOptions{
		DBFiles:   []string{samplePath("DB_Status.db")},
		DefsPath:  out1,
		DefsSheet: "Alarm_UDT",
		OutPath:   out2,
		LogPath:   log2,
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(log2)
	if err != nil {
		t.Fatal(err)
	}
	var got logjson.UpdateLog
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Summary.Added != 0 || got.Summary.Removed != 0 || got.Summary.Updated != 0 || got.Summary.UDTRemoved != 0 {
		t.Fatalf("second update is not idempotent: %#v", got.Summary)
	}
}

func TestGenerateMatchesSampleWorkbook(t *testing.T) {
	requireSamples(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "HMI_Alarms.xlsx")
	logPath := filepath.Join(dir, "generate.json")
	if err := RunGenerate(GenerateOptions{
		DBFiles:       []string{samplePath("DB_Status.db")},
		DefsPath:      samplePath("HMI_Alarm_Generator.xlsm"),
		DefsSheet:     "Input-Alarm_UDT",
		TemplatePath:  samplePath("HMI_Alarm_Generator.xlsm"),
		TemplateSheet: "CFG-DiscreteAlarms",
		OutPath:       out,
		LogPath:       logPath,
	}); err != nil {
		t.Fatal(err)
	}

	oldRows := mustRows(t, samplePath("HMI_Alarm_Generator.xlsm"), "Output-HMI_Alarms")
	newRows := mustRows(t, out, "HMI_Alarms")
	if len(newRows) != len(oldRows) {
		t.Fatalf("row count: got %d, want %d", len(newRows), len(oldRows))
	}
	byPath := make(map[string][]string, len(oldRows)-1)
	for _, r := range oldRows[1:] {
		byPath[r[5]] = r
	}
	for _, r := range newRows[1:] {
		o, ok := byPath[r[5]]
		if !ok {
			t.Fatalf("unexpected alarm %s", r[5])
		}
		for i := range o {
			nv := ""
			if i < len(r) {
				nv = r[i]
			}
			if nv != o[i] {
				t.Fatalf("column %d for %s: got %q, want %q", i+1, r[5], nv, o[i])
			}
		}
	}
	if len(oldRows[0]) != len(newRows[0]) {
		t.Fatalf("column count: got %d, want %d", len(newRows[0]), len(oldRows[0]))
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	var gl logjson.GenerateLog
	if err := json.Unmarshal(data, &gl); err != nil {
		t.Fatal(err)
	}
	if gl.Status != "success" || gl.Counts.Alarms != 3107 || gl.Counts.Warnings != 0 {
		t.Fatalf("log = %#v", gl)
	}
}

func mustRows(t *testing.T, path, sheet string) [][]string {
	t.Helper()
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
