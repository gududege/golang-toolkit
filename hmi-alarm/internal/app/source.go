package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gududege/golang-toolkit/hmi-alarm/internal/tia"
)

func loadSource(dbFiles, udtFiles []string) (*tia.Source, []string, error) {
	var src tia.Source
	var warnings []string
	for _, p := range dbFiles {
		s, err := tia.ParseFile(p)
		if err != nil {
			return nil, warnings, err
		}
		if err := validateDBFileName(p, s); err != nil {
			return nil, warnings, err
		}
		warnings = append(warnings, src.Merge(s)...)
	}
	for _, p := range udtFiles {
		s, err := tia.ParseFile(p)
		if err != nil {
			return nil, warnings, err
		}
		s.DBs = nil
		warnings = append(warnings, src.Merge(s)...)
	}
	return &src, warnings, nil
}

// validateDBFileName enforces the TIA export convention: the file base name
// equals the main DATA_BLOCK name.
func validateDBFileName(path string, s tia.Source) error {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if len(s.DBs) == 0 {
		return fmt.Errorf("%s: no DATA_BLOCK found; data block export file name must match the block name", path)
	}
	for _, db := range s.DBs {
		if strings.EqualFold(db.Name, base) {
			return nil
		}
	}
	return fmt.Errorf("%s: file name %q does not match DATA_BLOCK %q", path, base, s.DBs[0].Name)
}
