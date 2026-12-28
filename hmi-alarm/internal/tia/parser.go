package tia

import (
	"fmt"
	"os"
	"strings"
	"unicode"
)

type ParseError struct {
	File string
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.File == "" {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg)
}

type tokenKind int

const (
	tokWord tokenKind = iota
	tokString
	tokSymbol
	tokComment
)

type token struct {
	kind  tokenKind
	text  string
	line  int
	start int
	end   int
}

func lex(src string) ([]token, error) {
	var out []token
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		if c == '\n' {
			line++
			i++
			continue
		}
		if unicode.IsSpace(rune(c)) {
			i++
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			start := i
			i += 2
			for i < len(src) && src[i] != '\n' {
				i++
			}
			out = append(out, token{kind: tokComment, text: strings.TrimSpace(src[start+2 : i]), line: line, start: start, end: i})
			continue
		}
		if c == '(' && i+1 < len(src) && src[i+1] == '*' {
			startLine := line
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == ')') {
				if src[i] == '\n' {
					line++
				}
				i++
			}
			if i+1 >= len(src) {
				return nil, &ParseError{Line: startLine, Msg: "unterminated block comment"}
			}
			i += 2
			continue
		}
		if c == '"' || c == '\'' {
			quote := c
			start := i
			startLine := line
			i++
			var b strings.Builder
			closed := false
			for i < len(src) {
				if src[i] == '\n' {
					line++
				}
				if src[i] == quote {
					if i+1 < len(src) && src[i+1] == quote {
						b.WriteByte(quote)
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteByte(src[i])
				i++
			}
			if !closed {
				return nil, &ParseError{Line: startLine, Msg: "unterminated string"}
			}
			out = append(out, token{kind: tokString, text: b.String(), line: startLine, start: start, end: i})
			continue
		}
		if isWordStart(c) {
			start := i
			i++
			for i < len(src) && isWordPart(src[i]) {
				i++
			}
			out = append(out, token{kind: tokWord, text: src[start:i], line: line, start: start, end: i})
			continue
		}
		if c >= '0' && c <= '9' {
			start := i
			i++
			for i < len(src) && (isWordPart(src[i]) || src[i] == '.' || src[i] == '#') {
				i++
			}
			out = append(out, token{kind: tokWord, text: src[start:i], line: line, start: start, end: i})
			continue
		}
		out = append(out, token{kind: tokSymbol, text: string(c), line: line, start: i, end: i + 1})
		i++
	}
	return out, nil
}

func isWordStart(c byte) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func isWordPart(c byte) bool {
	return isWordStart(c) || c >= '0' && c <= '9'
}

type parser struct {
	file string
	src  string
	toks []token
	pos  int
}

// ParseFile parses a TIA data block or UDT source file.
func ParseFile(path string) (Source, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Source{}, fmt.Errorf("read %s: %w", path, err)
	}
	src := strings.TrimPrefix(string(data), "\ufeff")
	return ParseString(src, path)
}

func ParseString(src, file string) (Source, error) {
	toks, err := lex(src)
	if err != nil {
		if pe, ok := err.(*ParseError); ok {
			pe.File = file
		}
		return Source{}, err
	}
	p := &parser{file: file, src: src, toks: toks}
	var out Source
	for {
		p.skipComments()
		if p.pos >= len(p.toks) {
			break
		}
		t := p.toks[p.pos]
		switch strings.ToUpper(t.text) {
		case "TYPE":
			u, err := p.parseType()
			if err != nil {
				return Source{}, err
			}
			out.UDTs = append(out.UDTs, u)
		case "DATA_BLOCK":
			db, err := p.parseDataBlock()
			if err != nil {
				return Source{}, err
			}
			out.DBs = append(out.DBs, db)
		default:
			p.pos++
		}
	}
	return out, nil
}

