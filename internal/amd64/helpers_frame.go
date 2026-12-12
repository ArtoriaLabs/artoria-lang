package amd64

import (
	"cmp"
	"slices"

	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

// Build conservative live intervals. If a value crosses a loop header,
// extend it through the back edge. Address-taken storage is pinned for the
// whole invocation, including indirect uses invisible to the interval scan.
func layout(f *ir.Func) frame {
	result := frame{
		places: make([]location, len(f.Locals)),
	}
	for i := range result.places {
		result.places[i].first = len(f.Code) + 1
	}
	touch := func(v ir.Value, i int) {
		if v.Local == nil {
			return
		}

		loc := &result.places[v.Local.ID]
		loc.first = min(loc.first, i)
		loc.last = max(loc.last, i)
		if v.Address || v.Local.Type.Kind == ir.Block || (!v.Indirect && v.Type != v.Local.Type) {
			loc.stack = true
		}
	}
	for _, param := range f.Params {
		touch(param, 0)
	}
	var loops []loop
	labels := make([]int, f.Labels+1)
	outgoing := 0
	for index, ins := range f.Code {
		i := index + 1
		if ins.Op == ir.Mark {
			labels[ins.Target] = i
		} else if ins.Target != 0 && labels[ins.Target] != 0 {
			loops = append(loops, loop{
				labels[ins.Target],
				i,
			})
		}
		touch(ins.Dst, i)
		touch(ins.X, i)
		touch(ins.Y, i)
		for _, arg := range ins.Args {
			touch(arg, i)
		}
		switch ins.Op {
		case ir.Call:
			outgoing = max(outgoing, 32, 8*len(ins.Args))
		case ir.Copy, ir.Zero:
			if ins.Dst.Type.Size > 64 {
				outgoing = max(outgoing, 32)
			}
		}
	}
	ordered := slices.Clone(f.Locals)
	slices.SortStableFunc(ordered, func(a, b *ir.Local) int {
		return cmp.Compare(result.places[a.ID].first, result.places[b.ID].first)
	})
	stack := outgoing
	ints := make([]int, len(savedRegs))
	floats := make([]int, len(savedXMM))
	for _, local := range ordered {
		loc := &result.places[local.ID]
		if loc.last < loc.first {
			continue
		}
		for _, l := range loops {
			if loc.first <= l.start && loc.last >= l.start {
				loc.last = max(loc.last, l.end)
			}
		}
		regs, until, used := savedRegs, ints, &result.saved
		if local.Type.Kind == ir.Float {
			regs, until, used = savedXMM, floats, &result.vectors
		}

		if !loc.stack {
			for i, end := range until {
				if end <= loc.first {
					loc.reg = regs[i]
					until[i] = loc.last + 1
					if i >= len(*used) {
						*used = regs[:i+1]
					}
					break
				}
			}
		}

		if loc.reg == "" {
			stack = ir.Align(stack, local.Type.Align)
			loc.offset = stack
			stack += local.Type.Size
		}
	}
	if len(result.vectors) > 0 {
		result.vectorBase = ir.Align(stack, 16)
		stack = result.vectorBase + len(result.vectors)*16
	}

	pushes := len(result.saved) * 8
	result.total = ir.Align(stack+pushes+8, 16) - 8
	result.size = result.total - pushes
	return result
}
