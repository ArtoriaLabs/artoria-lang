package syntax

// Pos is one-based. Columns count UTF-8 bytes, matching the source offsets used by tools.
type Pos struct {
	File         string
	Line, Column int
}

type Diagnostic struct {
	Pos
	Message string
}

type Token struct {
	Pos
	Kind Kind
	Text string
}

type Kind uint8

type File struct {
	Path    string
	Imports []Import
	Decls   []*Decl
}

type Import struct {
	Pos
	Module string
	Names  []ImportName
}

type ImportName struct {
	Pos
	Name, Alias string
}

type Attr struct {
	Pos
	Name string
	Args []string
}

type Attrs []Attr

type Type struct {
	Pos
	Attrs    Attrs
	Name     string
	Args     []*Type
	Length   int
	Nullable bool
}

type Field struct {
	Pos
	Attrs Attrs
	Name  string
	Type  *Type
	Init  *Expr
}

type Decl struct {
	Pos
	Attrs      Attrs
	Kind, Name string
	Params     []string
	Bases      []*Type
	Fields     []Field
	Methods    []*Decl
	Args       []Field
	Type       *Type
	Init       *Expr
	Body       []*Stmt
}

type Stmt struct {
	Pos
	Attrs       Attrs
	Op          string
	Name, Index string
	Type        *Type
	Left, Right *Expr
	Body, Else  []*Stmt
	Arms        []Arm
	End         Pos
}

type Arm struct {
	Pos
	Targets []*Expr
	Body    []*Stmt
}

// Op is an operator spelling or the name of a grammar production.
// Calls use Left for the callee. Member names and literal contents live in Text.
type Expr struct {
	Pos
	Op, Text           string
	Left, Right, Other *Expr
	Args               []*Expr
	Types              []*Type
	Names              []string
	Type               *Type
	height             int
}

type lexer struct {
	source     string
	pos        Pos
	offset     int
	tokens     []Token
	symbols    map[string]bool
	directives []Pos
	disabled   int
}

type parser struct {
	tokens    []Token
	index     int
	nesting   int
	condition bool
}
