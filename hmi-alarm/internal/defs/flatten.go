package defs

import (
	"fmt"
	"strings"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/diag"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/tia"
)

const maxExpandDepth = 16

// ExpandNodesSource returns one UDT per root object, with members in DFS order.
// Every intermediate UDT/Struct/Array node and every elementary leaf is kept.
// Arrays are terminal and are never expanded.
func ExpandNodesSource(src *tia.Source) (*tia.Source, []diag.Warning) {
	if src == nil {
		return &tia.Source{}, nil
	}
	out := &tia.Source{DBs: src.DBs, KnownTypes: make(map[string]bool)}
	udts := make(map[string]*tia.UDT, len(src.UDTs))
	for i := range src.UDTs {
		key := tia.TypeKey(src.UDTs[i].Name)
		out.KnownTypes[key] = true
		if _, exists := udts[key]; !exists {
			udts[key] = &src.UDTs[i]
		}
	}

	var warnings []diag.Warning
	for _, root := range rootUDTs(src, udts, &warnings) {
		expanded := tia.UDT{
			Name:    root.Name,
			Comment: root.Comment,
			Line:    root.Line,
			File:    root.File,
		}
		stack := map[string]bool{tia.TypeKey(root.Name): true}
		expanded.Members = expandNodeMembers(root.Members, "", udts, stack, 1, root.Name, &warnings)
		out.UDTs = append(out.UDTs, expanded)
	}
	return out, warnings
}

func rootUDTs(src *tia.Source, udts map[string]*tia.UDT, warnings *[]diag.Warning) []*tia.UDT {
	var roots []*tia.UDT
	seen := make(map[string]bool)

	for _, db := range src.DBs {
		for _, inst := range db.Instances {
			key := tia.TypeKey(inst.Type)
			u, ok := udts[key]
			if !ok {
				if !tia.IsElementaryType(inst.Type) {
					*warnings = append(*warnings, diag.Warning{
						Code:          "UNRESOLVED_ROOT",
						Message:       fmt.Sprintf("Root type %s of %s.%s is not defined", inst.Type, db.Name, inst.Name),
						ComponentType: inst.Type,
						SymbolicName:  inst.Name,
					})
				}
				continue
			}
			if !seen[key] {
				seen[key] = true
				roots = append(roots, u)
			}
		}
	}

	referenced := make(map[string]bool)
	for i := range src.UDTs {
		collectReferencedTypes(src.UDTs[i].Members, udts, referenced)
	}
	for i := range src.UDTs {
		u := &src.UDTs[i]
		key := tia.TypeKey(u.Name)
		if !seen[key] && !referenced[key] {
			seen[key] = true
			roots = append(roots, u)
		}
	}
	return roots
}

func collectReferencedTypes(members []tia.Member, udts map[string]*tia.UDT, refs map[string]bool) {
	for _, m := range members {
		if len(m.Children) > 0 || tia.IsStructType(m.Type) {
			collectReferencedTypes(m.Children, udts, refs)
			continue
		}
		if tia.IsArrayType(m.Type) {
			if elem := tia.ArrayElementType(m.Type); elem != "" {
				if _, ok := udts[tia.TypeKey(elem)]; ok {
					refs[tia.TypeKey(elem)] = true
				}
			}
			continue
		}
		if tia.IsElementaryType(m.Type) {
			continue
		}
		if _, ok := udts[tia.TypeKey(m.Type)]; ok {
			refs[tia.TypeKey(m.Type)] = true
		}
	}
}

