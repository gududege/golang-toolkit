package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeDB(t *testing.T, dir, file, block string) string {
	t.Helper()
	path := filepath.Join(dir, file)
	content := `DATA_BLOCK "` + block + `"
STRUCT
  A : Bool;
END_STRUCT;
BEGIN
END_DATA_BLOCK
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadMultipleDBs(t *testing.T) {
	dir := t.TempDir()
	a := writeDB(t, dir, "DB_Status.db", "DB_Status")
	b := writeDB(t, dir, "DB_Safety_Status.db", "DB_Safety_Status")
	src, warnings, err := loadSource([]string{a, b}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 || len(src.DBs) != 2 {
		t.Fatalf("warnings=%v DBs=%d", warnings, len(src.DBs))
	}
	if src.DBs[0].Name != "DB_Status" || src.DBs[1].Name != "DB_Safety_Status" {
		t.Fatalf("order = %#v", src.DBs)
	}
}

func TestDBFileNameMustMatchBlock(t *testing.T) {
	dir := t.TempDir()
	bad := writeDB(t, dir, "DB_Other.db", "DB_Status")
	_, _, err := loadSource([]string{bad}, nil)
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("error = %v", err)
	}
}

func TestDBFileMustContainDataBlock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "DB_Status.db")
	if err := os.WriteFile(path, []byte(`TYPE "U" STRUCT A : Bool; END_STRUCT; END_TYPE`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := loadSource([]string{path}, nil)
	if err == nil {
		t.Fatal("expected an error for a file without DATA_BLOCK")
	}
}
