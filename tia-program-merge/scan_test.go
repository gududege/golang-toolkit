package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestIsAllowedExt(t *testing.T) {
	cases := map[string]bool{
		"a.scl":   true,
		"a.SCL":   true,
		"a.awl":   true,
		"a.AwL":   true,
		"a.udt":   true,
		"a.DB":    true,
		"a.txt":   false,
		"a.s7dcl": false,
		"a":       false,
		"a.db2":   false,
	}
	for p, want := range cases {
		if got := isAllowedExt(p); got != want {
			t.Errorf("isAllowedExt(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestIsLikelyText(t *testing.T) {
	text := "TYPE \"X\"\r\n// 中文注释\r\nEND_TYPE\r\n"

	utf8BOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte(text)...)

	units := utf16.Encode([]rune(text))
	u16le := []byte{0xFF, 0xFE}
	u16be := []byte{0xFE, 0xFF}
	for _, u := range units {
		u16le = binary.LittleEndian.AppendUint16(u16le, u)
		u16be = binary.BigEndian.AppendUint16(u16be, u)
	}
	u32le := []byte{0xFF, 0xFE, 0x00, 0x00, 'A', 0, 0, 0}

	cases := []struct {
		name string
		data []byte
		want bool
	}{
		{"empty", nil, true},
		{"ascii", []byte("TYPE \"X\"\nEND_TYPE\n"), true},
		{"utf8 chinese", []byte(text), true},
		{"utf8 bom", utf8BOM, true},
		{"utf16le bom", u16le, true},
		{"utf16be bom", u16be, true},
		{"utf32le rejected", u32le, false},
		{"nul byte", []byte("TYPE\x00\"X\""), false},
		{"control char", []byte("TYPE \"X\"\x01"), false},
		{"invalid utf8", []byte{'a', 0xC3, 0x28}, false},
		{"utf16le background", []byte{0xFF, 0xFE, 0x00, 0x00, 0x01, 0x00}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isLikelyText(tc.data); got != tc.want {
				t.Errorf("isLikelyText(%q) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestIsLikelyTextTruncatedPrefix(t *testing.T) {
	// Build a file longer than sniffLimit whose first line is pure text, with a
	// multi-byte character straddling the sniff limit.
	long := "// " + strings.Repeat("中", sniffLimit) + "\n"
	if !isLikelyText([]byte(long)) {
		t.Error("text with multi-byte chars at sniff boundary should be accepted")
	}
}

func TestWalkSourceFilesRecursiveAndOrdered(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("b/SECOND.SCL", "x")
	writeFile("a/first.scl", "x")
	writeFile("a/nested/third.db", "x")
	writeFile("ignore.txt", "x")

	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "z.awl"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := walkSourceFiles([]string{dir, other})
	if err != nil {
		t.Fatalf("walkSourceFiles: %v", err)
	}
	want := []string{
		filepath.Join(dir, "a", "first.scl"),
		filepath.Join(dir, "a", "nested", "third.db"),
		filepath.Join(dir, "b", "SECOND.SCL"),
		filepath.Join(other, "z.awl"),
	}
	if len(files) != len(want) {
		t.Fatalf("got %d files (%v), want %d", len(files), files, len(want))
	}
	for i := range want {
		if files[i] != want[i] {
			t.Errorf("file %d = %s, want %s", i, files[i], want[i])
		}
	}
}

func TestWalkSourceFilesErrors(t *testing.T) {
	if _, err := walkSourceFiles([]string{filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Error("expected error for missing scan path")
	}
	f := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := walkSourceFiles([]string{f}); err == nil {
		t.Error("expected error for non-directory scan path")
	}
}

func TestScanSourceBlocksSkipsBinaryAndBroken(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ok.scl", []byte("FUNCTION \"FC_A\"\nEND_FUNCTION\n\nFUNCTION \"FC_B\"\nEND_FUNCTION\n"))
	write("broken.scl", []byte("TYPE \"UDT_Broken\"\nVERSION : 0.1\n"))
	write("binary.scl", []byte{0x00, 0x01, 0x02, 0xFF})
	write("empty.scl", []byte("// no blocks\n"))
	write("ignored.txt", []byte("FUNCTION \"FC_Ignored\"\nEND_FUNCTION\n"))

	log, buf := newTestLogger(levelDebug)
	blocks, stats, err := scanSourceBlocks([]string{dir}, log)
	if err != nil {
		t.Fatalf("scanSourceBlocks: %v", err)
	}

	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2: %v", len(blocks), blocks)
	}
	if blocks[0].Name != "FC_A" || blocks[0].Sequence != 1 || blocks[1].Sequence != 2 {
		t.Errorf("unexpected blocks/sequences: %+v", blocks)
	}
	if stats.CandidateFiles != 4 {
		t.Errorf("CandidateFiles = %d, want 4", stats.CandidateFiles)
	}
	if stats.NonTextSkipped != 1 || stats.ParseFailed != 1 || stats.EmptyFiles != 1 {
		t.Errorf("unexpected stats: %+v", stats)
	}
	if !strings.Contains(buf.String(), "skip non-text file") {
		t.Errorf("expected non-text log, got: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "UDT_Broken") {
		t.Errorf("expected parse error log, got: %s", buf.String())
	}
}

func TestScanSourceBlocksUTF16(t *testing.T) {
	dir := t.TempDir()
	text := "FUNCTION \"FC_U16\"\r\nEND_FUNCTION\r\n"
	units := utf16.Encode([]rune(text))
	data := []byte{0xFF, 0xFE}
	for _, u := range units {
		data = binary.LittleEndian.AppendUint16(data, u)
	}
	if err := os.WriteFile(filepath.Join(dir, "u16.scl"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	log := &logger{level: levelError, console: &bytes.Buffer{}}
	blocks, stats, err := scanSourceBlocks([]string{dir}, log)
	if err != nil {
		t.Fatalf("scanSourceBlocks: %v", err)
	}
	if stats.NonTextSkipped != 0 {
		t.Errorf("UTF-16 file should not be skipped as non-text: %+v", stats)
	}
	if len(blocks) != 1 || blocks[0].Name != "FC_U16" {
		t.Fatalf("unexpected blocks: %+v", blocks)
	}
}
