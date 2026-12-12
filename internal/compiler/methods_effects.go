package compiler

import (
	"github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

func (b *builder) effect(name string) {
	if b.fn != nil && b.fn.effect == "" {
		b.fn.effect = name
	}
}

// Each contract walks only its reachable calls. A shared visited set per
// contract handles both recursion and common helpers in linear time.
func (p *program) checkEffects() {
	functions := make(map[string]*function, len(p.functions))
	for _, fn := range p.functions {
		functions[fn.name] = fn
	}
	for _, contract := range []string{"noheap", "pure", "worker"} {
		seen := make(map[*function]bool)
		var work []*function
		for _, root := range p.functions {
			if seen[root] || !(root.decl.Attrs.Has(contract) || contract == "worker" && root.worker) {
				continue
			}
			work = append(work[:0], root)
			for i := 0; i < len(work); i++ {
				fn := work[i]
				if seen[fn] {
					continue
				}
				seen[fn] = true
				if dispatch := p.output.Dispatch[fn.name]; dispatch != nil {
					for _, target := range dispatch.Targets {
						work = append(work, functions[target])
					}
					continue
				}

				if contract == "worker" && fn.effect != "" {
					root.decl.Fail(
						"worker %s uses %s via %s",
						root.decl.Name,
						fn.effect,
						fn.decl.Name,
					)
				}

				if contract == "pure" && fn.code.ExternalInput {
					root.decl.Fail(
						"@pure function %s depends on external state via %s",
						root.decl.Name,
						fn.decl.Name,
					)
				}

				if contract == "pure" && fn.effect != "" {
					root.decl.Fail(
						"@pure function %s uses %s via %s",
						root.decl.Name,
						fn.effect,
						fn.decl.Name,
					)
				}
				for _, inst := range fn.code.Code {
					if inst.Op != ir.Call {
						continue
					}

					if callee := functions[inst.Func]; callee != nil {
						work = append(work, callee)
						continue
					}

					if contract == "noheap" && !allocationFree(inst.Func) {
						root.decl.Fail(
							"@noheap function %s may allocate via %s in %s",
							root.decl.Name,
							inst.Func,
							fn.decl.Name,
						)
					}
				}
			}
		}
	}
}
