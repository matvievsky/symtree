// Package protoextractor implements the protobuf backend of the
// language-agnostic extractor contract.
//
// Extraction is hand-written (lexer + recursive-descent parser, standard
// library only) and covers proto2 and proto3 messages, enums, services,
// and rpc methods. Navigation modes (-impl/-refs/-warmup) and call
// resolution have no protobuf counterpart: WithCalls is a no-op and the
// generic renderers report no resolved call edges. Options.IncludeTests
// is likewise a no-op, as protobuf has no test-file concept.
package protoextractor

import (
	"fmt"
	"strings"
)

// Decl kinds in the internal file model.
const (
	declMessage = "message"
	declEnum    = "enum"
	declService = "service"
	declRPC     = "rpc"
)

// decl is one parsed declaration: a message, enum, service, or rpc.
type decl struct {
	Kind      string // message | enum | service | rpc
	Name      string // simple name
	Path      string // dotted path (Outer.Inner for nested messages/enums)
	Line      int    // 1-based keyword line
	Start     int    // byte offset of declaration (including leading comment)
	End       int    // byte offset just past the closing brace or semicolon
	Members   []string
	Signature string
}

// fileModel is the structured result of parsing one .proto file.
type fileModel struct {
	Syntax  string
	Imports []string
	Decls   []*decl
}

// Token kinds.
const (
	tokIdent = iota
	tokNumber
	tokString
	tokPunct
	tokEOF
)

// token is one lexical token with its byte span and 1-based line.
type token struct {
	kind  int
	text  string
	value string // decoded value for string tokens
	off   int
	end   int
	line  int
}

// lex tokenizes src, skipping whitespace and // and /* */ comments.
// Unterminated strings and block comments are errors.
func lex(src []byte) ([]token, error) {
	var toks []token
	line, i := 1, 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			startLine := line
			i += 2
			closed := false
			for i+1 < len(src) {
				if src[i] == '*' && src[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				if src[i] == '\n' {
					line++
				}
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated block comment starting at line %d", startLine)
			}
		case c == '"' || c == '\'':
			start, startLine := i, line
			quote := c
			i++
			closed := false
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					i += 2
					continue
				}
				if src[i] == '\n' {
					break
				}
				if src[i] == quote {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated string starting at line %d", startLine)
			}
			raw := string(src[start:i])
			toks = append(toks, token{kind: tokString, text: raw, value: unquote(raw), off: start, end: i, line: startLine})
		case isIdentStart(c):
			start := i
			for i < len(src) && isIdentChar(src[i]) {
				i++
			}
			toks = append(toks, token{kind: tokIdent, text: string(src[start:i]), off: start, end: i, line: line})
		case c >= '0' && c <= '9':
			start := i
			for i < len(src) && (isIdentChar(src[i]) || src[i] == '.') {
				i++
			}
			toks = append(toks, token{kind: tokNumber, text: string(src[start:i]), off: start, end: i, line: line})
		default:
			toks = append(toks, token{kind: tokPunct, text: string(c), off: i, end: i + 1, line: line})
			i++
		}
	}
	toks = append(toks, token{kind: tokEOF, line: line})
	return toks, nil
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentChar(c byte) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }

func unquote(raw string) string {
	if len(raw) < 2 {
		return raw
	}
	var out []byte
	for i := 1; i < len(raw)-1; i++ {
		if raw[i] == '\\' && i+1 < len(raw)-1 {
			i++
			switch raw[i] {
			case 'n':
				out = append(out, '\n')
			case 't':
				out = append(out, '\t')
			case 'r':
				out = append(out, '\r')
			default:
				out = append(out, raw[i])
			}
			continue
		}
		out = append(out, raw[i])
	}
	return string(out)
}

// parser is a recursive-descent parser over lexed tokens.
type parser struct {
	src  []byte
	toks []token
	pos  int
	// lastCloseEnd is the end offset of the closing brace consumed by
	// the most recent skipBalancedBraces call.
	lastCloseEnd int
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (p *parser) next() token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *parser) isIdent(s string) bool {
	t := p.peek()
	return t.kind == tokIdent && t.text == s
}

