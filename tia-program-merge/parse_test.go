package main

import (
	"strings"
	"testing"
)

func TestParseBlocksMulti(t *testing.T) {
	input := strings.Join([]string{
		"// leading comment",
		`TYPE "UDT_A"`,
		"TITLE = % version: 1.2 % CN: 42",
		"VERSION : 0.1",
		"   STRUCT",
		"      X : Bool;",
		"   END_STRUCT;",
		"END_TYPE",
		"",
		`FUNCTION_BLOCK "FB_A"`,
		"VERSION : 0.3",
		"END_FUNCTION_BLOCK",
		"",
		`FUNCTION "FC_A" : Void`,
		"END_FUNCTION",
		"",
		`DATA_BLOCK "DB_A"`,
		"   STRUCT",
		"   END_STRUCT;",
		"END_DATA_BLOCK",
		"",
		`ORGANIZATION_BLOCK "OB_A"`,
		"BEGIN",
		"END_ORGANIZATION_BLOCK",
	}, "\n")

	blocks, err := parseBlocks(input)
	if err != nil {
		t.Fatalf("parseBlocks: %v", err)
	}
	if len(blocks) != 5 {
		t.Fatalf("got %d blocks, want 5", len(blocks))
	}

	want := []struct {
		name    string
		typ     BlockType
		version string
		cn      int
	}{
		{"UDT_A", BlockTypeTYPE, "1.2", 42},
		{"FB_A", BlockTypeFunctionBlock, "0.3", 0},
		{"FC_A", BlockTypeFunction, "", 0},
		{"DB_A", BlockTypeDataBlock, "", 0},
		{"OB_A", BlockTypeOrganizationBlock, "", 0},
	}
	for i, w := range want {
		b := blocks[i]
		if b.Name != w.name || b.BlockType != w.typ {
			t.Errorf("block %d: got (%q, %q), want (%q, %q)", i, b.Name, b.BlockType, w.name, w.typ)
		}
		if b.Version != w.version {
			t.Errorf("block %q: version = %q, want %q", w.name, b.Version, w.version)
		}
		if b.CompileNumber != w.cn {
			t.Errorf("block %q: compile number = %d, want %d", w.name, b.CompileNumber, w.cn)
		}
	}

	wantBody := strings.Join([]string{
		`TYPE "UDT_A"`,
		"TITLE = % version: 1.2 % CN: 42",
		"VERSION : 0.1",
		"   STRUCT",
		"      X : Bool;",
		"   END_STRUCT;",
		"END_TYPE",
	}, "\r\n")
	if blocks[0].Body != wantBody {
		t.Errorf("UDT body mismatch:\n got: %q\nwant: %q", blocks[0].Body, wantBody)
	}
}

func TestParseBlocksReturnsAllDuplicates(t *testing.T) {
	input := strings.Join([]string{
		`FUNCTION_BLOCK "FB_Dup"`,
		"VERSION : 0.1",
		"END_FUNCTION_BLOCK",
		"",
		`FUNCTION_BLOCK "FB_Dup"`,
		"VERSION : 0.2",
		"END_FUNCTION_BLOCK",
	}, "\n")

	blocks, err := parseBlocks(input)
	if err != nil {
		t.Fatalf("parseBlocks: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2 occurrences", len(blocks))
	}
	if blocks[0].Version != "0.1" || blocks[1].Version != "0.2" {
		t.Errorf("unexpected versions: %q, %q", blocks[0].Version, blocks[1].Version)
	}
}

func TestParseBlocksMissingEnd(t *testing.T) {
	_, err := parseBlocks("TYPE \"UDT_Broken\"\nVERSION : 0.1\n   STRUCT\nEND_STRUCT;\n")
	if err == nil {
		t.Fatal("expected error for block without END_TYPE")
	}
	if !strings.Contains(err.Error(), "UDT_Broken") || !strings.Contains(err.Error(), "END_TYPE") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestParseBlocksEmpty(t *testing.T) {
	blocks, err := parseBlocks("// just a comment\n")
	if err != nil {
		t.Fatalf("parseBlocks: %v", err)
	}
	if len(blocks) != 0 {
		t.Fatalf("got %d blocks, want 0", len(blocks))
	}
}
