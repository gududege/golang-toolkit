package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestLogger(level logLevel) (*logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	return &logger{level: level, console: buf, now: func() time.Time { return now }}, buf
}

func TestMergeBlocksOverrideLogging(t *testing.T) {
	log, buf := newTestLogger(levelInfo)
	all := []Block{
		{Name: "FC_X", BlockType: BlockTypeFunction, Body: "v1", SourcePath: "a.scl", Sequence: 1},
		{Name: "FC_X", BlockType: BlockTypeFunction, Body: "v2", SourcePath: "b.scl", Sequence: 2},
		{Name: "FC_X", BlockType: BlockTypeFunctionBlock, Body: "v3", SourcePath: "c.scl", Sequence: 3},
	}

	merged := mergeBlocks(all, log)
	if len(merged) != 1 {
		t.Fatalf("got %d blocks, want 1", len(merged))
	}
	if merged[0].Body != "v3" || merged[0].BlockType != BlockTypeFunctionBlock || merged[0].Sequence != 3 {
		t.Errorf("unexpected merged block: %+v", merged[0])
	}

	logs := buf.String()
	if strings.Count(logs, "override block") != 2 {
		t.Errorf("expected 2 override log lines, got:\n%s", logs)
	}
	if !strings.Contains(logs, "INF] override block \"FC_X\" (FUNCTION)") {
		t.Errorf("same-type override should be information level:\n%s", logs)
	}
	if !strings.Contains(logs, "WRN] override block \"FC_X\" with different type (FUNCTION -> FUNCTION_BLOCK)") {
		t.Errorf("type-changing override should be warning level:\n%s", logs)
	}
}

func TestRenderMergedFormat(t *testing.T) {
	blocks := []Block{
		{Name: "A", Body: "BODY1"},
		{Name: "B", Body: "BODY2"},
	}
	got := string(renderMerged(blocks))
	want := "BODY1\r\n\r\nBODY2\r\n"
	if got != want {
		t.Errorf("renderMerged = %q, want %q", got, want)
	}
	if bytes.HasPrefix([]byte(got), []byte{0xEF, 0xBB, 0xBF}) {
		t.Error("merged output must not have a BOM")
	}
	if renderMerged(nil) != nil {
		t.Error("renderMerged(nil) should return nil")
	}
}

func TestRunEndToEndWithOverride(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base")
	override := filepath.Join(dir, "override")
	write := func(root, rel, content string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write(base, "FC_A.scl", "FUNCTION \"FC_A\"\nVERSION : 0.1\nEND_FUNCTION\n")
	write(base, "nested/FB_B.scl", "FUNCTION_BLOCK \"FB_B\"\nVAR\nEND_VAR\n// calls FC_A\nEND_FUNCTION_BLOCK\n")
	write(override, "FC_A.scl", "FUNCTION \"FC_A\"\nVERSION : 0.2\nEND_FUNCTION\n")

	out := filepath.Join(dir, "out", "merged.scl")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-p", base, "-p", override, "-o", out}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run exit = %d, stderr:\n%s", code, stderr.String())
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "VERSION : 0.2") || strings.Contains(text, "VERSION : 0.1") {
		t.Errorf("later override should win, got:\n%s", text)
	}
	if !strings.Contains(text, "END_FUNCTION\r\n\r\nFUNCTION_BLOCK \"FB_B\"") {
		t.Errorf("blocks should be separated by a blank CRLF line:\n%q", text)
	}
	if !strings.HasSuffix(text, "END_FUNCTION_BLOCK\r\n") {
		t.Errorf("merged file should end with CRLF:\n%q", text)
	}
	if strings.HasPrefix(text, "\xEF\xBB\xBF") {
		t.Error("merged file must not have a BOM")
	}

	logs := stderr.String()
	if !strings.Contains(logs, "INF] override block \"FC_A\" (FUNCTION)") {
		t.Errorf("expected same-type override information log:\n%s", logs)
	}
	if strings.Contains(logs, "different type") {
		t.Errorf("unexpected type-change warning:\n%s", logs)
	}
}

func TestRunTypeChangeWarning(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base")
	override := filepath.Join(dir, "override")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(override, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "x.scl"), []byte("FUNCTION \"SameName\"\nEND_FUNCTION\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(override, "x.scl"), []byte("FUNCTION_BLOCK \"SameName\"\nEND_FUNCTION_BLOCK\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "merged.scl")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-p", base, "-p", override, "-o", out}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run exit = %d, stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "WRN] override block \"SameName\" with different type (FUNCTION -> FUNCTION_BLOCK)") {
		t.Errorf("expected type-change warning:\n%s", stderr.String())
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.HasPrefix(text, "FUNCTION_BLOCK \"SameName\"") {
		t.Errorf("later block should win, got:\n%s", text)
	}
	if strings.Count(text, "\"SameName\"") != 1 {
		t.Errorf("expected exactly one SameName header in output:\n%s", text)
	}
}

func TestRunSkipsBinaryAndBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("A.SCL", []byte("FUNCTION \"FC_Upper\"\nEND_FUNCTION\n"))
	write("binary.scl", []byte{0x00, 0xFF, 0x01})
	write("broken.scl", []byte("TYPE \"UDT_Broken\"\n"))

	out := filepath.Join(dir, "merged.scl")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-p", dir, "-o", out}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("run exit = %d, stderr:\n%s", code, stderr.String())
	}
	logs := stderr.String()
	if !strings.Contains(logs, "skip non-text file") || !strings.Contains(logs, "UDT_Broken") {
		t.Errorf("expected skip logs:\n%s", logs)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "FUNCTION \"FC_Upper\"") {
		t.Errorf("expected uppercase-extension file to be merged:\n%s", data)
	}
}

func TestRunErrors(t *testing.T) {
	dir := t.TempDir()
	emptyDir := filepath.Join(dir, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.scl")
	valid := filepath.Join(dir, "valid.scl")
	if err := os.WriteFile(valid, []byte("FUNCTION \"FC_A\"\nEND_FUNCTION\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no args", nil, exitUsage},
		{"missing output", []string{"-p", dir}, exitUsage},
		{"missing scan path", []string{"-o", out}, exitUsage},
		{"unexpected positional", []string{"-p", dir, "-o", out, "extra"}, exitUsage},
		{"invalid log level", []string{"-p", dir, "-o", out, "--log-level", "bogus"}, exitUsage},
		{"nonexistent scan path", []string{"-p", filepath.Join(dir, "missing"), "-o", out}, exitRuntime},
		{"no blocks found", []string{"-p", emptyDir, "-o", out}, exitRuntime},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(tc.args, &stdout, &stderr); got != tc.want {
				t.Errorf("exit = %d, want %d; stderr: %s", got, tc.want, stderr.String())
			}
		})
	}

	if _, err := os.Stat(out); !os.IsNotExist(err) {
		// out may have been created by a successful case; none of the above succeed.
		t.Errorf("failed runs should not create output file")
	}
}

func TestRunHelpAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("help exit = %d", code)
	}
	if !strings.Contains(stdout.String(), "Usage: tia-program-merge") {
		t.Errorf("help output missing usage: %s", stdout.String())
	}

	stdout.Reset()
	if code := run([]string{"--version"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("version exit = %d", code)
	}
	if !strings.Contains(stdout.String(), "tia-program-merge") {
		t.Errorf("version output: %s", stdout.String())
	}
}
