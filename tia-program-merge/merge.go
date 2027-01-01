package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// mergeBlocks applies the global name-based override rule: a later block with
// the same name replaces the earlier one regardless of block type. Same-type
// overrides are logged at information level, type changes at warning level.
func mergeBlocks(all []Block, log *logger) []Block {
	merged := make([]Block, 0, len(all))
	index := make(map[string]int, len(all))

	for _, b := range all {
		idx, exists := index[b.Name]
		if !exists {
			index[b.Name] = len(merged)
			merged = append(merged, b)
			continue
		}

		prev := merged[idx]
		if prev.BlockType == b.BlockType {
			log.Infof("override block %q (%s): %s -> %s", b.Name, b.BlockType, prev.SourcePath, b.SourcePath)
		} else {
			log.Warnf("override block %q with different type (%s -> %s): %s -> %s",
				b.Name, prev.BlockType, b.BlockType, prev.SourcePath, b.SourcePath)
		}
		merged[idx] = b
	}

	return merged
}

// renderMerged joins block bodies with a blank line and a trailing CRLF.
func renderMerged(blocks []Block) []byte {
	if len(blocks) == 0 {
		return nil
	}
	bodies := make([]string, len(blocks))
	for i, b := range blocks {
		bodies[i] = b.Body
	}
	return []byte(strings.Join(bodies, "\r\n\r\n") + "\r\n")
}

func writeMergedFile(path string, blocks []Block) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %q: %w", dir, err)
		}
	}
	if err := os.WriteFile(path, renderMerged(blocks), 0o644); err != nil {
		return fmt.Errorf("write %q: %w", path, err)
	}
	return nil
}