func (p *parser) isPunct(s string) bool {
	t := p.peek()
	return t.kind == tokPunct && t.text == s
}

func (p *parser) expectPunct(s string) error {
	t := p.next()
	if t.kind != tokPunct || t.text != s {
		return fmt.Errorf("line %d: expected %q, got %q", t.line, s, t.text)
	}
	return nil
}

func (p *parser) expectIdent() (token, error) {
	t := p.next()
	if t.kind != tokIdent {
		return t, fmt.Errorf("line %d: expected identifier, got %q", t.line, t.text)
	}
	return t, nil
}

// parseFile parses one .proto file's bytes into a fileModel.
func parseFile(src []byte) (*fileModel, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{src: src, toks: toks}
	m := &fileModel{}
	for p.peek().kind != tokEOF {
		switch {
		case p.isIdent("syntax"):
			p.next()
			if err := p.expectPunct("="); err != nil {
				return nil, err
			}
			t := p.next()
			if t.kind != tokString {
				return nil, fmt.Errorf("line %d: expected syntax string", t.line)
			}
			m.Syntax = t.value
			if err := p.expectPunct(";"); err != nil {
				return nil, err
			}
		case p.isIdent("package"):
			p.next()
			if _, err := p.parseDotted(); err != nil {
				return nil, err
			}
			if err := p.expectPunct(";"); err != nil {
				return nil, err
			}
		case p.isIdent("import"):
			p.next()
			if p.isIdent("public") || p.isIdent("weak") {
				p.next()
			}
			t := p.next()
			if t.kind != tokString {
				return nil, fmt.Errorf("line %d: expected import path string", t.line)
			}
			m.Imports = append(m.Imports, t.value)
			if err := p.expectPunct(";"); err != nil {
				return nil, err
			}
		case p.isIdent("option"):
			if err := p.skipStatement(); err != nil {
				return nil, err
			}
		case p.isIdent("message"), p.isIdent("enum"), p.isIdent("service"):
			decls, err := p.parseNamedDecl("", true)
			if err != nil {
				return nil, err
			}
			m.Decls = append(m.Decls, decls...)
		default:
			if err := p.skipUnknown(); err != nil {
				return nil, err
			}
		}
	}
	return m, nil
}

// parseNamedDecl parses a message/enum/service starting at its keyword.
// The first element of the result is the declaration itself; nested
// declarations (messages/enums/rpcs) follow in source order.
func (p *parser) parseNamedDecl(prefix string, top bool) ([]*decl, error) {
	kw := p.next()
	nameTok, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	d := &decl{
		Kind:  kw.text,
		Name:  nameTok.text,
		Path:  joinPath(prefix, nameTok.text),
		Line:  kw.line,
		Start: leadingCommentStart(p.src, kw.off),
	}
	if err := p.expectPunct("{"); err != nil {
		return nil, err
	}
	var nested []*decl
	switch kw.text {
	case declMessage:
		nested, err = p.parseMessageBody(d)
		d.Signature = "message " + d.Path
	case declEnum:
		err = p.parseEnumBody(d)
		d.Signature = "enum " + d.Name
	case declService:
		nested, err = p.parseServiceBody(d)
		d.Signature = "service " + d.Name
	default:
		err = fmt.Errorf("line %d: unsupported declaration %q", kw.line, kw.text)
	}
	if err != nil {
		return nil, err
	}
	return append([]*decl{d}, nested...), nil
}

func joinPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func (p *parser) parseMessageBody(d *decl) ([]*decl, error) {
	var nested []*decl
	for {
		switch {
		case p.peek().kind == tokEOF:
			return nil, fmt.Errorf("line %d: unbalanced braces: message %s not closed", d.Line, d.Path)
		case p.isPunct("}"):
			d.End = p.next().end
			return nested, nil
		case p.isIdent("message"), p.isIdent("enum"):
			ds, err := p.parseNamedDecl(d.Path, false)
			if err != nil {
				return nil, err
			}
			nested = append(nested, ds...)
		case p.isIdent("oneof"):
			if err := p.parseOneof(d); err != nil {
				return nil, err
			}
		case p.isIdent("option"):
			if err := p.skipStatement(); err != nil {
				return nil, err
			}
		case p.isIdent("reserved"), p.isIdent("extensions"), p.isIdent("extend"):
			if err := p.skipUnknown(); err != nil {
				return nil, err
			}
		case p.looksLikeField():
			member, err := p.parseField("")
			if err != nil {
				return nil, err
			}
			d.Members = append(d.Members, member)
		default:
			if err := p.skipUnknown(); err != nil {
				return nil, err
			}
		}
	}
}

