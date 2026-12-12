package compiler

import "github.com/ArtoriaLabs/artoria-lang/internal/ir"

var operators = map[string]ir.Op{
	"+":  ir.Add,
	"-":  ir.Sub,
	"*":  ir.Mul,
	"/":  ir.Div,
	"%":  ir.Mod,
	"&":  ir.And,
	"|":  ir.Or,
	"^":  ir.Xor,
	"<<": ir.Shl,
	">>": ir.Shr,
	"==": ir.Eq,
	"!=": ir.Ne,
	"<":  ir.Lt,
	"<=": ir.Le,
	">":  ir.Gt,
	">=": ir.Ge,
}

var arithmetic = map[string]ir.Op{
	"add": ir.Add,
	"sub": ir.Sub,
	"mul": ir.Mul,
	"div": ir.Div,
	"mod": ir.Mod,
}
