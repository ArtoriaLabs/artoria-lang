package compiler

import "github.com/ArtoriaLabs/artoria-lang/internal/syntax"

func (b *builder) instantiate(sym *symbol, target *syntax.Expr, args []*syntax.Expr) *function {
	d := sym.decl
	if len(d.Params) == 0 && len(target.Types) == 0 {
		return sym.fn
	}

	if fn := b.genericCalls[target]; fn != nil {
		return fn
	}

	var actual []*typ
	if len(target.Types) == 0 {
		actual = b.inferArguments(d, args)
	} else {
		if len(target.Types) != len(d.Params) {
			target.Fail("%s expects %d type arguments", d.Name, len(d.Params))
		}
		for _, ref := range target.Types {
			s := b.resolve(b.file, ref, b.genericTypes())
			if s.mode != plain || s.immutable {
				ref.Fail("generic parameters require plain values")
			}
			actual = append(actual, s.typ)
		}
	}

	key := specialization(d, actual)
	fn := b.instances[key]
	if fn == nil {
		if len(b.instances) >= 4096 {
			target.Fail("generic specialization limit exceeded")
		}

		types := make(map[string]*typ, len(d.Params))
		for i, t := range actual {
			if !t.plainData() {
				target.Fail("generic parameters require plain values, got %s", t.name)
			}
			types[d.Params[i]] = t
		}
		fn = b.signature(sym.file, d, nil, types)
		b.instances[key] = fn
	}

	if b.genericCalls == nil {
		b.genericCalls = make(map[*syntax.Expr]*function)
	}
	b.genericCalls[target] = fn
	return fn
}

// Collect typed evidence first. Literal defaults are weaker so first(1, uint8(2))
// and first(uint8(1), 2) infer the same type. Normal call checking still handles
// conversions, range checks, loans and left-to-right argument evaluation.
func (b *builder) inferArguments(d *syntax.Decl, args []*syntax.Expr) []*typ {
	b.arity(d.Name, args, len(d.Args))
	typed := make(map[string]*typ)
	defaults := make(map[string]*typ)
	for i, arg := range args {
		ref := d.Args[i].Type
		t, literal := b.knownType(arg)
		inferBinding(ref, t, literal, typed, defaults)
	}

	var actual []*typ
	for _, name := range d.Params {
		t := typed[name]
		if t == nil {
			t = defaults[name]
		}

		if t == nil {
			b.pos.Fail("cannot infer %s in %s, specify type arguments", name, d.Name)
		}
		actual = append(actual, t)
	}
	return actual
}

// Only look up existing types. Evaluating an expression here would duplicate
// side effects and take borrows before the call is actually lowered.
func (b *builder) knownType(e *syntax.Expr) (*typ, bool) {
	switch e.Op {
	case "integer":
		return intType, true
	case "float":
		return doubleType, true
	case "unary":
		if e.Text == "!" {
			return boolType, false
		}

		return b.knownType(e.Left)
	case "name":
		if e.Text == "true" || e.Text == "false" {
			return boolType, false
		}

		if local := b.locals[e.Text]; local != nil {
			return local.typ, false
		}

		if b.fn != nil && b.fn.receiver != nil && b.fn.receiver.members[e.Text] != nil {
			return b.fn.receiver.typ, false
		}

		if s := b.file.symbols[e.Text]; s != nil {
			if s.global != nil && s.global.init {
				return s.global.binding.typ, false
			}

			if s.record != nil {
				return b.receiverRecord(s, e).typ, false
			}
		}
	case "literal":
		return b.literalType(e), false
	case ".":
		t, _ := b.knownType(e.Left)
		if t != nil && t.record != nil {
			if f := t.record.findField(e.Text); f != nil {
				return f.typ, false
			}

			if t.record.members[e.Text] != nil {
				return t, false
			}

			if fn := t.record.method(e.Text); fn != nil {
				return fn.result.typ, false
			}
		}

		if e.Text == "len" || e.Text == "capacity" || e.Text == "used" {
			return longType, false
		}
	case "call":
		callee := e.Left
		if callee.Op == "." {
			return b.knownType(callee)
		}

		if callee.Op == "name" {
			if s := b.file.symbols[callee.Text]; s != nil && s.decl.Kind == "func" {
				return b.instantiate(s, callee, e.Args).result.typ, false
			}

			if callee.Text == "len" {
				return longType, false
			}

			return b.primitives[callee.Text], false
		}
	case "propagate":
		t, _ := b.knownType(e.Left)
		if t != nil && t.kind == result {
			return t.elem.typ, false
		}
	case "index":
		t, _ := b.knownType(e.Left)
		if t != nil && t.elem.typ != nil {
			return b.resultType(t.elem), false
		}
	case "==", "!=", "<", "<=", ">", ">=", "&&", "||":
		return boolType, false
	case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>":
		return b.knownType(e.Left)
	}
	return nil, false
}
