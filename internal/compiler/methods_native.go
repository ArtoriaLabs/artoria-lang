package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) nativeCall(module, name string, args []*syntax.Expr) value {
	switch module {
	case "math":
		switch name {
		case "sin", "cos", "tan", "sqrt", "floor", "ceil", "round", "log", "exp", "abs":
			b.arity(name, args, 1)
			v := b.eval(args[0], doubleType)
			b.require(v, doubleType)
			if name == "abs" {
				name = "fabs"
			}

			return makeValue(doubleType, b.call(name, doubleType.layout, v.loc))
		}
	case "os":
		b.output.ExternalInput = true
		switch name {
		case "arg_count":
			b.arity(name, args, 0)
			return makeValue(intType, b.call("atl_arg_count", ir.I32))
		case "arg":
			b.arity(name, args, 1)
			return b.runtimeResult(spec{
				typ:  stringType,
				mode: borrow,
			}, "atl_arg", b.indexArg(args[0]))
		case "read_text":
			b.arity(name, args, 1)
			path := b.eval(args[0], stringType)
			b.require(path, stringType)
			return b.runtimeResult(spec{
				typ:  stringType,
				mode: owned,
			}, "atl_read", b.address(path.loc))
		case "write_text":
			b.arity(name, args, 2)
			path := b.eval(args[0], stringType)
			b.require(path, stringType)
			text := b.eval(args[1], stringType)
			b.require(text, stringType)
			return b.runtimeResult(
				valueSpec(voidType),
				"atl_write_file",
				b.address(path.loc),
				b.address(text.loc),
			)
		}
	}
	b.pos.Fail("unknown function %s.%s", module, name)
	return noValue()
}
