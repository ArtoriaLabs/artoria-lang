package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

// Propagate allocation effects over reverse call edges. Recursion needs no
// special case and every function enters the work queue at most once.
func (p *program) checkEffects() {
	functions := make(map[string]*function, len(p.functions))
	required := false
	for _, fn := range p.functions {
		required = required || fn.decl.Attrs.Has("noheap")
		functions[fn.name] = fn
	}
	if !required {
		return
	}

	callers := make(map[*function][]*function)
	allocates := make(map[*function]string)
	var queue []*function
	add := func(fn *function, reason string) {
		if _, ok := allocates[fn]; !ok {
			allocates[fn] = reason
			queue = append(queue, fn)
		}
	}
	for _, fn := range p.functions {
		for _, inst := range fn.code.Code {
			if inst.Op != ir.Call {
				continue
			}

			if callee := functions[inst.Func]; callee != nil {
				callers[callee] = append(callers[callee], fn)
				continue
			}
			switch inst.Func {
			case "atl_error", "atl_error_drop", "atl_matches", "atl_text_drop", "atl_list_drop",
				"atl_text_cmp", "atl_decimal_cmp", "atl_decimal_parse", "atl_decimal_add",
				"atl_decimal_sub", "atl_decimal_mul", "atl_decimal_div", "atl_arg_count", "atl_monotonic_ns",
				"free", "sin", "cos", "tan", "sqrt", "floor", "ceil", "round", "log", "exp", "fabs":
				continue
			default:
				add(fn, inst.Func)
			}
		}
	}
	for i := 0; i < len(queue); i++ {
		fn := queue[i]
		if fn.decl.Attrs.Has("noheap") {
			fn.decl.Fail("@noheap function %s may allocate via %s", fn.decl.Name, allocates[fn])
		}
		for _, caller := range callers[fn] {
			add(caller, fn.decl.Name)
		}
	}
}
