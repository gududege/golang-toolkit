package app

import (
	"fmt"
	"os"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/defs"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/diag"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/logjson"
)

type UpdateOptions struct {
	DBFiles   []string
	UDTFiles  []string
	DefsPath  string
	DefsSheet string
	OutPath   string
	LogPath   string
	Strict    bool
	Verbose   bool
}

func RunUpdate(o UpdateOptions) (retErr error) {
	started := logjson.Now()
	log := logjson.UpdateLog{
		SchemaVersion: 1,
		Command:       "update",
		StartedAt:     started,
		Inputs: map[string]any{
			"db": o.DBFiles, "defs": o.DefsPath, "defsSheet": o.DefsSheet,
		},
		Outputs:  map[string]any{"defs": o.OutPath},
		Changes:  []defs.Change{},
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
		fmt.Fprintln(os.Stderr, "reading DB sources and definitions...")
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
	updateSrc := src
	if defs.IsExpandedDefinitions(rows) {
		var expandWarnings []diag.Warning
		updateSrc, expandWarnings = defs.ExpandNodesSource(src)
		log.Warnings = append(log.Warnings, expandWarnings...)
	}
	res, err := defs.Update(rows, updateSrc)
	if err != nil {
		return fail(err)
	}
	log.Summary = res.Summary
	log.Changes = res.Changes
	log.Warnings = append(log.Warnings, res.Warnings...)

	if o.Strict && len(log.Warnings) > 0 {
		return fail(fmt.Errorf("strict mode: %d warning(s) found", len(log.Warnings)))
	}
	style, err := defs.ReadTableStyle(o.DefsPath, o.DefsSheet)
	if err != nil {
		return fail(err)
	}
	if err := defs.WriteUpdateRows(o.OutPath, res.Rows, style); err != nil {
		return fail(err)
	}
	log.Status = "success"
	log.FinishedAt = logjson.Now()
	if err := logjson.Write(o.LogPath, log); err != nil {
		return err
	}
	fmt.Printf("updated %s: %d rows (%d added, %d updated, %d removed, %d warnings)\n",
		o.OutPath, len(res.Rows), res.Summary.Added, res.Summary.Updated, res.Summary.Removed, len(log.Warnings))
	return nil
}
