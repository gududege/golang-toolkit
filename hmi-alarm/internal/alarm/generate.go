package alarm

import (
	"fmt"
	"strings"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/defs"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/diag"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/tia"
)

const maxDepth = 16

type Alarm struct {
	ID            int
	Entry         string
	Symbolic      string
	FullPath      string
	Name          string
	Type          string
	AlarmText     string
	RemedyText    string
	AlarmSeverity string
	AlarmClass    string
	SourceType    string
}

type Result struct {
	Alarms           []Alarm
	DBEntries        int
	SkippedNonBool   int
	SkippedEmptyText int
	SkippedInfo      int
	Warnings         []diag.Warning
}

type generator struct {
	types     map[string][]defs.Row
	res       Result
	usedNames map[string]string
	expanded  bool
}

// Generate expands every top-level DB instance through the definition type graph.
func Generate(src *tia.Source, rows []defs.Row) Result {
	g := &generator{
		types:     make(map[string][]defs.Row),
		usedNames: make(map[string]string),
		expanded:  defs.IsExpandedDefinitions(rows),
	}
	for _, r := range rows {
		key := r.ComponentKey()
		g.types[key] = append(g.types[key], r)
	}
	for _, db := range src.DBs {
		for _, inst := range db.Instances {
			g.res.DBEntries++
			typeKey := tia.TypeKey(inst.Type)
			if _, ok := g.types[typeKey]; !ok {
				continue
			}
			stack := map[string]bool{typeKey: true}
			g.expand(db.Name, inst.Name, typeKey, "", stack, 1)
		}
	}
	return g.res
}

func (g *generator) expand(dbName, entry, typeKey, prefix string, stack map[string]bool, depth int) {
	if depth > maxDepth {
		g.res.Warnings = append(g.res.Warnings, diag.Warning{
			Code:          "MAX_DEPTH",
			Message:       fmt.Sprintf("recursion depth exceeds %d at %s", maxDepth, prefix),
			ComponentType: typeKey,
			SymbolicName:  prefix,
		})
		return
	}
	for _, r := range g.types[typeKey] {
		symbolic := r.SymbolicName
		if prefix != "" {
			symbolic = prefix + "." + r.SymbolicName
		}
		if tia.IsBoolType(r.Type) {
			if !r.HMI {
				continue
			}
			if strings.TrimSpace(r.AlarmText) == "" {
				g.res.SkippedEmptyText++
				continue
			}
			if strings.TrimSpace(r.AlarmSeverity) == "" {
				g.warn("MISSING_SEVERITY",
					fmt.Sprintf("Alarm %s has no Alarm_Severity and was skipped", symbolic),
					r.ComponentType, symbolic)
				continue
			}
			if strings.EqualFold(strings.TrimSpace(r.AlarmSeverity), "Info") {
				g.res.SkippedInfo++
				continue
			}
			g.emit(dbName, entry, symbolic, r)
			continue
		}

		if g.expanded {
			if r.HMI {
				g.res.SkippedNonBool++
				g.warn("NON_BOOL_ALARM",
					fmt.Sprintf("Intermediate node %s has type %s and was skipped", symbolic, r.Type),
					r.ComponentType, symbolic)
			}
			continue
		}

		childType := r.Type
		if tia.IsArrayType(childType) {
			if elem := tia.ArrayElementType(childType); elem != "" {
				childType = elem
			}
		}
		childKey := tia.TypeKey(childType)
		childRows, isUDT := g.types[childKey]
		if !isUDT {
			if r.HMI {
				g.res.SkippedNonBool++
				code := "NON_BOOL_ALARM"
				msg := fmt.Sprintf("Member %s has type %s and was skipped", symbolic, r.Type)
				if !tia.IsElementaryType(childType) {
					code = "UNKNOWN_TYPE"
					msg = fmt.Sprintf("Type %s for member %s is not defined", childType, symbolic)
				}
				g.warn(code, msg, r.ComponentType, symbolic)
			}
			continue
		}
		if !r.HMI {
			continue
		}
		if stack[childKey] {
			g.warn("UDT_CYCLE",
				fmt.Sprintf("UDT cycle detected at %s (%s)", symbolic, r.Type),
				r.ComponentType, symbolic)
			continue
		}
		if len(childRows) == 0 {
			g.warn("UNKNOWN_TYPE",
				fmt.Sprintf("Type %s has no definitions", r.Type),
				r.ComponentType, symbolic)
			continue
		}
		stack[childKey] = true
		g.expand(dbName, entry, childKey, symbolic, stack, depth+1)
		delete(stack, childKey)
	}
}

func (g *generator) warn(code, msg, component, symbolic string) {
	g.res.Warnings = append(g.res.Warnings, diag.Warning{
		Code: code, Message: msg, ComponentType: component, SymbolicName: symbolic,
	})
}

func (g *generator) emit(dbName, entry, symbolic string, r defs.Row) {
	fullPath := dbName + "_" + entry + "." + symbolic
	name := SanitizeName(fullPath)
	if first, exists := g.usedNames[name]; exists {
		g.warn("DUPLICATE_NAME",
			fmt.Sprintf("Alarm name %s generated more than once (%s and %s)", name, first, fullPath),
			r.ComponentType, symbolic)
	}
	g.usedNames[name] = fullPath
	g.res.Alarms = append(g.res.Alarms, Alarm{
		ID:            len(g.res.Alarms) + 1,
		Entry:         entry,
		Symbolic:      symbolic,
		FullPath:      fullPath,
		Name:          name,
		Type:          r.Type,
		AlarmText:     r.AlarmText,
		RemedyText:    r.RemedyText,
		AlarmSeverity: r.AlarmSeverity,
		AlarmClass:    "Alarm_" + r.AlarmSeverity,
		SourceType:    r.ComponentType,
	})
}

// SanitizeName replaces characters rejected by WinCC with underscores.
func SanitizeName(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '#', '$', '*', '%', '.', '/', ';', '?', '[', ']', '`', '~', '"':
			return '_'
		}
		return r
	}, s)
}