func (p *parser) parseOneof(d *decl) error {
	p.next() // oneof
	name, err := p.expectIdent()
	if err != nil {
		return err
	}
	if err := p.expectPunct("{"); err != nil {
		return err
	}
	for {
		switch {
		case p.peek().kind == tokEOF:
			return fmt.Errorf("unbalanced braces: oneof %s not closed", name.text)
		case p.isPunct("}"):
			p.next()
			return nil
		case p.isIdent("option"):
			if err := p.skipStatement(); err != nil {
				return err
			}
		case p.looksLikeField():
			member, err := p.parseField(name.text)
			if err != nil {
				return err
			}
			d.Members = append(d.Members, member)
		default:
			if err := p.skipUnknown(); err != nil {
				return err
			}
		}
	}
}

func (p *parser) parseEnumBody(d *decl) error {
	for {
		switch {
		case p.peek().kind == tokEOF:
			return fmt.Errorf("line %d: unbalanced braces: enum %s not closed", d.Line, d.Name)
		case p.isPunct("}"):
			d.End = p.next().end
			return nil
		case p.isIdent("option"), p.isIdent("reserved"):
			if err := p.skipStatement(); err != nil {
				return err
			}
		default:
			name, err := p.expectIdent()
			if err != nil {
				return err
			}
			if err := p.expectPunct("="); err != nil {
				return err
			}
			if p.isPunct("-") {
				p.next()
			}
			v := p.next()
			if v.kind != tokNumber && v.kind != tokIdent {
				return fmt.Errorf("line %d: expected enum value number", v.line)
			}
			if p.isPunct("[") {
				if err := p.skipBalanced("[", "]"); err != nil {
					return err
				}
			}
			if err := p.expectPunct(";"); err != nil {
				return err
			}
			d.Members = append(d.Members, name.text)
		}
	}
}

func (p *parser) parseServiceBody(d *decl) ([]*decl, error) {
	var nested []*decl
	for {
		switch {
		case p.peek().kind == tokEOF:
			return nil, fmt.Errorf("line %d: unbalanced braces: service %s not closed", d.Line, d.Name)
		case p.isPunct("}"):
			d.End = p.next().end
			return nested, nil
		case p.isIdent("option"):
			if err := p.skipStatement(); err != nil {
				return nil, err
			}
		case p.isIdent("rpc"):
			r, err := p.parseRPC()
			if err != nil {
				return nil, err
			}
			d.Members = append(d.Members, r.Name)
			nested = append(nested, r)
		default:
			if err := p.skipUnknown(); err != nil {
				return nil, err
			}
		}
	}
}

func (p *parser) parseRPC() (*decl, error) {
	kw := p.next() // rpc
	name, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	d := &decl{Kind: declRPC, Name: name.text, Path: name.text, Line: kw.line, Start: leadingCommentStart(p.src, kw.off)}
	reqStream, req, err := p.parseRPCType()
	if err != nil {
		return nil, err
	}
	if !p.isIdent("returns") {
		t := p.next()
		return nil, fmt.Errorf("line %d: expected returns in rpc %s, got %q", t.line, name.text, t.text)
	}
	p.next()
	respStream, resp, err := p.parseRPCType()
	if err != nil {
		return nil, err
	}
	d.Signature = fmt.Sprintf("rpc %s(%s%s) returns (%s%s)", name.text, streamPrefix(reqStream), req, streamPrefix(respStream), resp)
	if p.isPunct(";") {
		d.End = p.next().end
		return d, nil
	}
	if p.isPunct("{") {
		if err := p.skipBalancedBraces(false); err != nil {
			return nil, err
		}
		d.End = p.lastCloseEnd
		return d, nil
	}
	t := p.next()
	return nil, fmt.Errorf("line %d: expected ';' or '{' after rpc %s", t.line, name.text)
}

