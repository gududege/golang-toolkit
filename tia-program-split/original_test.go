package main

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestMatchesOriginalExecutable is an optional differential test. It compares
// the output tree of the Go implementation with the original
// TIAProgramSplit.exe on a real combined source file.
//
// Set both environment variables to enable it:
//
//	TIA_PROGRAM_SPLIT_ORIG   path to TIAProgramSplit.exe
//	TIA_PROGRAM_SPLIT_SAMPLE path to a combined .scl/.db/.udt source file
func TestMatchesOriginalExecutable(t *testing.T) {
	origExe := os.Getenv("TIA_PROGRAM_SPLIT_ORIG")
	sample := os.Getenv("TIA_PROGRAM_SPLIT_SAMPLE")
	if origExe == "" || sample == "" {
		t.Skip("set TIA_PROGRAM_SPLIT_ORIG and TIA_PROGRAM_SPLIT_SAMPLE to run differential test")
	}

	dir := t.TempDir()
	origOut := filepath.Join(dir, "orig")
	goOut := filepath.Join(dir, "go")

	cmd := exec.Command(origExe, sample, origOut, "-ll", "Error")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("original executable failed: %v\n%s", err, out)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-i", sample, "-o", goOut}, &stdout, &stderr); code != exitOK {
		t.Fatalf("go implementation failed with code %d:\n%s", code, stderr.String())
	}

	origFiles := collectDir(t, origOut)
	goFiles := collectDir(t, goOut)

	if len(origFiles) != len(goFiles) {
		t.Errorf("file count differs: original=%d go=%d", len(origFiles), len(goFiles))
	}
	for rel, origData := range origFiles {
		goData, ok := goFiles[rel]
		if !ok {
			t.Errorf("missing in go output: %s", rel)
			continue
		}
		if !bytes.Equal(origData, goData) {
			t.Errorf("content differs: %s", rel)
		}
	}
	for rel := range goFiles {
		if _, ok := origFiles[rel]; !ok {
			t.Errorf("extra in go output: %s", rel)
		}
	}
}

func collectDir(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = data
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return files
}