func (p *parser) errAt(t token, format string, args ...any) error {
	return &ParseError{File: p.file, Line: t.line, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser) skipComments() {
	for p.pos < len(p.toks) && p.toks[p.pos].kind == tokComment {
		p.pos++
	}
}

func (p *parser) skipAttributeBlocks() {
	for p.pos < len(p.toks) && p.toks[p.pos].kind == tokSymbol && p.toks[p.pos].text == "{" {
		depth := 0
		for p.pos < len(p.toks) {
			t := p.toks[p.pos]
			p.pos++
			if t.kind == tokSymbol && t.text == "{" {
				depth++
			} else if t.kind == tokSymbol && t.text == "}" {
				depth--
				if depth == 0 {
					break
				}
			}
		}
	}
}

func (p *parser) nextName() (token, error) {
	p.skipComments()
	if p.pos >= len(p.toks) {
		return token{}, &ParseError{File: p.file, Line: 1, Msg: "unexpected end of file"}
	}
	t := p.toks[p.pos]
	if t.kind != tokWord && t.kind != tokString {
		return token{}, p.errAt(t, "expected a name, got %q", t.text)
	}
	p.pos++
	return t, nil
}

func (p *parser) parseType() (UDT, error) {
	p.pos++ // TYPE
	nameTok, err := p.nextName()
	if err != nil {
		return UDT{}, err
	}
	u := UDT{Name: nameTok.text, Line: nameTok.line, File: p.file}
	opener, err := p.findOpener("END_TYPE")
	if err != nil {
		return UDT{}, err
	}
	members, err := p.parseMemberBlock(opener)
	if err != nil {
		return UDT{}, err
	}
	u.Members = members
	if err := p.consumeEnd("END_TYPE", nameTok); err != nil {
		return UDT{}, err
	}
	return u, nil
}

func (p *parser) parseDataBlock() (DataBlock, error) {
	p.pos++ // DATA_BLOCK
	nameTok, err := p.nextName()
	if err != nil {
		return DataBlock{}, err
	}
	db := DataBlock{Name: nameTok.text, Line: nameTok.line, File: p.file}
	opener, err := p.findOpener("END_DATA_BLOCK")
	if err != nil {
		return DataBlock{}, err
	}
	members, err := p.parseMemberBlock(opener)
	if err != nil {
		return DataBlock{}, err
	}
	db.Instances = members
	for p.pos < len(p.toks) {
		t := p.toks[p.pos]
		up := strings.ToUpper(t.text)
		if up == "END_DATA_BLOCK" {
			p.pos++
			if p.pos < len(p.toks) && p.toks[p.pos].kind == tokSymbol && p.toks[p.pos].text == ";" {
				p.pos++
			}
			return db, nil
		}
		if up == "TYPE" || up == "DATA_BLOCK" {
			return DataBlock{}, p.errAt(t, "unexpected %s before END_DATA_BLOCK", up)
		}
		p.pos++
	}
	return DataBlock{}, &ParseError{File: p.file, Line: nameTok.line, Msg: "data block " + db.Name + " is not closed by END_DATA_BLOCK"}
}

func (p *parser) findOpener(stop string) (token, error) {
	braceDepth := 0
	for p.pos < len(p.toks) {
		t := p.toks[p.pos]
		up := strings.ToUpper(t.text)
		if t.kind == tokSymbol && t.text == "{" {
			braceDepth++
			p.pos++
			continue
		}
		if t.kind == tokSymbol && t.text == "}" {
			if braceDepth > 0 {
				braceDepth--
			}
			p.pos++
			continue
		}
		if braceDepth > 0 {
			p.pos++
			continue
		}
		switch up {
		case "STRUCT", "VAR":
			p.pos++
			return t, nil
		case stop:
			return token{}, p.errAt(t, "declaration block has no STRUCT or VAR before %s", stop)
		case "BEGIN":
			if stop == "END_DATA_BLOCK" {
				return token{}, p.errAt(t, "data block reached BEGIN before a declaration block")
			}
		}
		p.pos++
	}
	return token{}, &ParseError{File: p.file, Line: 1, Msg: "declaration block has no STRUCT or VAR"}
}

func (p *parser) parseMemberBlock(opener token) ([]Member, error) {
	endWord := "END_STRUCT"
	if strings.EqualFold(opener.text, "VAR") {
		endWord = "END_VAR"
	}
	var members []Member
	var pending []string
memberLoop:
	for {
		if p.pos >= len(p.toks) {
			return nil, &ParseError{File: p.file, Line: opener.line, Msg: "declaration block is not closed by " + endWord}
		}
		t := p.toks[p.pos]
		if t.kind == tokComment {
			pending = append(pending, t.text)
			p.pos++
			continue
		}
		up := strings.ToUpper(t.text)
		if t.kind == tokWord {
			switch up {
			case endWord:
				p.pos++
				if p.pos < len(p.toks) && p.toks[p.pos].kind == tokSymbol && p.toks[p.pos].text == ";" {
					p.pos++
				}
				return members, nil
			case "END_STRUCT", "END_VAR":
				return nil, p.errAt(t, "declaration opened by %s at line %d is closed by %s", opener.text, opener.line, t.text)
			case "STRUCT", "VAR":
				return nil, p.errAt(t, "nested %s is not supported inside a declaration block", t.text)
			}
		}
		if t.kind == tokSymbol && t.text == ";" {
			p.pos++
			continue
		}
		if t.kind != tokWord && t.kind != tokString {
			return nil, p.errAt(t, "expected a member name, got %q", t.text)
		}
		nameTok := t
		p.pos++
		p.skipComments()
		p.skipAttributeBlocks()
		p.skipComments()
		if p.pos >= len(p.toks) || p.toks[p.pos].kind != tokSymbol || p.toks[p.pos].text != ":" {
			return nil, p.errAt(nameTok, "member %s has no ':'", nameTok.text)
		}
		colon := p.toks[p.pos]
		p.pos++
		p.skipComments()
		p.skipAttributeBlocks()
		p.skipComments()
		if p.pos < len(p.toks) {
			first := p.toks[p.pos]
			if first.kind == tokWord && strings.EqualFold(first.text, "STRUCT") {
				p.pos++
				children, err := p.parseMemberBlock(first)
				if err != nil {
					return nil, err
				}
				var comments []string
				comments = append(comments, pending...)
				pending = nil
				members = append(members, Member{
					Name:     nameTok.text,
					Type:     "Struct",
					Comment:  strings.TrimSpace(strings.Join(comments, "\n")),
					Line:     nameTok.line,
					Children: children,
				})
				continue
			}
			if first.kind == tokWord && strings.EqualFold(first.text, "VAR") {
				return nil, p.errAt(first, "member %s uses an anonymous VAR; use a named UDT", nameTok.text)
			}
		}
		var typeToks []token
		semi := token{}
		found := false
		for p.pos < len(p.toks) {
			cur := p.toks[p.pos]
			if cur.kind == tokSymbol && cur.text == "{" {
				p.skipAttributeBlocks()
				continue
			}
			if cur.kind == tokSymbol && cur.text == ";" {
				semi = cur
				p.pos++
				found = true
				break
			}
			if cur.kind == tokSymbol && cur.text == ":" && p.pos+1 < len(p.toks) &&
				p.toks[p.pos+1].kind == tokSymbol && p.toks[p.pos+1].text == "=" {
				p.pos += 2
				for p.pos < len(p.toks) {
					d := p.toks[p.pos]
					if d.kind == tokSymbol && d.text == ";" {
						semi = d
						p.pos++
						found = true
						break
					}
					p.pos++
				}
				break
			}
			if cur.kind == tokWord && strings.EqualFold(cur.text, "STRUCT") {
				p.pos++
				children, err := p.parseMemberBlock(cur)
				if err != nil {
					return nil, err
				}
				typeToks = append(typeToks, cur)
				var comments []string
				comments = append(comments, pending...)
				pending = nil
				members = append(members, Member{
					Name:     nameTok.text,
					Type:     renderType(typeToks),
					Comment:  strings.TrimSpace(strings.Join(comments, "\n")),
					Line:     nameTok.line,
					Children: children,
				})
				continue memberLoop
			}
			if cur.kind == tokWord {
				cu := strings.ToUpper(cur.text)
				if cu == endWord || cu == "END_STRUCT" || cu == "END_VAR" {
					return nil, p.errAt(cur, "member %s is not terminated by ';'", nameTok.text)
				}
			}
			typeToks = append(typeToks, cur)
			p.pos++
		}
		if !found {
			return nil, p.errAt(nameTok, "member %s is not terminated by ';'", nameTok.text)
		}
		typeName := renderType(typeToks)
		if typeName == "" {
			return nil, p.errAt(colon, "member %s has an empty type", nameTok.text)
		}
		var comments []string
		comments = append(comments, pending...)
		pending = nil
		for p.pos < len(p.toks) {
			c := p.toks[p.pos]
			if c.kind != tokComment || c.line != semi.line {
				break
			}
			comments = append(comments, c.text)
			p.pos++
		}
		members = append(members, Member{
			Name:    nameTok.text,
			Type:    typeName,
			Comment: strings.TrimSpace(strings.Join(comments, "\n")),
			Line:    nameTok.line,
		})
	}
}

func (p *parser) consumeEnd(word string, start token) error {
	p.skipComments()
	if p.pos >= len(p.toks) {
		return &ParseError{File: p.file, Line: start.line, Msg: "missing " + word}
	}
	t := p.toks[p.pos]
	if !strings.EqualFold(t.text, word) {
		if strings.EqualFold(t.text, "TYPE") || strings.EqualFold(t.text, "DATA_BLOCK") {
			return p.errAt(t, "missing %s for declaration at line %d", word, start.line)
		}
		return p.errAt(t, "expected %s, got %q", word, t.text)
	}
	p.pos++
	if p.pos < len(p.toks) && p.toks[p.pos].kind == tokSymbol && p.toks[p.pos].text == ";" {
		p.pos++
	}
	return nil
}

func renderType(toks []token) string {
	var b strings.Builder
	last := byte(0)
	space := func() {
		if b.Len() > 0 && last != ' ' {
			b.WriteByte(' ')
			last = ' '
		}
	}
	for _, t := range toks {
		if t.kind == tokComment {
			continue
		}
		if t.kind == tokString {
			if b.Len() > 0 && last != '[' && last != '.' && last != '(' && last != ' ' {
				space()
			}
			b.WriteString(t.text)
			last = t.text[len(t.text)-1]
			continue
		}
		if t.kind == tokWord {
			if b.Len() > 0 && last != '[' && last != '.' && last != '(' && last != ' ' {
				space()
			}
			b.WriteString(t.text)
			last = t.text[len(t.text)-1]
			continue
		}
		switch t.text {
		case "[", "]", ".", "(", ")":
			b.WriteString(t.text)
			if len(t.text) > 0 {
				last = t.text[len(t.text)-1]
			}
		case ",":
			b.WriteString(", ")
			last = ' '
		default:
			space()
			b.WriteString(t.text)
			last = t.text[len(t.text)-1]
		}
	}
	return strings.TrimSpace(b.String())
}