func streamPrefix(s bool) string {
	if s {
		return "stream "
	}
	return ""
}

func (p *parser) parseRPCType() (bool, string, error) {
	if err := p.expectPunct("("); err != nil {
		return false, "", err
	}
	stream := false
	if p.isIdent("stream") {
		p.next()
		stream = true
	}
	typ, err := p.parseType()
	if err != nil {
		return false, "", err
	}
	if err := p.expectPunct(")"); err != nil {
		return false, "", err
	}
	return stream, typ, nil
}

// parseField parses one field and returns its rendered member string.
func (p *parser) parseField(oneof string) (string, error) {
	repeated := false
	if p.peek().kind == tokIdent {
		switch p.peek().text {
		case "optional", "required", "repeated":
			repeated = p.peek().text == "repeated"
			p.next()
		}
	}
	typ, err := p.parseType()
	if err != nil {
		return "", err
	}
	name, err := p.expectIdent()
	if err != nil {
		return "", err
	}
	if err := p.expectPunct("="); err != nil {
		return "", err
	}
	num := p.next()
	if num.kind != tokNumber && num.kind != tokIdent {
		return "", fmt.Errorf("line %d: expected field number", num.line)
	}
	if p.isPunct("[") {
		if err := p.skipBalanced("[", "]"); err != nil {
			return "", err
		}
	}
	if err := p.expectPunct(";"); err != nil {
		return "", err
	}
	var b strings.Builder
	if repeated {
		b.WriteString("repeated ")
	}
	if oneof != "" {
		b.WriteString(oneof + ".")
	}
	b.WriteString(name.text + ": " + typ)
	return b.String(), nil
}

// looksLikeField reports whether the upcoming tokens form a field
// (an '=' before any ';' or '{' at the current nesting level).
func (p *parser) looksLikeField() bool {
	for i := p.pos; i < len(p.toks); i++ {
		t := p.toks[i]
		if t.kind == tokEOF {
			return false
		}
		if t.kind == tokPunct {
			switch t.text {
			case "=":
				return true
			case ";", "{", "}":
				return false
			}
		}
	}
	return false
}

// parseType parses a scalar, dotted (optionally leading-dot), or map type.
func (p *parser) parseType() (string, error) {
	if p.isIdent("map") {
		// Distinguish map<K, V> from a message named map: require '<'.
		if i := p.pos + 1; i < len(p.toks) && p.toks[i].kind == tokPunct && p.toks[i].text == "<" {
			p.next() // map
			p.next() // <
			k, err := p.parseType()
			if err != nil {
				return "", err
			}
			if err := p.expectPunct(","); err != nil {
				return "", err
			}
			v, err := p.parseType()
			if err != nil {
				return "", err
			}
			if err := p.expectPunct(">"); err != nil {
				return "", err
			}
			return "map<" + k + ", " + v + ">", nil
		}
	}
	return p.parseDotted()
}

// parseDotted parses an optionally leading-dot dotted identifier.
func (p *parser) parseDotted() (string, error) {
	if p.isPunct(".") {
		p.next()
	}
	first, err := p.expectIdent()
	if err != nil {
		return "", err
	}
	parts := []string{first.text}
	for p.isPunct(".") {
		p.next()
		part, err := p.expectIdent()
		if err != nil {
			return "", err
		}
		parts = append(parts, part.text)
	}
	return strings.Join(parts, "."), nil
}

