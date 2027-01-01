package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// allowedExts are the source file extensions accepted by the merge scanner.
var allowedExts = []string{".scl", ".awl", ".udt", ".db"}

// sniffLimit is how many leading bytes are inspected to decide whether a file
// is a text source file or a binary file.
const sniffLimit = 8192

func isAllowedExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range allowedExts {
		if ext == e {
			return true
		}
	}
	return false
}

// walkSourceFiles recursively collects source files under roots in input order.
// Within one root, filepath.WalkDir visits entries in lexical order.
func walkSourceFiles(roots []string) ([]string, error) {
	var files []string
	for _, root := range roots {
		fi, err := os.Stat(root)
		if err != nil {
			return nil, fmt.Errorf("scan path %q: %w", root, err)
		}
		if !fi.IsDir() {
			return nil, fmt.Errorf("scan path %q is not a directory", root)
		}
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf("access %q: %w", path, err)
			}
			if d.IsDir() {
				return nil
			}
			if isAllowedExt(path) {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk %q: %w", root, err)
		}
	}
	return files, nil
}

// isLikelyText reports whether the leading bytes of data look like an ASCII,
// UTF-8 (with or without BOM) or UTF-16 (with BOM) text file. It rejects
// binary content such as NUL bytes, invalid sequences and control characters.
func isLikelyText(data []byte) bool {
	if len(data) == 0 {
		return true
	}

	prefix := data
	truncated := false
	if len(prefix) > sniffLimit {
		prefix = prefix[:sniffLimit]
		truncated = true
	}
	if truncated {
		// Prefer ending the prefix at a line boundary to avoid cutting a
		// multi-byte character in half.
		if idx := bytes.LastIndexByte(prefix, '\n'); idx >= 0 {
			prefix = prefix[:idx+1]
		}
	}

	switch {
	case len(prefix) >= 3 && prefix[0] == 0xEF && prefix[1] == 0xBB && prefix[2] == 0xBF:
		return isTextUTF8(prefix[3:], truncated)
	case len(prefix) >= 4 && prefix[0] == 0xFF && prefix[1] == 0xFE && prefix[2] == 0x00 && prefix[3] == 0x00:
		// UTF-32 LE is not in the accepted encoding list.
		return false
	case len(prefix) >= 4 && prefix[0] == 0x00 && prefix[1] == 0x00 && prefix[2] == 0xFE && prefix[3] == 0xFF:
		// UTF-32 BE is not in the accepted encoding list.
		return false
	case len(prefix) >= 2 && prefix[0] == 0xFF && prefix[1] == 0xFE:
		return isTextUTF16(prefix[2:], true, truncated)
	case len(prefix) >= 2 && prefix[0] == 0xFE && prefix[1] == 0xFF:
		return isTextUTF16(prefix[2:], false, truncated)
	default:
		return isTextUTF8(prefix, truncated)
	}
}

func isAllowedASCIIByte(b byte) bool {
	return b == '\t' || b == '\n' || b == '\r' || (b >= 0x20 && b <= 0x7E)
}

func isDisallowedRune(r rune) bool {
	if r < utf8.RuneSelf {
		return !isAllowedASCIIByte(byte(r))
	}
	return unicode.IsControl(r)
}

func isTextUTF8(b []byte, truncated bool) bool {
	for len(b) > 0 {
		if b[0] < utf8.RuneSelf {
			if !isAllowedASCIIByte(b[0]) {
				return false
			}
			b = b[1:]
			continue
		}
		if !utf8.FullRune(b) {
			return truncated
		}
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			return false
		}
		if isDisallowedRune(r) {
			return false
		}
		b = b[size:]
	}
	return true
}

func isTextUTF16(b []byte, littleEndian, truncated bool) bool {
	if len(b)%2 != 0 {
		if truncated {
			b = b[:len(b)-1]
		} else {
			return false
		}
	}

	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		var v uint16
		if littleEndian {
			v = uint16(b[i]) | uint16(b[i+1])<<8
		} else {
			v = uint16(b[i])<<8 | uint16(b[i+1])
		}
		units = append(units, v)
	}

	for i := 0; i < len(units); i++ {
		v := units[i]
		var r rune
		switch {
		case v >= 0xD800 && v <= 0xDBFF:
			if i+1 >= len(units) {
				if truncated {
					return true
				}
				return false
			}
			lo := units[i+1]
			if lo < 0xDC00 || lo > 0xDFFF {
				return false
			}
			r = 0x10000 + (rune(v)-0xD800)<<10 + (rune(lo) - 0xDC00)
			i++
		case v >= 0xDC00 && v <= 0xDFFF:
			return false
		default:
			r = rune(v)
		}
		if isDisallowedRune(r) {
			return false
		}
	}
	return true
}

type scanStats struct {
	CandidateFiles int
	NonTextSkipped int
	ParseFailed    int
	EmptyFiles     int
}

// scanSourceBlocks walks all roots in order, skips non-text and unparseable
// files, and returns every parsed block occurrence with a global sequence
// number reflecting import order.
func scanSourceBlocks(roots []string, log *logger) ([]Block, scanStats, error) {
	var stats scanStats
	files, err := walkSourceFiles(roots)
	if err != nil {
		return nil, stats, err
	}
	stats.CandidateFiles = len(files)

	var blocks []Block
	seq := 0
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Warnf("skip unreadable file %s: %v", path, err)
			stats.ParseFailed++
			continue
		}
		if !isLikelyText(data) {
			log.Infof("skip non-text file: %s", path)
			stats.NonTextSkipped++
			continue
		}

		parsed, err := parseBlocks(decodeText(data))
		if err != nil {
			log.Warnf("skip file %s: %v", path, err)
			stats.ParseFailed++
			continue
		}
		if len(parsed) == 0 {
			log.Debugf("no blocks found in %s", path)
			stats.EmptyFiles++
			continue
		}

		for i := range parsed {
			seq++
			parsed[i].SourcePath = path
			parsed[i].Sequence = seq
		}
		blocks = append(blocks, parsed...)
	}

	return blocks, stats, nil
}
