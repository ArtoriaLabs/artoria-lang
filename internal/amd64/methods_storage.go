package amd64

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

func (e *emitter) register(v ir.Value) string {
	if v.Local != nil && !v.Indirect {
		return e.frame.places[v.Local.ID].reg
	}

	return ""
}

// r10 and r11 are scratch registers reserved for effective addresses.
func (e *emitter) mem(v ir.Value, scratch string) string {
	if v.Indirect {
		base := v
		base.Indirect = false
		base.Type = ir.Pointer
		base.Offset = 0
		r := e.register(base)
		if r == "" {
			e.loadInt(base, scratch)
			r = scratch
		}

		return memory(r, v.Offset)
	}

	if v.Symbol != "" {
		return memory("rip+"+v.Symbol, v.Offset)
	}

	return memory("rsp", e.frame.places[v.Local.ID].offset+v.Offset)
}

func (e *emitter) loadInt(v ir.Value, dst string) {
	n := v.Type.Size
	if v.IsConst() {
		if v.Bits == 0 {
			r := part(dst, 4)
			e.line("xor %s, %s", r, r)
		} else if v.Bits <= 0xffffffff {
			e.line("mov %s, %d", part(dst, 4), v.Bits)
		} else {
			e.line("mov %s, %d", dst, int64(v.Bits))
		}

		return
	}

	if v.Address {
		e.line("lea %s, %s", dst, e.mem(v, "r10"))
		return
	}

	src := e.register(v)
	if src == "" {
		src = width(n) + e.mem(v, "r10")
	} else {
		src = part(src, n)
	}
	switch {
	case n == 8:
		e.line("mov %s, %s", dst, src)
	case n == 4 && v.Type.Kind == ir.Signed:
		e.line("movsxd %s, %s", dst, src)
	case n == 4:
		e.line("mov %s, %s", part(dst, 4), src)
	case v.Type.Kind == ir.Signed:
		e.line("movsx %s, %s", dst, src)
	default:
		e.line("movzx %s, %s", part(dst, 4), src)
	}
}

func (e *emitter) saveInt(v ir.Value, src string) {
	reg := e.register(v)
	if reg != "" {
		if reg != src {
			e.line("mov %s, %s", reg, src)
		}

		return
	}

	n := v.Type.Size
	e.line("mov %s%s, %s", width(n), e.mem(v, "r11"), part(src, n))
}

func (e *emitter) loadFloat(v ir.Value, dst string) {
	if v.IsConst() {
		if v.Bits == 0 {
			e.line("pxor %s, %s", dst, dst)
		} else if v.Type.Size == 4 {
			e.line("mov r11d, %d", uint32(v.Bits))
			e.line("movd %s, r11d", dst)
		} else {
			e.line("mov r11, %d", int64(v.Bits))
			e.line("movq %s, r11", dst)
		}

		return
	}

	// Register-to-register MOVSS/MOVSD merge the high lanes, creating
	// false dependencies on the old destination in arithmetic loops.
	src := e.register(v)
	if src == "" {
		e.line("mov%s %s, %s", precision(v.Type), dst, e.mem(v, "r10"))
	} else if src != dst {
		e.line("movaps %s, %s", dst, src)
	}
}

func (e *emitter) saveFloat(v ir.Value, src string) {
	dst := e.register(v)
	if dst == "" {
		e.line("mov%s %s, %s", precision(v.Type), e.mem(v, "r11"), src)
	} else if dst != src {
		e.line("movaps %s, %s", dst, src)
	}
}

func (e *emitter) copy(ins ir.Inst) {
	dst, src := ins.Dst, ins.X
	if dst.Type.Kind != ir.Block {
		if ins.Op == ir.Zero {
			src = ir.Imm(dst.Type, 0)
		}

		if dst.Type.Kind == ir.Float {
			reg := e.register(dst)
			if reg == "" {
				reg = "xmm0"
			}
			e.loadFloat(src, reg)
			e.saveFloat(dst, reg)
		} else {
			reg := e.register(dst)
			if reg == "" {
				reg = "rax"
			}
			e.loadInt(src, reg)
			e.saveInt(dst, reg)
		}

		return
	}

	size := dst.Type.Size
	if size > 64 {
		e.line("lea rcx, %s", e.mem(dst, "r11"))
		if ins.Op == ir.Zero {
			e.line("mov edx, %d", size)
			e.line("call atl_zero")
		} else {
			e.line("mov r8d, %d", size)
			e.line("lea rdx, %s", e.mem(src, "r10"))
			e.line("call atl_move")
		}

		return
	}

	if ins.Op == ir.Zero {
		e.line("xor eax, eax")
		if size >= 16 {
			e.line("pxor xmm0, xmm0")
		}
	}
	for _, n := range []int{16, 8, 4, 2, 1} {
		for size >= n {
			reg, inst := "xmm0", "movdqu"
			if n < 16 {
				reg, inst = part("rax", n), "mov"
			}

			if ins.Op == ir.Copy {
				e.line("%s %s, %s%s", inst, reg, width(n), e.mem(src, "r10"))
			}
			e.line("%s %s%s, %s", inst, width(n), e.mem(dst, "r11"), reg)
			size -= n
			dst.Offset += n
			src.Offset += n
		}
	}
}
