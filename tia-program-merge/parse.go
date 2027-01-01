package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// BlockType is the TIA Portal source block type, matching tia-program-split.
type BlockType string

const (
	BlockTypeTYPE              BlockType = "TYPE"
	BlockTypeDataBlock         BlockType = "DATA_BLOCK"
	BlockTypeFunction          BlockType = "FUNCTION"
	BlockTypeFunctionBlock     BlockType = "FUNCTION_BLOCK"
	BlockTypeOrganizationBlock BlockType = "ORGANIZATION_BLOCK"
)

// Block is one parsed source block.
type Block struct {
	Name          string
	BlockType     BlockType
	Version       string
	CompileNumber int
	Body          string // CRLF line endings, no trailing newline
	SourcePath    string // file the block was read from
	Sequence      int    // global import order, 1-based
}

var (
	// headerRE matches a block header line at the start of a line.
	headerRE = regexp.MustCompile(`^(TYPE|DATA_BLOCK|FUNCTION_BLOCK|FUNCTION|ORGANIZATION_BLOCK)\s+"(.+?)".*$`)
	// titleRE matches the optional TITLE line right after the block header.
	titleRE = regexp.MustCompile(`^TITLE\s*=\s*%\s*version:\s*([\w|.]*)\s*%\s*CN:\s*(\d*)\s*$`)
	// versionRE matches the optional VERSION line inside a block.
	versionRE = regexp.MustCompile(`^VERSION\s*:\s*([\w|.]*)$`)
)

// parseBlocks extracts every block occurrence from a combined source text. It
// intentionally does not deduplicate by name: the merge layer reports overrides
// and decides which occurrence wins.
func parseBlocks(text string) ([]Block, error) {
	lines := strings.Split(normalizeLineEndings(text, "\n"), "\n")
	var blocks []Block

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

		blocks = append(blocks, Block{
			Name:          name,
			BlockType:     blockType,
			Version:       version,
			CompileNumber: compileNumber,
			Body:          strings.Join(lines[start:end+1], "\r\n"),
		})

		i = end + 1
	}

	return blocks, nil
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

// decodeText decodes text bytes honoring BOMs the same way the split tool does
// (UTF-8, UTF-16 LE/BE, UTF-32 LE/BE).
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