func expandNodeMembers(members []tia.Member, prefix string, udts map[string]*tia.UDT, stack map[string]bool, depth int, owner string, warnings *[]diag.Warning) []tia.Member {
	var out []tia.Member
	for _, m := range members {
		path := m.Name
		if prefix != "" {
			path = prefix + "." + m.Name
		}
		node := tia.Member{Name: path, Type: nodeType(m, udts), Comment: m.Comment, Line: m.Line}
		out = append(out, node)

		if tia.IsArrayType(m.Type) {
			elem := tia.ArrayElementType(m.Type)
			if len(m.Children) > 0 || tia.IsStructType(elem) {
				out = append(out, expandNodeMembers(m.Children, path, udts, stack, depth+1, owner, warnings)...)
				continue
			}
			if elem == "" || tia.IsElementaryType(elem) {
				continue
			}
			key := tia.TypeKey(elem)
			child, isUDT := udts[key]
			if !isUDT {
				*warnings = append(*warnings, diag.Warning{
					Code:          "UNRESOLVED_TYPE",
					Message:       fmt.Sprintf("Type %s is not defined", elem),
					ComponentType: owner,
					SymbolicName:  path,
				})
				continue
			}
			out = append(out, expandUDTMembers(child, elem, path, udts, stack, depth, owner, warnings)...)
			continue
		}
		if len(m.Children) > 0 || tia.IsStructType(m.Type) {
			out = append(out, expandNodeMembers(m.Children, path, udts, stack, depth+1, owner, warnings)...)
			continue
		}
		if tia.IsElementaryType(m.Type) {
			continue
		}
		key := tia.TypeKey(m.Type)
		child, isUDT := udts[key]
		if !isUDT {
			*warnings = append(*warnings, diag.Warning{
				Code:          "UNRESOLVED_TYPE",
				Message:       fmt.Sprintf("Type %s is not defined", m.Type),
				ComponentType: owner,
				SymbolicName:  path,
			})
			continue
		}
		out = append(out, expandUDTMembers(child, m.Type, path, udts, stack, depth, owner, warnings)...)
	}
	return out
}

func expandUDTMembers(child *tia.UDT, typ, path string, udts map[string]*tia.UDT, stack map[string]bool, depth int, owner string, warnings *[]diag.Warning) []tia.Member {
	key := tia.TypeKey(typ)
	if depth > maxExpandDepth {
		*warnings = append(*warnings, diag.Warning{
			Code:          "MAX_DEPTH",
			Message:       fmt.Sprintf("recursion depth exceeds %d at %s", maxExpandDepth, path),
			ComponentType: owner,
			SymbolicName:  path,
		})
		return nil
	}
	if stack[key] {
		*warnings = append(*warnings, diag.Warning{
			Code:          "UDT_CYCLE",
			Message:       fmt.Sprintf("UDT cycle detected at %s (%s)", path, typ),
			ComponentType: owner,
			SymbolicName:  path,
		})
		return nil
	}
	stack[key] = true
	out := expandNodeMembers(child.Members, path, udts, stack, depth+1, owner, warnings)
	delete(stack, key)
	return out
}

func nodeType(m tia.Member, udts map[string]*tia.UDT) string {
	if tia.IsArrayType(m.Type) {
		return strings.TrimSpace(m.Type)
	}
	if len(m.Children) > 0 || tia.IsStructType(m.Type) {
		return "Struct"
	}
	if tia.IsElementaryType(m.Type) {
		return strings.TrimSpace(m.Type)
	}
	return tia.NormalizeTypeName(m.Type)
}

// InitRows builds the initial definition workbook rows from all root objects.
func InitRows(src *tia.Source) ([]Row, BootstrapSummary, []diag.Warning, error) {
	expanded, warnings := ExpandNodesSource(src)
	if len(expanded.UDTs) == 0 {
		return nil, BootstrapSummary{}, warnings, fmt.Errorf("no root UDT objects found; provide data blocks and UDT definitions")
	}
	var rows []Row
	var summary BootstrapSummary
	for _, u := range expanded.UDTs {
		summary.Types++
		if len(u.Members) == 0 {
			warnings = append(warnings, diag.Warning{
				Code:          "EMPTY_UDT",
				Message:       fmt.Sprintf("Root UDT %s has no members", u.Name),
				ComponentType: u.Name,
			})
			continue
		}
		for _, m := range u.Members {
			rows = append(rows, Row{
				ComponentType: u.Name,
				SymbolicName:  m.Name,
				Type:          m.Type,
				TIAComment:    m.Comment,
			})
			summary.Members++
			if m.Comment != "" {
				summary.CommentedMembers++
			}
		}
	}
	return rows, summary, warnings, nil
}

// IsExpandedDefinitions reports whether rows already contain nested relative paths.
func IsExpandedDefinitions(rows []Row) bool {
	for _, r := range rows {
		if strings.Contains(r.SymbolicName, ".") {
			return true
		}
	}
	return false
}

// HasNestedTypeReferences reports whether rows use the older direct-member model,
// where an alarm definition row's Type points at another UDT.
func HasNestedTypeReferences(rows []Row) bool {
	types := make(map[string]bool, len(rows))
	for _, r := range rows {
		types[r.ComponentKey()] = true
	}
	for _, r := range rows {
		if tia.IsElementaryType(r.Type) {
			continue
		}
		if types[tia.TypeKey(r.Type)] {
			return true
		}
	}
	return false
}