// skipStatement consumes through the next ';' at nesting depth 0,
// tracking (), [], and {} (strings are single tokens). Used for option,
// reserved, and extensions statements. A '}' at depth 0 or EOF before
// the ';' is a genuine syntax error.
func (p *parser) skipStatement() error {
	depthParen, depthBracket, depthBrace := 0, 0, 0
	for {
		t := p.next()
		if t.kind == tokEOF {
			return fmt.Errorf("line %d: missing ';' before end of file", t.line)
		}
		if t.kind != tokPunct {
			continue
		}
		switch t.text {
		case "(":
			depthParen++
		case ")":
			depthParen--
		case "[":
			depthBracket++
		case "]":
			depthBracket--
		case "{":
			depthBrace++
		case "}":
			if depthParen == 0 && depthBracket == 0 && depthBrace == 0 {
				return fmt.Errorf("line %d: missing ';' before '}'", t.line)
			}
			depthBrace--
		case ";":
			if depthParen == 0 && depthBracket == 0 && depthBrace == 0 {
				return nil
			}
		}
		if depthParen < 0 || depthBracket < 0 || depthBrace < 0 {
			return fmt.Errorf("line %d: unbalanced brackets", t.line)
		}
	}
}

// skipUnknown consumes an unknown construct: a balanced brace block if
// one opens before a ';', otherwise through the next ';'. Unbalanced
// braces and EOF are errors.
func (p *parser) skipUnknown() error {
	for {
		t := p.next()
		if t.kind == tokEOF {
			return fmt.Errorf("unexpected end of file: unbalanced construct")
		}
		if t.kind == tokPunct {
			switch t.text {
			case "{":
				return p.skipBalancedBraces(true)
			case ";":
				return nil
			case "}":
				return fmt.Errorf("line %d: unbalanced '}'", t.line)
			}
		}
	}
}

// skipBalancedBraces consumes a '{...}' block. When consumed is true
// the opening '{' has already been taken; otherwise it is the current
// token. The closing brace's end offset is recorded in lastCloseEnd.
func (p *parser) skipBalancedBraces(consumed bool) error {
	depth := 0
	if consumed {
		depth = 1
	}
	for {
		t := p.next()
		if t.kind == tokEOF {
			return fmt.Errorf("unbalanced braces: missing '}'")
		}
		if t.kind == tokPunct {
			switch t.text {
			case "{":
				depth++
			case "}":
				depth--
				if depth == 0 {
					// Record for rpc End via a parser-side stash.
					p.lastCloseEnd = t.end
					return nil
				}
			}
		}
	}
}

// skipBalanced consumes a bracketed block starting at open.
func (p *parser) skipBalanced(open, close string) error {
	depth := 0
	for {
		t := p.next()
		if t.kind == tokEOF {
			return fmt.Errorf("unbalanced brackets: missing %q", close)
		}
		if t.kind == tokPunct {
			if t.text == open {
				depth++
			} else if t.text == close {
				depth--
				if depth == 0 {
					return nil
				}
			}
		}
	}
}

// leadingCommentStart returns the offset to start a declaration's
// verbatim slice from: the keyword offset, or the start of a contiguous
// // block / single /* */ block directly above it with no blank line
// between.
func leadingCommentStart(src []byte, kwOff int) int {
	lineStart := kwOff
	for lineStart > 0 && src[lineStart-1] != '\n' {
		lineStart--
	}
	if lineStart == 0 {
		return kwOff
	}
	// Previous line spans [prevStart, prevEnd); prevEnd is the newline.
	prevEnd := lineStart - 1
	prevStart := prevEnd
	for prevStart > 0 && src[prevStart-1] != '\n' {
		prevStart--
	}
	prev := strings.TrimSpace(string(src[prevStart:prevEnd]))
	if prev == "" {
		return kwOff
	}
	if strings.HasPrefix(prev, "//") {
		start := prevStart
		for start > 0 {
			ls := start
			for ls > 0 && src[ls-1] != '\n' {
				ls--
			}
			if ls == 0 {
				break // no line above the current comment line
			}
			pe := ls - 1
			ps := pe
			for ps > 0 && src[ps-1] != '\n' {
				ps--
			}
			if !strings.HasPrefix(strings.TrimSpace(string(src[ps:pe])), "//") {
				break
			}
			start = ps
		}
		return start
	}
	if strings.HasSuffix(prev, "*/") {
		if at := strings.LastIndex(string(src[:prevEnd]), "/*"); at >= 0 {
			return at
		}
	}
	return kwOff
}
