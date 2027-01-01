package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func TestParseSourceBlocks(t *testing.T) {
	input := strings.Join([]string{
		"// header comment",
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
		"   VAR",
		"   END_VAR",
		"END_FUNCTION_BLOCK",
		"",
		`FUNCTION "FC_A"`,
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

	blocks, err := parseSource(input)
	if err != nil {
		t.Fatalf("parseSource: %v", err)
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
		if b.AppendNumber != i+1 {
			t.Errorf("block %q: append number = %d, want %d", w.name, b.AppendNumber, i+1)
		}
	}

	udt := blocks[0].Body
	if strings.Contains(udt, "\n") && !strings.Contains(udt, "\r\n") {
		t.Errorf("block body should use CRLF: %q", udt)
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
	if udt != wantBody {
		t.Errorf("UDT body mismatch:\n got: %q\nwant: %q", udt, wantBody)
	}
}

func TestParseSourceDuplicateNameKeepsLast(t *testing.T) {
	input := strings.Join([]string{
		`FUNCTION_BLOCK "FB_Dup"`,
		"VERSION : 0.1",
		"END_FUNCTION_BLOCK",
		"",
		`FUNCTION "FC_Other"`,
		"END_FUNCTION",
		"",
		`FUNCTION_BLOCK "FB_Dup"`,
		"VERSION : 0.2",
		"END_FUNCTION_BLOCK",
	}, "\n")

	blocks, err := parseSource(input)
	if err != nil {
		t.Fatalf("parseSource: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(blocks))
	}
	if blocks[0].Name != "FC_Other" {
		t.Errorf("first block = %q, want FC_Other (duplicate removed and re-appended)", blocks[0].Name)
	}
	if blocks[1].Name != "FB_Dup" || blocks[1].Version != "0.2" {
		t.Errorf("last block = %q version %q, want FB_Dup version 0.2", blocks[1].Name, blocks[1].Version)
	}
}

func TestParseSourceMissingEnd(t *testing.T) {
	input := "TYPE \"UDT_Broken\"\nVERSION : 0.1\n   STRUCT\nEND_STRUCT;\n"
	_, err := parseSource(input)
	if err == nil {
		t.Fatal("expected error for block without END_TYPE")
	}
	if !strings.Contains(err.Error(), "UDT_Broken") || !strings.Contains(err.Error(), "END_TYPE") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestParseSourceEmpty(t *testing.T) {
	blocks, err := parseSource("")
	if err != nil {
		t.Fatalf("parseSource: %v", err)
	}
	if len(blocks) != 0 {
		t.Fatalf("got %d blocks, want 0", len(blocks))
	}
}

func TestDecodeTextBOMs(t *testing.T) {
	text := "TYPE \"X\"\nEND_TYPE\n"

	utf8BOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte(text)...)
	if got := decodeText(utf8BOM); got != text {
		t.Errorf("UTF-8 BOM decode = %q, want %q", got, text)
	}

	u16 := utf16.Encode([]rune(text))
	le := []byte{0xFF, 0xFE}
	be := []byte{0xFE, 0xFF}
	for _, r := range u16 {
		le = binary.LittleEndian.AppendUint16(le, r)
		be = binary.BigEndian.AppendUint16(be, r)
	}
	if got := decodeText(le); got != text {
		t.Errorf("UTF-16LE decode = %q, want %q", got, text)
	}
	if got := decodeText(be); got != text {
		t.Errorf("UTF-16BE decode = %q, want %q", got, text)
	}

	u32le := []byte{0xFF, 0xFE, 0x00, 0x00}
	for _, r := range []rune(text) {
		u32le = binary.LittleEndian.AppendUint32(u32le, uint32(r))
	}
	if got := decodeText(u32le); got != text {
		t.Errorf("UTF-32LE decode = %q, want %q", got, text)
	}
}

func TestSplitFileToDirGrouped(t *testing.T) {
	dir := t.TempDir()
	blocks := []Source{
		{Name: "UDT_A", BlockType: BlockTypeTYPE, Body: "TYPE \"UDT_A\"\r\nEND_TYPE"},
		{Name: "FC_A", BlockType: BlockTypeFunction, Body: "FUNCTION \"FC_A\"\r\nEND_FUNCTION"},
	}
	log := &logger{level: levelError, console: io.Discard}
	out := filepath.Join(dir, "out")

	if err := splitFileToDir("source.scl", out, true, blocks, log); err != nil {
		t.Fatalf("splitFileToDir: %v", err)
	}

	wantFiles := map[string]string{
		filepath.Join(out, "TYPE", "UDT_A.scl"):    blocks[0].Body,
		filepath.Join(out, "FUNCTION", "FC_A.scl"): blocks[1].Body,
	}
	for p, want := range wantFiles {
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		if string(got) != want {
			t.Errorf("%s content = %q, want %q", p, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "DATA_BLOCK")); !os.IsNotExist(err) {
		t.Errorf("empty type directory should not be created")
	}
}

func TestSplitFileToDirFlat(t *testing.T) {
	dir := t.TempDir()
	blocks := []Source{
		{Name: "UDT_A", BlockType: BlockTypeTYPE, Body: "body-a"},
		{Name: "DB_A", BlockType: BlockTypeDataBlock, Body: "body-b"},
	}
	log := &logger{level: levelError, console: io.Discard}
	out := filepath.Join(dir, "out")

	if err := splitFileToDir("source.scl", out, false, blocks, log); err != nil {
		t.Fatalf("splitFileToDir: %v", err)
	}
	for _, name := range []string{"UDT_A.scl", "DB_A.scl"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Errorf("expected flat output file %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "TYPE")); !os.IsNotExist(err) {
		t.Errorf("grouped directory should not exist in flat mode")
	}
}

func TestSplitFileToDirNoBlocksCreatesNothing(t *testing.T) {
	dir := t.TempDir()
	log := &logger{level: levelError, console: io.Discard}
	out := filepath.Join(dir, "out")
	if err := splitFileToDir("source.scl", out, true, nil, log); err != nil {
		t.Fatalf("splitFileToDir: %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("output directory should not be created when there are no blocks")
	}
}

func TestRunEndToEndDefaultOutput(t *testing.T) {
	dir := t.TempDir()
	input := writeTempFile(t, dir, "src.scl", strings.Join([]string{
		`TYPE "UDT_A"`,
		"VERSION : 0.1",
		"END_TYPE",
		"",
		`FUNCTION "FC_A"`,
		"END_FUNCTION",
	}, "\n"))

	var stdout, stderr bytes.Buffer
	code := run([]string{"-i", input}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run exit code = %d, stderr: %s", code, stderr.String())
	}

	outDir := filepath.Join(dir, "src_Split")
	for _, rel := range []string{
		filepath.Join("TYPE", "UDT_A.scl"),
		filepath.Join("FUNCTION", "FC_A.scl"),
	} {
		p := filepath.Join(outDir, rel)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("expected output %s: %v", p, err)
		}
		if !strings.Contains(string(data), "\r\n") {
			t.Errorf("%s should contain CRLF line endings", p)
		}
	}
}

func TestRunPositionalCompatibility(t *testing.T) {
	dir := t.TempDir()
	input := writeTempFile(t, dir, "src.scl", "FUNCTION \"FC_A\"\nEND_FUNCTION\n")
	out := filepath.Join(dir, "custom_out")

	var stdout, stderr bytes.Buffer
	code := run([]string{input, out, "-ll", "Error"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run exit code = %d, stderr: %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "FUNCTION", "FC_A.scl")); err != nil {
		t.Fatalf("expected grouped output for positional invocation: %v", err)
	}
}

func TestRunGroupFlagFalse(t *testing.T) {
	dir := t.TempDir()
	input := writeTempFile(t, dir, "src.scl", "FUNCTION \"FC_A\"\nEND_FUNCTION\n")
	out := filepath.Join(dir, "flat")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-i", input, "-o", out, "--group=false"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run exit code = %d, stderr: %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "FC_A.scl")); err != nil {
		t.Fatalf("expected flat output file: %v", err)
	}
}

func TestRunErrors(t *testing.T) {
	dir := t.TempDir()
	input := writeTempFile(t, dir, "src.scl", "FUNCTION \"FC_A\"\nEND_FUNCTION\n")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no input", nil, exitUsage},
		{"unknown flag", []string{"--bogus"}, exitUsage},
		{"invalid log level", []string{"--log-level", "bogus", "-i", input}, exitUsage},
		{"missing input file", []string{"-i", filepath.Join(dir, "missing.scl")}, exitRuntime},
		{"parse error", []string{"-i", writeTempFile(t, dir, "broken.scl", "TYPE \"X\"\n")}, exitRuntime},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(tc.args, &stdout, &stderr); got != tc.want {
				t.Errorf("exit code = %d, want %d; stderr: %s", got, tc.want, stderr.String())
			}
		})
	}
}

func TestParseLogLevel(t *testing.T) {
	cases := map[string]logLevel{
		"Verbose":     levelVerbose,
		"debug":       levelDebug,
		"Information": levelInfo,
		"warn":        levelWarn,
		"Error":       levelError,
		"FATAL":       levelFatal,
	}
	for in, want := range cases {
		got, err := parseLogLevel(in)
		if err != nil {
			t.Errorf("parseLogLevel(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("parseLogLevel(%q) = %v, want %v", in, got, want)
		}
	}
	if _, err := parseLogLevel("bogus"); err == nil {
		t.Error("expected error for invalid level")
	}
}
