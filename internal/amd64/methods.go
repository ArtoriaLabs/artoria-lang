package amd64

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (e *emitter) line(format string, args ...any) {
	e.WriteByte('\t')
	if len(args) > 0 {
		fmt.Fprintf(&e.Builder, format, args...)
	} else {
		e.WriteString(format)
	}
	e.WriteByte('\n')
}

func (e *emitter) label(n ir.Label) string {
	return ".L" + strconv.Itoa(e.number) + "_" + strconv.Itoa(int(n))
}

func (e *emitter) global(g ir.Data) {
	if !g.Text && g.Bytes == "" && g.References == nil {
		e.line(".lcomm %s, %d, %d", g.Name, g.Type.Size, g.Type.Align)
		return
	}

	if g.Text || g.ReadOnly {
		e.line(".section .rdata,\"dr\"")
	} else {
		e.line(".data")
	}
	e.line(".balign %d", g.Type.Align)
	e.line("%s:", g.Name)
	if g.References != nil {
		e.line(".quad %d", g.Header)
		for _, symbol := range g.References {
			if symbol == "" {
				symbol = "0"
			}
			e.line(".quad %s", symbol)
		}
		return
	}

	if g.Text {
		e.line(".quad %s+16, %d", g.Name, len(g.Bytes))
	}
	for i := 0; i < len(g.Bytes); i++ {
		if i%32 == 0 {
			e.WriteString("\t.byte ")
		} else {
			e.WriteByte(',')
		}
		e.WriteString(strconv.Itoa(int(g.Bytes[i])))
		if i%32 == 31 || i == len(g.Bytes)-1 {
			e.WriteByte('\n')
		}
	}
	if g.Text {
		e.line(".byte 0")
	}
}

func (e *emitter) position(p syntax.Pos) {
	if e.program.Release || p.Line == 0 {
		return
	}

	id, ok := e.files[p.File]
	if !ok {
		id = len(e.files) + 1
		e.files[p.File] = id
		e.line(".file %d %q", id, strings.ReplaceAll(p.File, "\\", "/"))
	}
	e.line(".loc %d %d %d", id, p.Line, p.Column)
}

func (e *emitter) function(f *ir.Func) {
	fr := layout(f)
	e.frame = fr
	e.WriteByte('\n')
	e.line(".p2align 4")
	e.line(".globl %s", f.Name)
	e.line(".def %s; .scl 2; .type 32; .endef", f.Name)
	e.line(".seh_proc %s", f.Name)
	e.line("%s:", f.Name)
	for _, reg := range fr.saved {
		e.line("push %s", reg)
		e.line(".seh_pushreg %s", reg)
	}
	if fr.size > 0 {
		if fr.size >= 4096 {
			e.line("mov eax, %d", fr.size)
			e.line("call atl_probe_stack")
			e.line("sub rsp, rax")
		} else {
			e.line("sub rsp, %d", fr.size)
		}
		e.line(".seh_stackalloc %d", fr.size)
	}
	for i, reg := range fr.vectors {
		offset := fr.vectorBase + 16*i
		e.line("movaps %s, %s", memory("rsp", offset), reg)
		e.line(".seh_savexmm %s, %d", reg, offset)
	}
	e.line(".seh_endprologue")
	e.position(f.Pos)
	for i, v := range f.Params {
		if v.Type.Kind == ir.Float {
			src := xmm(i)
			if i >= 4 {
				src = "xmm4"
				e.line("mov%s %s, %s", precision(v.Type), src, memory("rsp", fr.total+8+i*8))
			}
			e.saveFloat(v, src)
		} else {
			src := "rax"
			if i < 4 {
				src = argRegs[i]
			} else {
				e.line("mov rax, %s", memory("rsp", fr.total+8+i*8))
			}
			e.saveInt(v, src)
		}
	}
	last := f.Pos
	for _, ins := range f.Code {
		if ins.Pos.Line != 0 && ins.Pos != last {
			e.position(ins.Pos)
			last = ins.Pos
		}
		e.instruction(ins)
	}
	e.line("%s:", e.label(0))
	for i, reg := range fr.vectors {
		e.line("movaps %s, %s", reg, memory("rsp", fr.vectorBase+16*i))
	}
	if fr.size > 0 {
		e.line("add rsp, %d", fr.size)
	}
	for i := len(fr.saved) - 1; i >= 0; i-- {
		e.line("pop %s", fr.saved[i])
	}
	e.line("ret")
	e.line(".seh_endproc")
}

func (e *emitter) instruction(ins ir.Inst) {
	switch ins.Op {
	case ir.Nop:
	case ir.Mark:
		e.line("%s:", e.label(ins.Target))
	case ir.Jump:
		e.line("jmp %s", e.label(ins.Target))
	case ir.If, ir.Unless:
		e.loadInt(ins.X, "rax")
		e.line("test rax, rax")
		if ins.Op == ir.If {
			e.line("jne %s", e.label(ins.Target))
		} else {
			e.line("je %s", e.label(ins.Target))
		}
	case ir.Call:
		e.call(ins)
	case ir.Return:
		if ins.X.Type.Kind == ir.Float {
			e.loadFloat(ins.X, "xmm0")
		} else if ins.X.Valid() {
			e.loadInt(ins.X, "rax")
		}
		e.line("jmp %s", e.label(0))
	case ir.Zero, ir.Copy:
		e.copy(ins)
	case ir.Convert:
		e.convert(ins)
	case ir.Bitcast:
		e.bitcast(ins)
	case ir.Abs, ir.Sqrt:
		e.unaryFloat(ins)
	default:
		if ins.X.Type.Kind == ir.Float {
			e.floating(ins)
		} else {
			e.integer(ins)
		}
	}
}

func (e *emitter) call(ins ir.Inst) {
	// Write stack arguments before filling the four volatile argument registers.
	for i := len(ins.Args) - 1; i >= 0; i-- {
		arg := ins.Args[i]
		if arg.Type.Kind == ir.Float {
			if i < 4 {
				e.loadFloat(arg, xmm(i))
			} else {
				e.loadFloat(arg, "xmm4")
				e.line("mov%s %s, xmm4", precision(arg.Type), memory("rsp", 8*i))
			}
		} else if i < 4 {
			e.loadInt(arg, argRegs[i])
		} else {
			e.loadInt(arg, "rax")
			e.line("mov %s, rax", memory("rsp", 8*i))
		}
	}
	if ins.X.Valid() {
		// The worker's only argument follows its hidden Result pointer.
		// Floating-point parameters use XMM1 in this position.
		e.loadInt(ins.X, "r11")
		e.line("movq xmm1, rdx")
		e.line("call r11")
	} else if slot := e.program.Dispatch[ins.Func]; slot != nil {
		reg := argRegs[slot.Receiver]
		e.line("mov r11, [%s+8]", reg)
		e.line("mov %s, [%s]", reg, reg)
		e.line("call QWORD PTR [r11+%d]", slot.Offset)
	} else if e.program.Imports[ins.Func] != "" {
		e.line("call [rip+__imp_%s]", ins.Func)
	} else {
		e.line("call %s", ins.Func)
	}

	if ins.Dst.Type.Kind == ir.Float {
		e.saveFloat(ins.Dst, "xmm0")
	} else if ins.Dst.Valid() {
		e.saveInt(ins.Dst, "rax")
	}
}
