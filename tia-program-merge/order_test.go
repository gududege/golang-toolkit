package main

import (
	"strings"
	"testing"
)

func mkBlock(name string, typ BlockType, seq int, body string) Block {
	if body == "" {
		body = string(typ) + ` "` + name + `"`
	}
	return Block{Name: name, BlockType: typ, Sequence: seq, Body: body}
}

func TestClassifyBlocks(t *testing.T) {
	blocks := []Block{
		mkBlock("UDT_A", BlockTypeTYPE, 1, "TYPE \"UDT_A\"\r\nEND_TYPE"),
		mkBlock("DB_VAR", BlockTypeDataBlock, 2, "DATA_BLOCK \"DB_VAR\"\r\nVAR\r\nEND_VAR\r\nEND_DATA_BLOCK"),
		mkBlock("DB_STRUCT", BlockTypeDataBlock, 3, "DATA_BLOCK \"DB_STRUCT\"\r\nSTRUCT\r\nEND_STRUCT;\r\nEND_DATA_BLOCK"),
		mkBlock("DB_UDT", BlockTypeDataBlock, 4, "DATA_BLOCK \"DB_UDT\"\r\n\"UDT_A\"\r\nBEGIN\r\nEND_DATA_BLOCK"),
		mkBlock("DI_FB", BlockTypeDataBlock, 5, "DATA_BLOCK \"DI_FB\"\r\n\"FB_A\"\r\nBEGIN\r\nEND_DATA_BLOCK"),
		mkBlock("DI_Fallback", BlockTypeDataBlock, 6, "DATA_BLOCK \"DI_Fallback\"\r\n\"Unknown_Type\"\r\nEND_DATA_BLOCK"),
		mkBlock("FB_A", BlockTypeFunctionBlock, 7, ""),
		mkBlock("FC_A", BlockTypeFunction, 8, ""),
		mkBlock("OB_A", BlockTypeOrganizationBlock, 9, ""),
	}

	cats := classifyBlocks(blocks)
	want := map[string]blockCategory{
		"UDT_A":       catUDT,
		"DB_VAR":      catGlobalDB,
		"DB_STRUCT":   catGlobalDB,
		"DB_UDT":      catGlobalDB,
		"DI_FB":       catInstanceDB,
		"DI_Fallback": catInstanceDB,
		"FB_A":        catFunctionBlock,
		"FC_A":        catFunction,
		"OB_A":        catOB,
	}
	for name, w := range want {
		if cats[name] != w {
			t.Errorf("classify %s = %v, want %v", name, cats[name], w)
		}
	}
}

func TestOrderBlocksFixedTypeOrder(t *testing.T) {
	blocks := []Block{
		mkBlock("OB_A", BlockTypeOrganizationBlock, 1, "ORGANIZATION_BLOCK \"OB_A\"\r\nEND_ORGANIZATION_BLOCK"),
		mkBlock("DI_A", BlockTypeDataBlock, 2, "DATA_BLOCK \"DI_A\"\r\n\"FB_A\"\r\nEND_DATA_BLOCK"),
		mkBlock("FB_A", BlockTypeFunctionBlock, 3, "FUNCTION_BLOCK \"FB_A\"\r\nEND_FUNCTION_BLOCK"),
		mkBlock("FC_A", BlockTypeFunction, 4, "FUNCTION \"FC_A\"\r\nEND_FUNCTION"),
		mkBlock("DB_A", BlockTypeDataBlock, 5, "DATA_BLOCK \"DB_A\"\r\nVAR\r\nEND_VAR\r\nEND_DATA_BLOCK"),
		mkBlock("UDT_A", BlockTypeTYPE, 6, "TYPE \"UDT_A\"\r\nEND_TYPE"),
	}

	log, buf := newTestLogger(levelDebug)
	ordered := orderBlocks(blocks, classifyBlocks(blocks), log)

	got := namesOf(ordered)
	want := []string{"UDT_A", "DB_A", "FC_A", "FB_A", "DI_A", "OB_A"}
	assertNames(t, got, want)
	if strings.Contains(buf.String(), "circular") {
		t.Errorf("unexpected cycle warning: %s", buf.String())
	}
}

