package app

import (
	"fmt"
	"os"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/alarm"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/defs"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/diag"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/logjson"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/template"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/xlsxout"
)

type GenerateOptions struct {
	DBFiles       []string
	UDTFiles      []string
	DefsPath      string
	DefsSheet     string
	TemplatePath  string
	TemplateSheet string
	OutPath       string
	LogPath       string
	Strict        bool
	Verbose       bool
}

func RunGenerate(o GenerateOptions) error {
	started := logjson.Now()
	log := logjson.GenerateLog{
		SchemaVersion: 1,
		Command:       "generate",
		StartedAt:     started,
		Inputs: map[string]any{
			"db": o.DBFiles, "defs": o.DefsPath, "defsSheet": o.DefsSheet,
			"template": o.TemplatePath, "templateSheet": o.TemplateSheet,
		},
		Outputs:  map[string]any{"xlsx": o.OutPath},
		Warnings: []diag.Warning{},
	}
	fail := func(err error) error {
		log.Status = "error"
		log.FinishedAt = logjson.Now()
		log.Error = &logjson.ErrorInfo{Message: err.Error()}
		_ = logjson.Write(o.LogPath, log)
		return err
	}

	if o.Verbose {
		fmt.Fprintln(os.Stderr, "reading DB sources, definitions and template...")
	}
	src, mergeWarnings, err := loadSource(o.DBFiles, o.UDTFiles)
	if err != nil {
		return fail(err)
	}
	for _, w := range mergeWarnings {
		log.Warnings = append(log.Warnings, diag.Warning{Code: "DUPLICATE_INPUT", Message: w})
	}
	rows, err := defs.ReadRows(o.DefsPath, o.DefsSheet)
	if err != nil {
		return fail(err)
	}
	tpl, err := template.Load(o.TemplatePath, o.TemplateSheet)
	if err != nil {
		return fail(err)
	}
	log.Warnings = append(log.Warnings, tpl.CheckPlaceholders()...)

	res := alarm.Generate(src, rows)
	log.Warnings = append(log.Warnings, res.Warnings...)
	log.Counts = logjson.GenerateCounts{
		DBEntries:        res.DBEntries,
		Alarms:           len(res.Alarms),
		SkippedNonBool:   res.SkippedNonBool,
		SkippedEmptyText: res.SkippedEmptyText,
		SkippedInfo:      res.SkippedInfo,
		Warnings:         len(log.Warnings),
	}
	if o.Strict && len(log.Warnings) > 0 {
		return fail(fmt.Errorf("strict mode: %d warning(s) found", len(log.Warnings)))
	}

	rendered := make([][]string, len(res.Alarms))
	for i, a := range res.Alarms {
		rendered[i] = tpl.RenderRow(a)
	}
	if err := xlsxout.WriteHMI(o.OutPath, "HMI_Alarms", tpl.Headers, rendered, tpl.IDCol); err != nil {
		return fail(err)
	}
	log.Status = "success"
	log.FinishedAt = logjson.Now()
	if err := logjson.Write(o.LogPath, log); err != nil {
		return err
	}
	fmt.Printf("generated %s: %d alarms from %d DB entries (%d warnings)\n",
		o.OutPath, len(res.Alarms), res.DBEntries, len(log.Warnings))
	return nil
}
