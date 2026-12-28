package template

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/alarm"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/diag"

	"github.com/xuri/excelize/v2"
)

const DefaultSheet = "CFG-DiscreteAlarms"

var placeholderRe = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

type Template struct {
	Sheet   string
	Headers []string
	Row     []string
	IDCol   int
	NameCol int
	NCols   int
}

func Load(path, sheet string) (*Template, error) {
	if sheet == "" {
		sheet = DefaultSheet
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	if _, err := f.GetSheetIndex(sheet); err != nil {
		return nil, fmt.Errorf("worksheet %q not found in %s", sheet, path)
	}
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, fmt.Errorf("read %s!%s: %w", path, sheet, err)
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("worksheet %s must contain a header row and a template row", sheet)
	}
	n := len(rows[0])
	if len(rows[1]) > n {
		n = len(rows[1])
	}
	if n == 0 {
		return nil, fmt.Errorf("worksheet %s has no columns", sheet)
	}
	t := &Template{
		Sheet:   sheet,
		Headers: pad(rows[0], n),
		Row:     pad(rows[1], n),
		NCols:   n,
		IDCol:   -1,
		NameCol: -1,
	}
	for i, h := range t.Headers {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "id":
			if t.IDCol < 0 {
				t.IDCol = i
			}
		case "name":
			if t.NameCol < 0 {
				t.NameCol = i
			}
		}
	}
	return t, nil
}

func pad(row []string, n int) []string {
	out := make([]string, n)
	copy(out, row)
	return out
}

func known(name string) bool {
	switch name {
	case "ID", "Entry", "Symbol", "Alarm_Text", "Remedy_Text", "Alarm_Severity":
		return true
	}
	return false
}

// CheckPlaceholders reports unknown placeholders once per template cell.
func (t *Template) CheckPlaceholders() []diag.Warning {
	var out []diag.Warning
	for i, cell := range t.Row {
		seen := map[string]bool{}
		for _, m := range placeholderRe.FindAllStringSubmatch(cell, -1) {
			name := m[1]
			if known(name) || seen[name] {
				continue
			}
			seen[name] = true
			col, _ := excelize.ColumnNumberToName(i + 1)
			out = append(out, diag.Warning{
				Code:    "UNKNOWN_PLACEHOLDER",
				Message: fmt.Sprintf("Unknown placeholder {%s} in column %s is left unchanged", name, col),
				Row:     2,
				Column:  col,
			})
		}
	}
	return out
}

// RenderRow fills the template row for one alarm.
func (t *Template) RenderRow(a alarm.Alarm) []string {
	replacer := strings.NewReplacer(
		"{ID}", strconv.Itoa(a.ID),
		"{Entry}", a.Entry,
		"{Symbol}", a.FullPath,
		"{Alarm_Text}", a.AlarmText,
		"{Remedy_Text}", a.RemedyText,
		"{Alarm_Severity}", a.AlarmSeverity,
	)
	out := make([]string, t.NCols)
	for i, cell := range t.Row {
		out[i] = replacer.Replace(cell)
	}
	if t.IDCol >= 0 {
		out[t.IDCol] = strconv.Itoa(a.ID)
	}
	if t.NameCol >= 0 {
		out[t.NameCol] = a.Name
	}
	return out
}
