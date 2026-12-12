package syntax

const (
	EOF Kind = iota
	Ident
	Integer
	Float
	String
	Punct
	FormatStart
	FormatEnd
	Newline
)
