package ir

import "slices"

// Optimize deliberately bounds expansion. Each requested inline site gets
// one copy of the original callee, never a recursively expanded body.
func (p *Program) Optimize() {
	originals := make(map[string]*Func, len(p.Funcs))
	inline := make(map[string]Func)
	for _, f := range p.Funcs {
		originals[f.Name] = f
		if f.Inline && len(f.Code) <= 128 {
			inline[f.Name] = *f
		}
	}
	work := []*Func{p.Funcs[0]}
	live := map[string]bool{
		work[0].Name: true,
	}
	for i := 0; i < len(work); i++ {
		f := work[i]
		f.inlineCalls(inline)
		f.simplify()
		for _, ins := range f.Code {
			if ins.Op == Call {
				switch ins.Func {
				case "atl_arg", "atl_arg_count", "atl_read", "atl_write_file", "atl_program_path", "atl_temp_file", "atl_remove", "atl_rename", "atl_run_command":
					p.ExternalInput = true
				}
				if callee := originals[ins.Func]; callee != nil && !live[ins.Func] {
					live[ins.Func] = true
					work = append(work, callee)
				}
			}

			if ins.X.Symbol != "" {
				live[ins.X.Symbol] = true
			}

			if ins.Y.Symbol != "" {
				live[ins.Y.Symbol] = true
			}

			if ins.Dst.Symbol != "" {
				live[ins.Dst.Symbol] = true
			}
			for _, v := range ins.Args {
				if v.Symbol != "" {
					live[v.Symbol] = true
				}
			}
		}
	}
	p.Funcs = p.Funcs[:0]
	for _, f := range work {
		if !f.Cold {
			p.Funcs = append(p.Funcs, f)
		}
	}
	for _, f := range work {
		if f.Cold {
			p.Funcs = append(p.Funcs, f)
		}
	}
	p.Globals = slices.DeleteFunc(p.Globals, func(g Data) bool {
		return !live[g.Name]
	})
}

func (f *Func) inlineCalls(inline map[string]Func) {
	if len(inline) == 0 {
		return
	}

	var expanded []Inst
	start := 0
	budget := 2048
	for i, ins := range f.Code {
		if ins.Op != Call || ins.Func == f.Name {
			continue
		}

		target, ok := inline[ins.Func]
		if !ok || len(target.Code) > budget {
			continue
		}
		budget -= len(target.Code)
		expanded = append(expanded, f.Code[start:i]...)
		start = i + 1
		locals := make([]*Local, len(target.Locals))
		for i, l := range target.Locals {
			locals[i] = f.Local(l.Name, l.Type).Local
		}
		remap := func(v Value) Value {
			if v.Local != nil {
				v.Local = locals[v.Local.ID]
			}

			return v
		}
		for i, param := range target.Params {
			expanded = append(expanded, Inst{
				Op:  Copy,
				Dst: remap(param),
				X:   ins.Args[i],
				Pos: ins.Pos,
			})
		}
		base := Label(f.Labels)
		f.Labels += target.Labels
		for _, body := range target.Code {
			if body.Op == Return {
				if ins.Dst.Valid() {
					expanded = append(expanded, Inst{
						Op:  Copy,
						Dst: ins.Dst,
						X:   remap(body.X),
						Pos: ins.Pos,
					})
				}
				continue
			}
			body.Dst = remap(body.Dst)
			body.X = remap(body.X)
			body.Y = remap(body.Y)
			if body.Target != 0 {
				body.Target += base
			}
			body.Args = slices.Clone(body.Args)
			for i, arg := range body.Args {
				body.Args[i] = remap(arg)
			}
			expanded = append(expanded, body)
		}
	}
	if start > 0 {
		f.Code = append(expanded, f.Code[start:]...)
	}
}

// Redirect jumps past chains of unconditional branches and eliminate
// branches to the very next instruction. No fixed-point search is needed.
func (f *Func) simplify() {
	labels := make([]int, f.Labels+1)
	for i, ins := range f.Code {
		if ins.Op == Mark {
			labels[ins.Target] = i
		}
	}
	for i, ins := range f.Code {
		if ins.Target == 0 || ins.Op == Mark {
			continue
		}
		for range 8 {
			pos := labels[ins.Target] + 1
			if pos >= len(f.Code) || f.Code[pos].Op != Jump {
				break
			}
			ins.Target = f.Code[pos].Target
		}
		f.Code[i].Target = ins.Target
		if ins.Op == Jump && labels[ins.Target] == i+1 {
			f.Code[i].Op = Nop
		}
	}
}
