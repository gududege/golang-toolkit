package defs

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// TableStyle describes the visual style of the definition worksheet.
type TableStyle struct {
	Header       []*excelize.Style
	Data         []*excelize.Style
	Widths       []float64
	HeaderHeight float64
	DataHeight   float64
	Panes        *excelize.Panes
}

func thinBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
}

// InitTableStyle mirrors the Input-Alarm_UDT sheet in HMI_Alarm_Generator.xlsm.
func InitTableStyle() TableStyle {
	header := &excelize.Style{
		Font:      &excelize.Font{Bold: true, Family: "Calibri", Size: 12, Color: "000000"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    thinBorders(),
	}
	data := &excelize.Style{
		Font:      &excelize.Font{Family: "Calibri", Size: 11},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    thinBorders(),
	}
	n := len(UpdateHeaders)
	st := TableStyle{
		Header:       make([]*excelize.Style, n),
		Data:         make([]*excelize.Style, n),
		Widths:       make([]float64, n),
		HeaderHeight: 30.6,
		DataHeight:   21.6,
	}
	initWidths := []float64{47.85546875, 42.7109375, 30.7109375, 9.85546875, 7.28515625, 46.28515625, 16.5703125, 18.42578125, 42, 15}
	for i := 0; i < n; i++ {
		st.Header[i] = header
		st.Data[i] = data
		if i < len(initWidths) {
			st.Widths[i] = initWidths[i]
		}
	}
	return st
}

// ReadTableStyle reads header/data styles, column widths and row heights from an
// existing definition sheet so update can keep the user's table appearance.
func ReadTableStyle(path, sheet string) (TableStyle, error) {
	if sheet == "" {
		sheet = SheetName
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		return TableStyle{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	if _, err := f.GetSheetIndex(sheet); err != nil {
		return TableStyle{}, fmt.Errorf("worksheet %q not found in %s", sheet, path)
	}
	rows, err := f.GetRows(sheet)
	if err != nil {
		return TableStyle{}, fmt.Errorf("read %s!%s: %w", path, sheet, err)
	}
	headerRow := -1
	for i, row := range rows {
		if i >= 20 {
			break
		}
		seen := map[string]bool{}
		for _, cell := range row {
			seen[strings.ToLower(strings.TrimSpace(cell))] = true
		}
		if seen["component_type"] && seen["symbolic_name"] && seen["type"] {
			headerRow = i
			break
		}
	}
	if headerRow < 0 {
		return TableStyle{}, fmt.Errorf("worksheet %s has no recognizable header row", sheet)
	}

	st := InitTableStyle()
	sourceCols := map[string]int{}
	for i, cell := range rows[headerRow] {
		name := strings.ToLower(strings.TrimSpace(cell))
		if name != "" {
			if _, exists := sourceCols[name]; !exists {
				sourceCols[name] = i
			}
		}
	}
	dataRowIndex := headerRow + 2
	hasData := len(rows) > headerRow+1

	for i, target := range UpdateHeaders {
		name := strings.ToLower(target)
		src, found := sourceCols[name]
		hasSourceCol := found
		if !found {
			if fb, ok := sourceCols["tia_comment"]; ok {
				src = fb
			} else if fb, ok := sourceCols["alarm_severity"]; ok {
				src = fb
			}
		}
		headerCell, _ := excelize.CoordinatesToCellName(src+1, headerRow+1)
		if id, err := f.GetCellStyle(sheet, headerCell); err == nil && id > 0 {
			if style, err := f.GetStyle(id); err == nil {
				st.Header[i] = style
			}
		}
		if hasData {
			dataCell, _ := excelize.CoordinatesToCellName(src+1, dataRowIndex)
			if id, err := f.GetCellStyle(sheet, dataCell); err == nil && id > 0 {
				if style, err := f.GetStyle(id); err == nil {
					st.Data[i] = style
				}
			}
		}
		if hasSourceCol {
			col, _ := excelize.ColumnNumberToName(src + 1)
			if w, err := f.GetColWidth(sheet, col); err == nil && w > 0 {
				st.Widths[i] = w
			}
		}
	}
	if h, err := f.GetRowHeight(sheet, headerRow+1); err == nil && h > 0 {
		st.HeaderHeight = h
	}
	if hasData {
		if h, err := f.GetRowHeight(sheet, dataRowIndex); err == nil && h > 0 {
			st.DataHeight = h
		}
	}
	if panes, err := f.GetPanes(sheet); err == nil && panes.Freeze {
		p := panes
		p.Selection = nil
		st.Panes = &p
	}
	return st, nil
}

// WriteRows writes the init workbook with the default Input-Alarm_UDT style.
func WriteRows(path string, rows []Row) error {
	return writeRows(path, rows, InitHeaders, InitTableStyle())
}

// WriteUpdateRows writes the update workbook, preserving the previous table style.
func WriteUpdateRows(path string, rows []Row, st TableStyle) error {
	return writeRows(path, rows, UpdateHeaders, st)
}

func writeRows(path string, rows []Row, headers []string, st TableStyle) error {
	f := excelize.NewFile()
	defer f.Close()
	sheet := SheetName
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	n := len(headers)
	def := InitTableStyle()
	if len(st.Header) < n {
		st.Header = def.Header
	}
	if len(st.Data) < n {
		st.Data = def.Data
	}
	if len(st.Widths) < n {
		st.Widths = def.Widths
	}
	headerIDs := make([]int, n)
	dataIDs := make([]int, n)
	for i := 0; i < n; i++ {
		id, err := f.NewStyle(st.Header[i])
		if err != nil {
			return err
		}
		headerIDs[i] = id
		id, err = f.NewStyle(st.Data[i])
		if err != nil {
			return err
		}
		dataIDs[i] = id
	}

	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			return err
		}
		if err := f.SetCellStyle(sheet, cell, cell, headerIDs[i]); err != nil {
			return err
		}
	}
	for i, r := range rows {
		vals := []any{
			r.ComponentType,
			r.SymbolicName,
			r.Type,
			flag(r.SCADA),
			flag(r.HMI),
			r.AlarmText,
			r.RemedyText,
			r.AlarmSeverity,
			r.TIAComment,
		}
		if n >= len(UpdateHeaders) {
			vals = append(vals, r.UpdateStatus)
		}
		for j, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+2)
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				return err
			}
		}
	}

	lastRow := len(rows) + 1
	for j := 0; j < n; j++ {
		col, _ := excelize.ColumnNumberToName(j + 1)
		if len(rows) > 0 {
			first, _ := excelize.CoordinatesToCellName(j+1, 2)
			last, _ := excelize.CoordinatesToCellName(j+1, lastRow)
			if err := f.SetCellStyle(sheet, first, last, dataIDs[j]); err != nil {
				return err
			}
		}
		if err := f.SetColWidth(sheet, col, col, st.Widths[j]); err != nil {
			return err
		}
	}
	if st.HeaderHeight > 0 {
		if err := f.SetRowHeight(sheet, 1, st.HeaderHeight); err != nil {
			return err
		}
	}
	if st.DataHeight > 0 {
		for r := 2; r <= lastRow; r++ {
			if err := f.SetRowHeight(sheet, r, st.DataHeight); err != nil {
				return err
			}
		}
	}
	if st.Panes != nil && st.Panes.Freeze {
		if err := f.SetPanes(sheet, st.Panes); err != nil {
			return err
		}
	}
	if len(rows) > 0 {
		lastCell, _ := excelize.CoordinatesToCellName(n, lastRow)
		if err := f.AutoFilter(sheet, "A1:"+lastCell, nil); err != nil {
			return err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return err
	}
	return writeAtomic(path, buf.Bytes())
}