func TestOrderBlocksDependencyBeforeDependent(t *testing.T) {
	// FC_Main references FB_Sub and UDT_T; FB_Sub references UDT_T.
	blocks := []Block{
		mkBlock("FC_Main", BlockTypeFunction, 1, "FUNCTION \"FC_Main\"\r\n// calls FB_Sub\r\n// uses UDT_T\r\nEND_FUNCTION"),
		mkBlock("FB_Sub", BlockTypeFunctionBlock, 2, "FUNCTION_BLOCK \"FB_Sub\"\r\n// uses UDT_T\r\nEND_FUNCTION_BLOCK"),
		mkBlock("UDT_T", BlockTypeTYPE, 3, "TYPE \"UDT_T\"\r\nEND_TYPE"),
	}
	log, _ := newTestLogger(levelDebug)
	ordered := orderBlocks(blocks, classifyBlocks(blocks), log)
	assertNames(t, namesOf(ordered), []string{"UDT_T", "FB_Sub", "FC_Main"})
}

func TestOrderBlocksSameCategoryImportOrder(t *testing.T) {
	blocks := []Block{
		mkBlock("FB_Second", BlockTypeFunctionBlock, 2, "FUNCTION_BLOCK \"FB_Second\"\r\nEND_FUNCTION_BLOCK"),
		mkBlock("FB_First", BlockTypeFunctionBlock, 1, "FUNCTION_BLOCK \"FB_First\"\r\nEND_FUNCTION_BLOCK"),
		mkBlock("FC_One", BlockTypeFunction, 3, "FUNCTION \"FC_One\"\r\nEND_FUNCTION"),
		mkBlock("FC_Two", BlockTypeFunction, 4, "FUNCTION \"FC_Two\"\r\nEND_FUNCTION"),
	}
	log, _ := newTestLogger(levelDebug)
	ordered := orderBlocks(blocks, classifyBlocks(blocks), log)
	assertNames(t, namesOf(ordered), []string{"FC_One", "FC_Two", "FB_First", "FB_Second"})
}

func TestOrderBlocksSelfReferenceIgnored(t *testing.T) {
	blocks := []Block{
		mkBlock("FB_Self", BlockTypeFunctionBlock, 1, "FUNCTION_BLOCK \"FB_Self\"\r\n// recursive FB_Self call\r\nEND_FUNCTION_BLOCK"),
	}
	log, buf := newTestLogger(levelDebug)
	ordered := orderBlocks(blocks, classifyBlocks(blocks), log)
	assertNames(t, namesOf(ordered), []string{"FB_Self"})
	if strings.Contains(buf.String(), "circular") {
		t.Errorf("self reference should not be reported as cycle: %s", buf.String())
	}
}

func TestOrderBlocksUnknownReferenceIgnored(t *testing.T) {
	blocks := []Block{
		mkBlock("FC_A", BlockTypeFunction, 1, "FUNCTION \"FC_A\"\r\n// Missing_Block\r\nEND_FUNCTION"),
	}
	log, buf := newTestLogger(levelDebug)
	ordered := orderBlocks(blocks, classifyBlocks(blocks), log)
	assertNames(t, namesOf(ordered), []string{"FC_A"})
	if strings.Contains(buf.String(), "circular") {
		t.Errorf("unknown reference should not be reported as cycle: %s", buf.String())
	}
}

func TestOrderBlocksCycleWarningAndDeterministic(t *testing.T) {
	blocks := []Block{
		mkBlock("FB_A", BlockTypeFunctionBlock, 2, "FUNCTION_BLOCK \"FB_A\"\r\n// calls FB_B\r\nEND_FUNCTION_BLOCK"),
		mkBlock("FB_B", BlockTypeFunctionBlock, 3, "FUNCTION_BLOCK \"FB_B\"\r\n// calls FB_A\r\nEND_FUNCTION_BLOCK"),
		mkBlock("UDT_T", BlockTypeTYPE, 1, "TYPE \"UDT_T\"\r\nEND_TYPE"),
	}

	log1, buf1 := newTestLogger(levelDebug)
	ordered1 := orderBlocks(blocks, classifyBlocks(blocks), log1)
	if !strings.Contains(buf1.String(), "circular reference detected") {
		t.Errorf("expected cycle warning, got: %s", buf1.String())
	}
	if len(ordered1) != 3 {
		t.Fatalf("got %d blocks, want 3 (no blocks may be dropped)", len(ordered1))
	}

	log2, _ := newTestLogger(levelDebug)
	ordered2 := orderBlocks(blocks, classifyBlocks(blocks), log2)
	assertNames(t, namesOf(ordered1), namesOf(ordered2))
	if namesOf(ordered1)[0] != "UDT_T" {
		t.Errorf("UDT should be emitted before cyclic blocks: %v", namesOf(ordered1))
	}
}

func namesOf(blocks []Block) []string {
	out := make([]string, len(blocks))
	for i, b := range blocks {
		out[i] = b.Name
	}
	return out
}

func assertNames(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d blocks %v, want %d %v", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("order[%d] = %q, want %q (full: %v)", i, got[i], want[i], got)
		}
	}
}
