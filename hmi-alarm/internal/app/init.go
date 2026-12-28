package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/defs"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/diag"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/logjson"
)

type InitOptions struct {
	DBFiles  []string
	UDTFiles []string
	OutPath  string
	LogPath  string
	Strict   bool
	Verbose  bool
}

func RunInit(o InitOptions) error {
	log := logjson.InitLog{
		SchemaVersion: 1,
		Command:       "init",
		StartedAt:     logjson.Now(),
		Inputs:        map[string]any{"db": o.DBFiles, "udt": o.UDTFiles},
		Outputs:       map[string]any{"defs": o.OutPath},
		Warnings:      []diag.Warning{},
	}
	fail := func(err error) error {
		log.Status = "error"
		log.FinishedAt = logjson.Now()
		log.Error = &logjson.ErrorInfo{Message: err.Error()}
		_ = logjson.Write(o.LogPath, log)
		return err
	}

	if o.Verbose {
		fmt.Fprintln(os.Stderr, "parsing DB and UDT sources...")
	}
	src, mergeWarnings, err := loadSource(o.DBFiles, o.UDTFiles)
	if err != nil {
		return fail(err)
	}
	for _, w := range mergeWarnings {
		if strings.Contains(w, "differs between inputs") {
			log.Warnings = append(log.Warnings, diag.Warning{Code: "CONFLICTING_UDT", Message: w})
			return fail(fmt.Errorf("%s", w))
		}
		log.Warnings = append(log.Warnings, diag.Warning{Code: "DUPLICATE_INPUT", Message: w})
	}

	rows, summary, warnings, err := defs.InitRows(src)
	log.Warnings = append(log.Warnings, warnings...)
	log.Summary = logjson.InitSummary{
		Types:            summary.Types,
		Members:          summary.Members,
		CommentedMembers: summary.CommentedMembers,
		Warnings:         len(log.Warnings),
	}
	if err != nil {
		return fail(err)
	}
	if o.Strict && len(log.Warnings) > 0 {
		return fail(fmt.Errorf("strict mode: %d warning(s) found", len(log.Warnings)))
	}
	if err := defs.WriteRows(o.OutPath, rows); err != nil {
		return fail(err)
	}
	log.Status = "success"
	log.FinishedAt = logjson.Now()
	if err := logjson.Write(o.LogPath, log); err != nil {
		return err
	}
	fmt.Printf("initialized %s: %d root objects, %d nodes (%d warnings)\n",
		o.OutPath, summary.Types, summary.Members, len(log.Warnings))
	return nil
}
