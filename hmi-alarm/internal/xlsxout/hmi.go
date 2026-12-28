package xlsxout

import (
	"strconv"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/fsutil"

	"github.com/xuri/excelize/v2"
)

// WriteHMI writes the final discrete alarm workbook.
func WriteHMI(path, sheet string, headers []string, rows [][]string, idCol int) error {
	if sheet == "" {
		sheet = "HMI_Alarms"
	}
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	for j, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(j+1, 1)
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			return err
		}
	}
	for i, row := range rows {
		for j, v := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+2)
			if j == idCol {
				if n, err := strconv.Atoi(v); err == nil {
					if err := f.SetCellValue(sheet, cell, n); err != nil {
						return err
					}
					continue
				}
			}
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				return err
			}
		}
	}

	headerLast, _ := excelize.CoordinatesToCellName(len(headers), 1)
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D9E1F2"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if err != nil {
		return err
	}
	if err := f.SetCellStyle(sheet, "A1", headerLast, headerStyle); err != nil {
		return err
	}
	if err := f.SetPanes(sheet, &excelize.Panes{
		Freeze: true, YSplit: 1, TopLeftCell: "A2",
	}); err != nil {
		return err
	}
	if len(rows) > 0 {
		lastCell, _ := excelize.CoordinatesToCellName(len(headers), len(rows)+1)
		if err := f.AutoFilter(sheet, "A1:"+lastCell, nil); err != nil {
			return err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, buf.Bytes())
}
