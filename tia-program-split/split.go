package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// BlockType is the TIA Portal source block type, matching the original tool's
// enum names and output subdirectory names.
type BlockType string

const (
	BlockTypeTYPE              BlockType = "TYPE"
	BlockTypeDataBlock         BlockType = "DATA_BLOCK"
	BlockTypeFunction          BlockType = "FUNCTION"
	BlockTypeFunctionBlock     BlockType = "FUNCTION_BLOCK"
	BlockTypeOrganizationBlock BlockType = "ORGANIZATION_BLOCK"
)

// blockTypeOrder matches the original enum declaration order, which also
// defines the order in which type subdirectories are created and logged.
var blockTypeOrder = []BlockType{
	BlockTypeTYPE,
	BlockTypeDataBlock,
	BlockTypeFunction,
	BlockTypeFunctionBlock,
	BlockTypeOrganizationBlock,
}

// Source is one parsed block from a combined source file.
type Source struct {
	Name          string
	BlockType     BlockType
	Version       string
	CompileNumber int
	AppendNumber  int
	Body          string
}

var (
	// headerRE matches a block header line at the start of a line, mirroring
	// the original regex: ^(TYPE|DATA_BLOCK|FUNCTION|FUNCTION_BLOCK|ORGANIZATION_BLOCK)\s"name".*
	headerRE = regexp.MustCompile(`^(TYPE|DATA_BLOCK|FUNCTION_BLOCK|FUNCTION|ORGANIZATION_BLOCK)\s+"(.+?)".*$`)
	// titleRE matches the optional TITLE line right after the block header.
	titleRE = regexp.MustCompile(`^TITLE\s*=\s*%\s*version:\s*([\w|.]*)\s*%\s*CN:\s*(\d*)\s*$`)
	// versionRE matches the optional VERSION line inside a block.
	versionRE = regexp.MustCompile(`^VERSION\s*:\s*([\w|.]*)$`)
)

// parseSourceFile reads a source file and splits it into blocks.
func parseSourceFile(path string) ([]Source, error) {
	text, err := readTextFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	return parseSource(text)
}

// parseSource splits the combined TIA Portal source text into individual
// blocks. Line endings are parsed as LF and written back into each block Body
// as CRLF, matching the original program.
func parseSource(text string) ([]Source, error) {
	lines := strings.Split(normalizeLineEndings(text, "\n"), "\n")
	var list []Source
	seq := 0

	for i := 0; i < len(lines); {
		m := headerRE.FindStringSubmatch(lines[i])
		if m == nil {
			i++
			continue
		}

		blockType := BlockType(m[1])
		name := m[2]
		start := i
		i++

		version := ""
		compileNumber := 0
		for i < len(lines) {
			tm := titleRE.FindStringSubmatch(lines[i])
			if tm == nil {
				break
			}
			version = tm[1]
			if tm[2] == "" {
				return nil, fmt.Errorf("invalid CN value in TITLE line of block %q: empty", name)
			}
			n, err := strconv.Atoi(tm[2])
			if err != nil {
				return nil, fmt.Errorf("invalid CN value %q in block %q: %w", tm[2], name, err)
			}
			compileNumber = n
			i++
		}

		endMarker := "END_" + string(blockType)
		end := -1
		for j := i; j < len(lines); j++ {
			if lines[j] == endMarker {
				end = j
				break
			}
		}
		if end == -1 {
			return nil, fmt.Errorf("syntax error in source block %q: missing %s", name, endMarker)
		}

		if version == "" {
			for k := i; k < end; k++ {
				if vm := versionRE.FindStringSubmatch(lines[k]); vm != nil {
					version = vm[1]
				}
			}
		}

		seq++
		src := Source{
			Name:          name,
			BlockType:     blockType,
			Version:       version,
			CompileNumber: compileNumber,
			AppendNumber:  seq,
			Body:          strings.Join(lines[start:end+1], "\r\n"),
		}

		// Duplicate block names: the later block replaces the earlier one and
		// moves to the end of the list, matching the original behavior.
		list = removeByName(list, name)
		list = append(list, src)

		i = end + 1
	}

	return list, nil
}

func removeByName(list []Source, name string) []Source {
	for i := range list {
		if list[i].Name == name {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}

// normalizeLineEndings converts CRLF and lone CR to LF, then LF to newline.
func normalizeLineEndings(s, newline string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if newline != "\n" {
		s = strings.ReplaceAll(s, "\n", newline)
	}
	return s
}

// readTextFile reads a text file, honoring the same BOM detection as .NET's
// File.ReadAllText (UTF-8, UTF-16 LE/BE, UTF-32 LE/BE).
func readTextFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return decodeText(data), nil
}

func decodeText(data []byte) string {
	switch {
	case len(data) >= 4 && data[0] == 0xFF && data[1] == 0xFE && data[2] == 0x00 && data[3] == 0x00:
		return decodeUTF32(data[4:], true)
	case len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0xFE && data[3] == 0xFF:
		return decodeUTF32(data[4:], false)
	case len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF:
		return string(data[3:])
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		return decodeUTF16(data[2:], true)
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		return decodeUTF16(data[2:], false)
	default:
		return string(data)
	}
}

func decodeUTF16(b []byte, littleEndian bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		var v uint16
		if littleEndian {
			v = uint16(b[i]) | uint16(b[i+1])<<8
		} else {
			v = uint16(b[i])<<8 | uint16(b[i+1])
		}
		u = append(u, v)
	}
	return string(utf16.Decode(u))
}

func decodeUTF32(b []byte, littleEndian bool) string {
	var sb strings.Builder
	for i := 0; i+3 < len(b); i += 4 {
		var v uint32
		if littleEndian {
			v = uint32(b[i]) | uint32(b[i+1])<<8 | uint32(b[i+2])<<16 | uint32(b[i+3])<<24
		} else {
			v = uint32(b[i])<<24 | uint32(b[i+1])<<16 | uint32(b[i+2])<<8 | uint32(b[i+3])
		}
		r := rune(v)
		if !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
