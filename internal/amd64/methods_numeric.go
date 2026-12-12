package amd64

import "github.com/ArtoriaLabs/artoria-lang/internal/ir"

func (e *emitter) integer(ins ir.Inst) {
	signed := ins.X.Type.Kind == ir.Signed
	n := ins.X.Type.Size
	e.loadInt(ins.X, "rax")
	if ins.Y.Valid() {
		e.loadInt(ins.Y, "rcx")
	}
	switch ins.Op {
	case ir.Add, ir.Sub, ir.And, ir.Or, ir.Xor:
		op := []string{"add", "sub", "", "", "", "and", "or", "xor"}[ins.Op-ir.Add]
		if ins.Target == 0 {
			n = 8
		}
		e.line("%s %s, %s", op, part("rax", n), part("rcx", n))
	case ir.Mul:
		if ins.Target == 0 {
			e.line("imul rax, rcx")
		} else if !signed {
			e.line("mul %s", part("rcx", n))
		} else if n == 1 {
			e.line("imul cl")
		} else {
			e.line("imul %s, %s", part("rax", n), part("rcx", n))
		}
	case ir.Div, ir.Mod:
		if signed {
			e.line("cqo")
			e.line("idiv rcx")
		} else {
			e.line("xor edx, edx")
			e.line("div rcx")
		}

		if ins.Op == ir.Mod {
			e.line("mov rax, rdx")
		}
	case ir.Shl:
		e.line("shl rax, cl")
	case ir.Shr:
		if signed {
			e.line("sar rax, cl")
		} else {
			e.line("shr rax, cl")
		}
	case ir.Neg:
		e.line("neg rax")
	case ir.Not:
		e.line("not rax")
	case ir.Eq, ir.Ne, ir.Lt, ir.Le, ir.Gt, ir.Ge:
		cond := []string{"e", "ne", "b", "be", "a", "ae"}
		if signed {
			cond = []string{"e", "ne", "l", "le", "g", "ge"}
		}
		e.line("cmp rax, rcx")
		e.line("set%s al", cond[ins.Op-ir.Eq])
	default:
		panic("invalid integer opcode")
	}
	if ins.Target != 0 {
		if signed || ins.Op == ir.Mul {
			e.line("jo %s", e.label(ins.Target))
		} else {
			e.line("jc %s", e.label(ins.Target))
		}
	}
	e.saveInt(ins.Dst, "rax")
}

func (e *emitter) floating(ins ir.Inst) {
	suffix := precision(ins.X.Type)
	e.loadFloat(ins.X, "xmm0")
	if ins.Y.Valid() {
		e.loadFloat(ins.Y, "xmm1")
	}
	switch ins.Op {
	case ir.Add, ir.Sub, ir.Mul, ir.Div:
		op := []string{"add", "sub", "mul", "div"}[ins.Op-ir.Add]
		e.line("%s%s xmm0, xmm1", op, suffix)
	case ir.Neg:
		e.loadFloat(ir.Imm(ins.X.Type, uint64(1)<<(ins.X.Type.Size*8-1)), "xmm1")
		e.line("xorps xmm0, xmm1")
	case ir.Eq, ir.Ne, ir.Lt, ir.Le, ir.Gt, ir.Ge:
		// ucomi sets ZF, PF and CF together on unordered inputs.
		if ins.Op == ir.Lt || ins.Op == ir.Le {
			e.line("ucomi%s xmm1, xmm0", suffix)
		} else {
			e.line("ucomi%s xmm0, xmm1", suffix)
		}
		e.line("set%s al", []string{"e", "ne", "a", "ae", "a", "ae"}[ins.Op-ir.Eq])
		if ins.Op == ir.Eq {
			e.line("setnp cl")
			e.line("and al, cl")
		} else if ins.Op == ir.Ne {
			e.line("setp cl")
			e.line("or al, cl")
		}
		e.saveInt(ins.Dst, "rax")
		return
	default:
		panic("invalid floating-point opcode")
	}
	e.saveFloat(ins.Dst, "xmm0")
}

func (e *emitter) convert(ins ir.Inst) {
	from, to := ins.X.Type, ins.Dst.Type
	if from.Kind == ir.Float {
		e.loadFloat(ins.X, "xmm0")
		if to.Kind == ir.Float {
			if from.Size != to.Size {
				e.line("cvt%s2%s xmm0, xmm0", precision(from), precision(to))
			}
			e.saveFloat(ins.Dst, "xmm0")
			return
		}
		e.line("cvtt%s2si rax, xmm0", precision(from))
		e.saveInt(ins.Dst, "rax")
		return
	}
	e.loadInt(ins.X, "rax")
	if to.Kind == ir.Float {
		s := precision(to)
		if from == ir.Word {
			// Convert high unsigned values using a sticky low bit before doubling.
			e.line("test rax, rax")
			e.line("jns 1f")
			e.line("mov rcx, rax")
			e.line("and ecx, 1")
			e.line("shr rax, 1")
			e.line("or rax, rcx")
			e.line("cvtsi2%s xmm0, rax", s)
			e.line("add%s xmm0, xmm0", s)
			e.line("jmp 2f")
			e.line("1:")
			e.line("cvtsi2%s xmm0, rax", s)
			e.line("2:")
		} else {
			e.line("cvtsi2%s xmm0, rax", s)
		}
		e.saveFloat(ins.Dst, "xmm0")
		return
	}
	e.saveInt(ins.Dst, "rax")
}

func (e *emitter) bitcast(ins ir.Inst) {
	op, reg := "movq", "rax"
	if ins.X.Type.Size == 4 {
		op, reg = "movd", "eax"
	}

	if ins.X.Type.Kind == ir.Float {
		e.loadFloat(ins.X, "xmm0")
		e.line("%s %s, xmm0", op, reg)
		e.saveInt(ins.Dst, "rax")
		return
	}

	e.loadInt(ins.X, "rax")
	e.line("%s xmm0, %s", op, reg)
	e.saveFloat(ins.Dst, "xmm0")
}

func (e *emitter) unaryFloat(ins ir.Inst) {
	e.loadFloat(ins.X, "xmm0")
	if ins.Op == ir.Sqrt {
		e.line("sqrt%s xmm0, xmm0", precision(ins.X.Type))
	} else {
		e.line("pcmpeqd xmm1, xmm1")
		if ins.X.Type.Size == 4 {
			e.line("psrld xmm1, 1")
		} else {
			e.line("psrlq xmm1, 1")
		}
		e.line("andps xmm0, xmm1")
	}
	e.saveFloat(ins.Dst, "xmm0")
}
