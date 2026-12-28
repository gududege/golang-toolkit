package tia

import (
	"strings"
	"testing"
)

func TestParseDBAndUDT(t *testing.T) {
	src := "\ufeff" + `TYPE "UDT_Roller"
TITLE = UDT_Roller
VERSION : 0.1
   STRUCT
      WN_Com : Bool := FALSE;   // Com error
      Roller { S7_SetPoint := 'False'} : "UDT_Roller_Inner";
      Detail : Struct
         Inner : Bool;
      END_STRUCT;
   END_STRUCT;
END_TYPE

DATA_BLOCK "DB_Status"
{ S7_Optimized_Access := 'FALSE' }
NON_RETAIN
   STRUCT
      ADTA : "UDT_ADTA";
      Roller_1 : "DB_Status.UDT_Roller";
   END_STRUCT;
BEGIN
END_DATA_BLOCK
`
	got, err := ParseString(src, "sample.db")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.UDTs) != 1 || got.UDTs[0].Name != "UDT_Roller" {
		t.Fatalf("unexpected UDTs: %#v", got.UDTs)
	}
	m := got.UDTs[0].Members
	if len(m) != 3 {
		t.Fatalf("expected 3 members, got %d: %#v", len(m), m)
	}
	if m[0].Type != "Bool" || m[0].Comment != "Com error" {
		t.Fatalf("member 0 = %#v", m[0])
	}
	if m[1].Name != "Roller" || m[1].Type != "UDT_Roller_Inner" {
		t.Fatalf("member 1 = %#v", m[1])
	}
	if m[2].Name != "Detail" || m[2].Type != "Struct" || len(m[2].Children) != 1 || m[2].Children[0].Name != "Inner" {
		t.Fatalf("inline struct = %#v", m[2])
	}
	if len(got.DBs) != 1 || len(got.DBs[0].Instances) != 2 {
		t.Fatalf("unexpected DBs: %#v", got.DBs)
	}
	if got.DBs[0].Instances[1].Type != "DB_Status.UDT_Roller" {
		t.Fatalf("qualified type = %q", got.DBs[0].Instances[1].Type)
	}
}

func TestParseArrayAndInlineStruct(t *testing.T) {
	src := `TYPE "U"
STRUCT
  Bits : Array[0..1] of Bool;
  Parts : Array[0..2] of "UDT_Part";
  Inline : STRUCT
    Flag : Bool;
  END_STRUCT;
  InlineArray : Array[0..3] of Struct
    Value : Int;
  END_STRUCT;
END_STRUCT;
END_TYPE`
	got, err := ParseString(src, "array.db")
	if err != nil {
		t.Fatal(err)
	}
	m := got.UDTs[0].Members
	if len(m) != 4 {
		t.Fatalf("members = %#v", m)
	}
	if m[0].Type != "Array[0..1] of Bool" {
		t.Fatalf("array of bool type = %q", m[0].Type)
	}
	if m[1].Type != `Array[0..2] of UDT_Part` {
		t.Fatalf("array of UDT type = %q", m[1].Type)
	}
	if m[2].Type != "Struct" || len(m[2].Children) != 1 || m[2].Children[0].Name != "Flag" {
		t.Fatalf("inline struct = %#v", m[2])
	}
	if m[3].Type != "Array[0..3] of Struct" || len(m[3].Children) != 1 || m[3].Children[0].Name != "Value" {
		t.Fatalf("array of inline struct = %#v", m[3])
	}
}

func TestParseOptimizedVAR(t *testing.T) {
	src := `DATA_BLOCK "DB_Opt"
{ S7_Optimized_Access := 'TRUE' }
VAR
  Started : Bool;
  Part : "UDT_Part";
END_VAR
BEGIN
END_DATA_BLOCK`
	got, err := ParseString(src, "opt.db")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.DBs) != 1 || len(got.DBs[0].Instances) != 2 {
		t.Fatalf("unexpected result: %#v", got)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "mismatch",
			src:  `TYPE "U" STRUCT A : Bool; END_VAR; END_TYPE`,
			want: "closed by END_VAR",
		},
		{
			name: "nested",
			src:  `TYPE "U" STRUCT STRUCT END_STRUCT; END_TYPE`,
			want: "nested STRUCT",
		},
		{
			name: "unclosed",
			src:  `DATA_BLOCK "DB" STRUCT A : Bool; END_STRUCT`,
			want: "END_DATA_BLOCK",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseString(tc.src, tc.name+".db")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestMergeWarnsOnDifferentDuplicateUDT(t *testing.T) {
	a, err := ParseString(`TYPE "U" STRUCT A : Bool; END_STRUCT; END_TYPE`, "a.db")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseString(`TYPE "U" STRUCT A : Word; END_STRUCT; END_TYPE`, "b.db")
	if err != nil {
		t.Fatal(err)
	}
	warnings := a.Merge(b)
	if len(a.UDTs) != 1 || len(warnings) != 1 {
		t.Fatalf("UDTs=%d warnings=%v", len(a.UDTs), warnings)
	}
}
