package syntax

import (
	"strconv"
	"strings"
)

func (l *lexer) at(delta int) byte {
	if l.offset+delta >= len(l.source) {
		return 0
	}

	return l.source[l.offset+delta]
}

func (l *lexer) take() byte {
	b := l.source[l.offset]
	l.offset++
	if b == '\n' {
		l.pos.Line++
		l.pos.Column = 1
	} else {
		l.pos.Column++
	}

	return b
}

func (l *lexer) add(pos Pos, kind Kind, text string) {
	l.tokens = append(l.tokens, Token{
		pos,
		kind,
		text,
	})
}

func (l *lexer) lex() {
	l.source = strings.TrimPrefix(l.source, "\uFEFF")
	for l.offset < len(l.source) {
		if l.pos.Column == 1 &&
			(l.disabled != 0 || l.at(0) == '#' || l.at(0) == ' ' || l.at(0) == '\t') {
			for l.at(0) == ' ' || l.at(0) == '\t' {
				l.take()
			}
			if l.at(0) == '#' || l.disabled != 0 {
				l.directive()
				continue
			}

			if l.offset == len(l.source) {
				break
			}
		}
		l.token(0)
	}
	if len(l.directives) != 0 {
		l.directives[len(l.directives)-1].Fail("unclosed #ifdef")
	}
	l.add(l.pos, EOF, "")
}

func (l *lexer) directive() {
	pos, start := l.pos, l.offset
	for l.offset < len(l.source) && l.at(0) != '\n' {
		l.take()
	}
	line, _, _ := strings.Cut(l.source[start:l.offset], "//")
	if strings.HasPrefix(line, "#") {
		parts := strings.Fields(line)
		switch parts[0] {
		case "#ifdef":
			if len(parts) != 2 || !ValidName(parts[1]) {
				pos.Fail("expected #ifdef NAME")
			}
			l.directives = append(l.directives, pos)
			if l.disabled == 0 && !l.symbols[parts[1]] {
				l.disabled = len(l.directives)
			}
		case "#endif":
			if len(parts) != 1 || len(l.directives) == 0 {
				pos.Fail("unexpected #endif")
			}

			if l.disabled == len(l.directives) {
				l.disabled = 0
			}
			l.directives = l.directives[:len(l.directives)-1]
		default:
			pos.Fail("unsupported directive %q", parts[0])
		}
	}

	if l.offset < len(l.source) {
		l.take()
	}
}

func (l *lexer) token(depth int) {
	pos, start := l.pos, l.offset
	b := l.take()
	switch {
	case b == ' ' || b == '\t' || b == '\r':
		return
	case b == '\n':
		if n := len(l.tokens); n != 0 && l.tokens[n-1].Kind != Newline {
			l.add(pos, Newline, "\n")
		}
	case b == '/' && l.at(0) == '/':
		for l.offset < len(l.source) && l.at(0) != '\n' {
			l.take()
		}
	case b == '/' && l.at(0) == '*':
		l.take()
		for l.at(0) != '*' || l.at(1) != '/' {
			if l.offset == len(l.source) {
				pos.Fail("unterminated block comment")
			}
			l.take()
		}
		l.take()
		l.take()
		if l.pos.Line != pos.Line {
			l.add(pos, Newline, "\n")
		}
	case b == 'f' && l.at(0) == '"':
		l.take()
		l.quoted(pos, true, depth)
	case isLetter(b):
		for namePart(l.at(0)) {
			l.take()
		}
		l.add(pos, Ident, l.source[start:l.offset])
	case isDigit(b):
		kind := Integer
		if b == '0' && strings.ContainsRune("xXbBoO", rune(l.at(0))) {
			l.take()
			for namePart(l.at(0)) {
				l.take()
			}
		} else {
			l.digits()
			if l.at(0) == '.' && isDigit(l.at(1)) {
				kind = Float
				l.take()
				l.digits()
			}

			if l.at(0) == 'e' || l.at(0) == 'E' {
				kind = Float
				l.take()
				if l.at(0) == '+' || l.at(0) == '-' {
					l.take()
				}
				l.digits()
			}
		}
		l.add(pos, kind, l.source[start:l.offset])
	case b == '"':
		l.quoted(pos, false, depth)
	case b == '`':
		for l.at(0) != '`' {
			if l.offset == len(l.source) {
				pos.Fail("unterminated raw string")
			}
			l.take()
		}
		l.add(pos, String, l.source[start+1:l.offset])
		l.take()
	case b == '\'':
		for l.at(0) != '\'' {
			if l.at(0) == '\\' {
				l.take()
			}

			if l.offset == len(l.source) || l.at(0) == '\n' {
				pos.Fail("unterminated character")
			}
			l.take()
		}
		l.take()
		v, _, rest, err := strconv.UnquoteChar(l.source[start+1:l.offset-1], '\'')
		if err != nil || rest != "" {
			pos.Fail("expected one character")
		}
		l.add(pos, Integer, strconv.Itoa(int(v)))
	case strings.ContainsRune("@()[]{},:;.?+-*/%=!~^&|<>", rune(b)):
		if l.offset < len(l.source) {
			switch l.source[start : l.offset+1] {
			case "..", ":=", "==", "!=", "<=", ">=", "&&", "||", "+=", "-=", "*=", "/=", "%=", "?.", "<<", ">>", "&=", "|=", "^=":
				l.take()
			case "??":
				l.take()
				if l.at(0) == '=' {
					l.take()
				}
			}
		}
		l.add(pos, Punct, l.source[start:l.offset])
	default:
		pos.Fail("unexpected byte %#x", b)
	}
}

func (l *lexer) digits() {
	for isDigit(l.at(0)) || l.at(0) == '_' {
		l.take()
	}
}

func (l *lexer) quoted(pos Pos, format bool, depth int) {
	if depth > 64 {
		pos.Fail("interpolation nesting limit exceeded")
	}

	if format {
		l.add(pos, FormatStart, "f\"")
	}

	start := l.offset
	segment := pos
	if format {
		segment = l.pos
	}
	for l.offset < len(l.source) && l.at(0) != '\n' {
		current := l.pos
		b := l.take()
		if b == '\\' {
			if l.offset < len(l.source) {
				l.take()
			}
			continue
		}

		if format && (b == '{' || b == '}') && l.at(0) == b {
			l.take()
			continue
		}

		if format && b == '}' {
			current.Fail("use }} for a literal }")
		}

		if b != '"' && !(format && b == '{') {
			continue
		}

		raw := l.source[start : l.offset-1]
		if format {
			raw = strings.ReplaceAll(strings.ReplaceAll(raw, "{{", "{"), "}}", "}")
		}

		text, err := strconv.Unquote("\"" + raw + "\"")
		if err != nil {
			pos.Fail("invalid string escape")
		}

		if !format || text != "" {
			l.add(segment, String, text)
		}

		if b == '"' {
			if format {
				l.add(current, FormatEnd, "\"")
			}

			return
		}
		l.add(current, Punct, "{")
		level := 1
		for level != 0 {
			if l.offset == len(l.source) {
				current.Fail("unclosed interpolation")
			}
			switch l.at(0) {
			case '{':
				level++
			case '}':
				level--
			}
			l.token(depth + 1)
		}
		start = l.offset
		segment = l.pos
	}
	pos.Fail("unterminated string")
}
