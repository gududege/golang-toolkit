package defs

import (
	"fmt"
	"strings"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/tia"

	"github.com/xuri/excelize/v2"
)

const SheetName = "Alarm_UDT"

var BaseHeaders = []string{
	"Component_Type",
	"Symbolic_Name",
	"Type",
	"SCADA",
	"HMI",
	"Alarm_Text",
	"Remedy_Text",
	"Alarm_Severity",
}

// InitHeaders is written by init: base columns plus the TIA comment column.
var InitHeaders = append(append([]string{}, BaseHeaders...), "TIA_Comment")

// UpdateHeaders is written by update: base columns, TIA comment, and the
// display-only update status.
var UpdateHeaders = append(append([]string{}, InitHeaders...), "Update_Status")

type Row struct {
	ComponentType string
	SymbolicName  string
	Type          string
	SCADA         bool
	HMI           bool
	AlarmText     string
	RemedyText    string
	AlarmSeverity string
	TIAComment    string
	UpdateStatus  string
}

func (r Row) ComponentKey() string { return tia.TypeKey(r.ComponentType) }
func (r Row) MemberKey() string    { return strings.ToLower(strings.TrimSpace(r.SymbolicName)) }
func (r Row) Key() string          { return r.ComponentKey() + "\x00" + r.MemberKey() }

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x", "1", "true", "yes":
		return true
	}
	return false
}

// ReadRows loads the definition sheet. Columns are located by header name.
// TIA_Comment and Update_Status are optional and are never used for logic.
func ReadRows(path, sheet string) ([]Row, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	if sheet == "" {
		sheet = SheetName
	}
	if _, err := f.GetSheetIndex(sheet); err != nil {
		return nil, fmt.Errorf("worksheet %q not found in %s", sheet, path)
	}
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, fmt.Errorf("read %s!%s: %w", path, sheet, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("worksheet %s is empty", sheet)
	}

	headerRow := -1
	col := map[string]int{}
	for i, row := range rows {
		if i >= 20 {
			break
		}
		cc := map[string]int{}
		for j, cell := range row {
			k := strings.ToLower(strings.TrimSpace(cell))
			if k != "" {
				if _, exists := cc[k]; !exists {
					cc[k] = j
				}
			}
		}
		_, hasComp := cc["component_type"]
		_, hasSym := cc["symbolic_name"]
		_, hasType := cc["type"]
		if hasComp && hasSym && hasType {
			headerRow = i
			col = cc
			break
		}
	}
	if headerRow < 0 {
		return nil, fmt.Errorf("worksheet %s has no header row with Component_Type, Symbolic_Name and Type", sheet)
	}

	cell := func(row []string, header string) string {
		if idx, ok := col[strings.ToLower(header)]; ok && idx < len(row) {
			return strings.TrimSpace(row[idx])
		}
		return ""
	}

	var out []Row
	seen := map[string]int{}
	for i := headerRow + 1; i < len(rows); i++ {
		row := rows[i]
		comp := cell(row, "Component_Type")
		sym := cell(row, "Symbolic_Name")
		if comp == "" && sym == "" {
			continue
		}
		if comp == "" || sym == "" {
			return nil, fmt.Errorf("%s!%s row %d: Component_Type and Symbolic_Name are both required", path, sheet, i+1)
		}
		typ := cell(row, "Type")
		if typ == "" {
			return nil, fmt.Errorf("%s!%s row %d: Type is required", path, sheet, i+1)
		}
		r := Row{
			ComponentType: comp,
			SymbolicName:  sym,
			Type:          typ,
			SCADA:         truthy(cell(row, "SCADA")),
			HMI:           truthy(cell(row, "HMI")),
			AlarmText:     cell(row, "Alarm_Text"),
			RemedyText:    cell(row, "Remedy_Text"),
			AlarmSeverity: cell(row, "Alarm_Severity"),
			TIAComment:    cell(row, "TIA_Comment"),
			UpdateStatus:  cell(row, "Update_Status"),
		}
		if prev, ok := seen[r.Key()]; ok {
			return nil, fmt.Errorf("%s!%s row %d: duplicate definition for %s / %s (first at row %d)", path, sheet, i+1, comp, sym, prev)
		}
		seen[r.Key()] = i + 1
		out = append(out, r)
	}
	return out, nil
}

func flag(v bool) string {
	if v {
		return "X"
	}
	return ""
}
