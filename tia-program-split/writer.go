package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// splitFileToDir writes every parsed block to its own file under outputDir.
//
// Layout matches the original program:
//   - with groupByType: <outputDir>/<BlockType>/<BlockName><inputExt>
//   - without:          <outputDir>/<BlockName><inputExt>
//
// Files are UTF-8 without BOM and use CRLF line endings inside the block body.
func splitFileToDir(inputPath, outputDir string, groupByType bool, sources []Source, log *logger) error {
	ext := filepath.Ext(inputPath)

	for _, bt := range blockTypeOrder {
		var items []Source
		for _, s := range sources {
			if s.BlockType == bt {
				items = append(items, s)
			}
		}
		if len(items) == 0 {
			continue
		}

		log.Infof("%s: %d items", bt, len(items))

		dir := outputDir
		if groupByType {
			dir = filepath.Join(outputDir, string(bt))
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %q: %w", dir, err)
		}

		for _, s := range items {
			path := filepath.Join(dir, s.Name) + ext
			if err := os.WriteFile(path, []byte(s.Body), 0o644); err != nil {
				return fmt.Errorf("write %q: %w", path, err)
			}
		}
	}

	return nil
}
