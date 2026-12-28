package logjson

import (
	"encoding/json"
	"time"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/defs"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/diag"
	"github.com/gududege/golang-toolkit/hmi-alarm/internal/fsutil"
)

type ErrorInfo struct {
	Message string `json:"message"`
}

type InitSummary struct {
	Types            int `json:"types"`
	Members          int `json:"members"`
	CommentedMembers int `json:"commentedMembers"`
	Warnings         int `json:"warnings"`
}

type InitLog struct {
	SchemaVersion int            `json:"schemaVersion"`
	Command       string         `json:"command"`
	StartedAt     string         `json:"startedAt"`
	FinishedAt    string         `json:"finishedAt"`
	Status        string         `json:"status"`
	Inputs        map[string]any `json:"inputs"`
	Outputs       map[string]any `json:"outputs"`
	Summary       InitSummary    `json:"summary"`
	Warnings      []diag.Warning `json:"warnings"`
	Error         *ErrorInfo     `json:"error,omitempty"`
}

type UpdateLog struct {
	SchemaVersion int            `json:"schemaVersion"`
	Command       string         `json:"command"`
	StartedAt     string         `json:"startedAt"`
	FinishedAt    string         `json:"finishedAt"`
	Status        string         `json:"status"`
	Inputs        map[string]any `json:"inputs"`
	Outputs       map[string]any `json:"outputs"`
	Summary       defs.Summary   `json:"summary"`
	Changes       []defs.Change  `json:"changes"`
	Warnings      []diag.Warning `json:"warnings"`
	Error         *ErrorInfo     `json:"error,omitempty"`
}

type GenerateCounts struct {
	DBEntries        int `json:"dbEntries"`
	Alarms           int `json:"alarms"`
	SkippedNonBool   int `json:"skippedNonBool"`
	SkippedEmptyText int `json:"skippedEmptyText"`
	SkippedInfo      int `json:"skippedInfoSeverity"`
	Warnings         int `json:"warnings"`
}

type GenerateLog struct {
	SchemaVersion int            `json:"schemaVersion"`
	Command       string         `json:"command"`
	StartedAt     string         `json:"startedAt"`
	FinishedAt    string         `json:"finishedAt"`
	Status        string         `json:"status"`
	Inputs        map[string]any `json:"inputs"`
	Outputs       map[string]any `json:"outputs"`
	Counts        GenerateCounts `json:"counts"`
	Warnings      []diag.Warning `json:"warnings"`
	Error         *ErrorInfo     `json:"error,omitempty"`
}

func Now() string {
	return time.Now().Format(time.RFC3339)
}

func Write(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return fsutil.WriteFileAtomic(path, data)
}
