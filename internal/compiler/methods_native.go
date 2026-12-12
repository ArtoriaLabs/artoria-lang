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
	case "hash":
		if name == "sha256" {
			b.arity(name, args, 1)
			source := b.eval(args[0], stringType)
			b.require(source, stringType)
			return b.runtimeResult(spec{
				typ:  stringType,
				mode: owned,
			}, "atl_sha256", b.address(source.loc))
		}
	case "os":
		b.code.ExternalInput = true
		switch name {
		case "monotonic_ns":
			b.arity(name, args, 0)
			return makeValue(longType, b.call("atl_monotonic_ns", longType.layout))
		case "arg_count":
			b.arity(name, args, 0)
			return makeValue(intType, b.call("atl_arg_count", ir.I32))
		case "program_path", "temp_file":
			b.arity(name, args, 0)
			return b.runtimeResult(spec{
				typ:  stringType,
				mode: owned,
			}, "atl_"+name)
		case "remove", "run_command", "mkdir", "is_file":
			b.arity(name, args, 1)
			arg := b.eval(args[0], stringType)
			b.require(arg, stringType)
			payload := voidType
			if name == "run_command" {
				payload = intType
			} else if name == "is_file" {
				payload = boolType
			}

			return b.runtimeResult(valueSpec(payload), "atl_"+name, b.address(arg.loc))
		case "arg":
			b.arity(name, args, 1)
			return b.runtimeResult(spec{
				typ:  stringType,
				mode: borrow,
			}, "atl_arg", b.indexArg(args[0]))
		case "read_text", "absolute", "list_files", "env", "temp_file_in":
			b.arity(name, args, 1)
			path := b.eval(args[0], stringType)
			b.require(path, stringType)
			s := spec{
				typ:  stringType,
				mode: owned,
			}
			if name == "read_text" {
				name = "read"
			} else if name == "list_files" {
				s = valueSpec(b.composite(list, s, 0))
			}

			return b.runtimeResult(s, "atl_"+name, b.address(path.loc))
		case "write_text", "rename":
			b.arity(name, args, 2)
			path := b.eval(args[0], stringType)
			b.require(path, stringType)
			defer b.protect(path)()
			text := b.eval(args[1], stringType)
			b.require(text, stringType)
			if name == "rename" {
				return b.runtimeResult(
					valueSpec(voidType),
					"atl_rename",
					b.address(path.loc),
					b.address(text.loc),
				)
			}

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
