package tia

import "strings"

// Source is the ordered result of parsing one or more TIA exports.
type Source struct {
	UDTs []UDT
	DBs  []DataBlock
	// KnownTypes contains every UDT type available in the parsed inputs, including
	// helper UDTs that are intentionally not emitted as root Component_Types.
	KnownTypes map[string]bool
}

type UDT struct {
	Name    string
	Comment string
	Line    int
	File    string
	Members []Member
}

type DataBlock struct {
	Name      string
	Comment   string
	Line      int
	File      string
	Instances []Member
}

type Member struct {
	Name     string
	Type     string
	Comment  string
	Line     int
	Children []Member
}

// NormalizeTypeName removes quotes, whitespace and an optional DB namespace.
func NormalizeTypeName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) >= 2 {
		if (name[0] == '"' && name[len(name)-1] == '"') ||
			(name[0] == '\'' && name[len(name)-1] == '\'') {
			name = name[1 : len(name)-1]
		}
	}
	name = strings.TrimSpace(name)
	if !strings.ContainsAny(name, "[] ") {
		if i := strings.LastIndex(name, "."); i >= 0 {
			return name[i+1:]
		}
	}
	return name
}

func TypeKey(name string) string {
	return strings.ToLower(NormalizeTypeName(name))
}

func IsElementaryType(name string) bool {
	n := strings.ToUpper(strings.TrimSpace(name))
	if strings.HasPrefix(n, "ARRAY") || strings.HasPrefix(n, "STRING[") || strings.HasPrefix(n, "WSTRING[") {
		return true
	}
	switch n {
	case "BOOL", "BYTE", "WORD", "DWORD", "LWORD",
		"SINT", "USINT", "INT", "UINT", "DINT", "UDINT", "LINT", "ULINT",
		"REAL", "LREAL", "CHAR", "WCHAR", "STRING", "WSTRING",
		"TIME", "S5TIME", "LTIME", "DATE", "TIME_OF_DAY", "TOD",
		"DATE_AND_TIME", "DT", "LTOD", "LDT",
		"COUNTER", "TIMER", "POINTER", "ANY", "VARIANT":
		return true
	}
	return false
}

func IsBoolType(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "Bool")
}

func IsArrayType(name string) bool {
	n := strings.ToUpper(strings.TrimSpace(name))
	return strings.HasPrefix(n, "ARRAY") || strings.HasPrefix(n, "ARRAY[")
}

func IsStructType(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "Struct") ||
		strings.EqualFold(strings.TrimSpace(name), "STRUCT")
}

// ArrayElementType returns the element type text after "OF" in an Array type.
func ArrayElementType(name string) string {
	n := strings.TrimSpace(name)
	upper := strings.ToUpper(n)
	idx := strings.LastIndex(upper, " OF ")
	if idx < 0 {
		return ""
	}
	elem := strings.TrimSpace(n[idx+4:])
	if len(elem) >= 2 {
		if (elem[0] == '"' && elem[len(elem)-1] == '"') ||
			(elem[0] == '\'' && elem[len(elem)-1] == '\'') {
			elem = elem[1 : len(elem)-1]
		}
	}
	return strings.TrimSpace(elem)
}

func (s *Source) UDTIndex() map[string]*UDT {
	m := make(map[string]*UDT, len(s.UDTs))
	for i := range s.UDTs {
		m[TypeKey(s.UDTs[i].Name)] = &s.UDTs[i]
	}
	return m
}

// Merge appends another parse result while rejecting conflicting duplicates.
func (s *Source) Merge(other Source) []string {
	var warnings []string
	byUDT := make(map[string]*UDT, len(s.UDTs))
	for i := range s.UDTs {
		byUDT[TypeKey(s.UDTs[i].Name)] = &s.UDTs[i]
	}
	for _, u := range other.UDTs {
		key := TypeKey(u.Name)
		if existing, ok := byUDT[key]; ok {
			if !sameMembers(existing.Members, u.Members) {
				warnings = append(warnings, "UDT "+u.Name+" differs between inputs; the first definition is kept")
			}
			continue
		}
		s.UDTs = append(s.UDTs, u)
		byUDT[key] = &s.UDTs[len(s.UDTs)-1]
	}

	byDB := make(map[string]bool, len(s.DBs))
	for _, db := range s.DBs {
		byDB[strings.ToLower(db.Name)] = true
	}
	for _, db := range other.DBs {
		if byDB[strings.ToLower(db.Name)] {
			warnings = append(warnings, "data block "+db.Name+" appears more than once; the first definition is kept")
			continue
		}
		s.DBs = append(s.DBs, db)
		byDB[strings.ToLower(db.Name)] = true
	}
	return warnings
}

func sameMembers(a, b []Member) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i].Name, b[i].Name) || !strings.EqualFold(a[i].Type, b[i].Type) ||
			!sameMembers(a[i].Children, b[i].Children) {
			return false
		}
	}
	return true
}
