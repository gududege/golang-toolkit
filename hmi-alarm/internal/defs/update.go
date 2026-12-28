package defs

import (
	"fmt"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/diag"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/tia"
)

const (
	UpdateAdded   = "Added"
	UpdateUpdated = "Updated"
)

type ColumnChange struct {
	Column   string `json:"column"`
	OldValue string `json:"oldValue"`
	NewValue string `json:"newValue"`
}

type Change struct {
	Change        string         `json:"change"`
	ComponentType string         `json:"componentType,omitempty"`
	SymbolicName  string         `json:"symbolicName,omitempty"`
	Columns       []ColumnChange `json:"columns,omitempty"`
}

type Summary struct {
	OldTypes   int `json:"oldTypes"`
	NewTypes   int `json:"newTypes"`
	OldMembers int `json:"oldMembers"`
	NewMembers int `json:"newMembers"`
	Unchanged  int `json:"unchanged"`
	Added      int `json:"added"`
	Updated    int `json:"updated"`
	Removed    int `json:"removed"`
	UDTAdded   int `json:"udtAdded"`
	UDTRemoved int `json:"udtRemoved"`
}

type UpdateResult struct {
	Rows     []Row
	Summary  Summary
	Changes  []Change
	Warnings []diag.Warning
}

// Update compares the previous definition rows with the current DB/UDT nodes.
func Update(oldRows []Row, src *tia.Source) (UpdateResult, error) {
	res := UpdateResult{}
	newUDTs := make(map[string]*tia.UDT, len(src.UDTs))
	for i := range src.UDTs {
		key := tia.TypeKey(src.UDTs[i].Name)
		if _, exists := newUDTs[key]; exists {
			return res, fmt.Errorf("UDT %s is declared more than once", src.UDTs[i].Name)
		}
		newUDTs[key] = &src.UDTs[i]
	}

	oldByKey := make(map[string]Row, len(oldRows))
	oldTypeNames := make(map[string]string)
	var oldTypeOrder []string
	for _, r := range oldRows {
		key := r.Key()
		if _, exists := oldByKey[key]; exists {
			return res, fmt.Errorf("duplicate definition for %s / %s", r.ComponentType, r.SymbolicName)
		}
		oldByKey[key] = r
		tk := r.ComponentKey()
		if _, ok := oldTypeNames[tk]; !ok {
			oldTypeNames[tk] = r.ComponentType
			oldTypeOrder = append(oldTypeOrder, tk)
		}
	}

	matched := make(map[string]bool)
	newTypeKeys := make(map[string]bool, len(newUDTs))
	var rows []Row
	for i := range src.UDTs {
		u := &src.UDTs[i]
		tk := tia.TypeKey(u.Name)
		if newTypeKeys[tk] {
			return res, fmt.Errorf("UDT %s is declared more than once", u.Name)
		}
		newTypeKeys[tk] = true

		if _, ok := oldTypeNames[tk]; !ok {
			res.Summary.UDTAdded++
		}

		for _, m := range u.Members {
			row := Row{
				ComponentType: u.Name,
				SymbolicName:  m.Name,
				Type:          m.Type,
				TIAComment:    m.Comment,
			}
			old, exists := oldByKey[row.Key()]
			if exists {
				matched[old.Key()] = true
				row.SCADA = old.SCADA
				row.HMI = old.HMI
				row.AlarmText = old.AlarmText
				row.RemedyText = old.RemedyText
				row.AlarmSeverity = old.AlarmSeverity
				columns := diffRow(old, row)
				if len(columns) == 0 {
					res.Summary.Unchanged++
				} else {
					row.UpdateStatus = UpdateUpdated
					res.Summary.Updated++
					res.Changes = append(res.Changes, Change{
						Change:        "updated",
						ComponentType: u.Name,
						SymbolicName:  m.Name,
						Columns:       columns,
					})
				}
			} else {
				row.UpdateStatus = UpdateAdded
				res.Summary.Added++
				res.Changes = append(res.Changes, Change{
					Change:       "added",
					SymbolicName: m.Name,
				})
			}
			rows = append(rows, row)
		}
	}

	for _, old := range oldRows {
		if matched[old.Key()] {
			continue
		}
		res.Summary.Removed++
		res.Changes = append(res.Changes, Change{
			Change:       "removed",
			SymbolicName: old.SymbolicName,
		})
	}

	for _, key := range oldTypeOrder {
		if newTypeKeys[key] {
			continue
		}
		res.Summary.UDTRemoved++
	}

	res.Summary.OldTypes = len(oldTypeNames)
	res.Summary.NewTypes = len(newUDTs)
	res.Summary.OldMembers = len(oldRows)
	res.Summary.NewMembers = len(rows)
	for _, u := range src.UDTs {
		for _, m := range u.Members {
			if tia.IsElementaryType(m.Type) {
				continue
			}
			if _, ok := newUDTs[tia.TypeKey(m.Type)]; ok {
				continue
			}
			if src.KnownTypes != nil && src.KnownTypes[tia.TypeKey(m.Type)] {
				continue
			}
			res.Warnings = append(res.Warnings, diag.Warning{
				Code:          "UNRESOLVED_TYPE",
				Message:       fmt.Sprintf("Type %s is not defined", m.Type),
				ComponentType: u.Name,
				SymbolicName:  m.Name,
			})
		}
	}

	res.Rows = rows
	return res, nil
}

func diffRow(old, new Row) []ColumnChange {
	values := []struct {
		name     string
		oldValue string
		newValue string
	}{
		{"Component_Type", old.ComponentType, new.ComponentType},
		{"Symbolic_Name", old.SymbolicName, new.SymbolicName},
		{"Type", old.Type, new.Type},
		{"SCADA", flag(old.SCADA), flag(new.SCADA)},
		{"HMI", flag(old.HMI), flag(new.HMI)},
		{"Alarm_Text", old.AlarmText, new.AlarmText},
		{"Remedy_Text", old.RemedyText, new.RemedyText},
		{"Alarm_Severity", old.AlarmSeverity, new.AlarmSeverity},
		{"TIA_Comment", old.TIAComment, new.TIAComment},
	}
	var out []ColumnChange
	for _, v := range values {
		if v.oldValue != v.newValue {
			out = append(out, ColumnChange{Column: v.name, OldValue: v.oldValue, NewValue: v.newValue})
		}
	}
	return out
}
