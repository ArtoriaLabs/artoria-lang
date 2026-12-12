package syntax

import "unicode/utf8"

// Catch only source diagnostics. Compiler faults must retain their stack traces.
func Catch(err *error) {
	if v := recover(); v != nil {
		if d, ok := v.(*Diagnostic); ok {
			*err = d
		} else {
			panic(v)
		}
	}
}

func Parse(path, source string, symbols map[string]bool) (file *File, err error) {
	tokens, err := Tokenize(path, source, symbols)
	if err != nil {
		return nil, err
	}

	defer Catch(&err)
	p := parser{
		tokens: tokens,
	}
	return p.file(path), nil
}

func Tokenize(path, source string, symbols map[string]bool) (tokens []Token, err error) {
	defer Catch(&err)
	start := Pos{
		path,
		1,
		1,
	}
	if !utf8.ValidString(source) {
		start.Fail("source must be UTF-8")
	}

	l := lexer{
		source:  source,
		pos:     start,
		symbols: symbols,
	}
	l.lex()
	return l.tokens, nil
}

func isLetter(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func namePart(b byte) bool {
	return isLetter(b) || isDigit(b)
}

func ValidName(s string) bool {
	if s == "" || !isLetter(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !namePart(s[i]) {
			return false
		}
	}
	return true
}
