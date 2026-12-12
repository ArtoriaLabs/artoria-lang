package syntax

// Left-associative and postfix chains grow the tree without recursing in
// the parser. Bound the resulting tree too, before any recursive visitors.
func (e *Expr) checked() *Expr {
	height := 0
	for _, child := range [...]*Expr{e.Left, e.Right, e.Other} {
		if child != nil {
			height = max(height, child.height)
		}
	}
	for _, child := range e.Args {
		height = max(height, child.height)
	}
	e.height = height + 1
	if e.height > 256 {
		e.Fail("expression nesting limit exceeded")
	}

	return e
}

func (p *parser) expr() *Expr {
	p.enter()
	defer p.leave()
	p.lines()
	left := p.binary(1)
	if p.match("?") {
		if p.match("return") {
			return (&Expr{
				Pos:  left.Pos,
				Op:   "? return",
				Left: left,
			}).checked()
		}

		yes := p.expr()
		p.expect(":")
		return (&Expr{
			Pos:   left.Pos,
			Op:    "?",
			Left:  left,
			Right: yes,
			Other: p.expr(),
		}).checked()
	}

	return left
}

func (p *parser) binary(min int) *Expr {
	left := p.unary()
	for {
		op := p.peek()
		prec := precedence(op.Text)
		if prec < min || op.Kind != Punct && op.Kind != Ident {
			return left
		}
		p.index++
		p.lines()
		if op.Text == "is" || op.Text == "as" {
			// A following ? starts a conditional, not a nullable type.
			name := p.name()
			target := &Type{
				Pos:  name.Pos,
				Name: name.Text,
			}
			if p.at("<") {
				target.Args = p.typeArgs()
			}
			left = &Expr{
				Pos:  op.Pos,
				Op:   op.Text,
				Left: left,
				Type: target,
			}
		} else {
			left = &Expr{
				Pos:   op.Pos,
				Op:    op.Text,
				Left:  left,
				Right: p.binary(prec + 1),
			}
		}
		left.checked()
	}
}

func (p *parser) unary() *Expr {
	p.enter()
	defer p.leave()
	op := p.peek()
	if p.match("!") || p.match("-") || p.match("+") || p.match("~") {
		return (&Expr{
			Pos:  op.Pos,
			Op:   "unary",
			Text: op.Text,
			Left: p.unary(),
		}).checked()
	}

	left := p.primary()
	for {
		if p.at("\n") && (p.tokens[p.index+1].Text == "." || p.tokens[p.index+1].Text == "?.") {
			p.index++
		}

		t := p.peek()
		switch {
		case p.at("("):
			left = &Expr{
				Pos:  left.Pos,
				Op:   "call",
				Left: left,
				Args: p.arguments(),
			}
		case p.match("."), p.match("?."):
			left = &Expr{
				Pos:  t.Pos,
				Op:   t.Text,
				Left: left,
				Text: p.name().Text,
			}
		case p.at("?") && p.propagation():
			p.index++
			left = &Expr{
				Pos:  t.Pos,
				Op:   "propagate",
				Left: left,
			}
		case p.match("["):
			idx := p.expr()
			p.expect("]")
			left = &Expr{
				Pos:   t.Pos,
				Op:    "index",
				Left:  left,
				Right: idx,
			}
		case p.at("<") && (left.Op == "name" || left.Op == ".") && p.genericAhead():
			left.Types = p.typeArgs()
		case p.at("{") && !p.condition && left.Op == "name":
			left = p.composite(&Type{
				Pos:  left.Pos,
				Name: left.Text,
				Args: left.Types,
			})
		default:
			return left
		}
		left.checked()
	}
}

// A postfix '?' ends an operand. A following expression or 'return'
// instead selects the conditional or early-success form.
func (p *parser) propagation() bool {
	next := p.tokens[p.index+1]
	if next.Kind == Newline || next.Kind == EOF || next.Kind == FormatEnd {
		return true
	}

	if next.Kind != Punct {
		return false
	}

	switch next.Text {
	case ")", "]", "}", "{", ",", ";", ":", "?":
		return true
	case "+", "-":
		// Preserve "ok ? -1 : 1". Attach the postfix operator to the operand.
		prev := p.tokens[p.index-1]
		return prev.Line == p.peek().Line && prev.Column+len(prev.Text) == p.peek().Column
	}

	return precedence(next.Text) > 0
}

// A comparison may also start with '<'. Restrict lookahead to adjacent type
// arguments followed by a call, a type member, or a literal.
func (p *parser) genericAhead() bool {
	prev := p.tokens[p.index-1]
	if prev.Line != p.peek().Line || prev.Column+len(prev.Text) != p.peek().Column {
		return false
	}

	depth := 0
	for i := p.index; i < len(p.tokens)-1; i++ {
		t := p.tokens[i]
		switch t.Text {
		case "<":
			depth++
		case ">":
			depth--
		case ">>":
			depth -= 2
		case ",", "@", "[", "]", "?":
		default:
			if t.Kind != Ident && t.Kind != Integer {
				return false
			}
		}
		if depth <= 0 {
			next := p.tokens[i+1].Text
			return depth == 0 && (next == "(" || next == "." || next == "{")
		}
	}
	return false
}

func (p *parser) arguments() []*Expr {
	before := p.condition
	p.condition = false
	p.expect("(")
	p.lines()
	var args []*Expr
	for !p.at(")") {
		args = append(args, p.expr())
		if !p.match(",") {
			break
		}
		p.lines()
	}
	p.lines()
	p.expect(")")
	p.condition = before
	return args
}

func (p *parser) composite(typ *Type) *Expr {
	p.expect("{")
	p.lines()
	e := &Expr{
		Pos:  typ.Pos,
		Op:   "literal",
		Type: typ,
	}
	for !p.at("}") {
		name := ""
		if p.peek().Kind == Ident && p.tokens[p.index+1].Text == ":" {
			name = p.name().Text
			p.index++
		}
		e.Names = append(e.Names, name)
		e.Args = append(e.Args, p.expr())
		if !p.match(",") {
			break
		}
		p.lines()
	}
	p.lines()
	p.expect("}")
	return e.checked()
}

func (p *parser) primary() *Expr {
	t := p.peek()
	if p.match("(") {
		before := p.condition
		p.condition = false
		inner := p.expr()
		p.lines()
		p.expect(")")
		p.condition = before
		return inner
	}

	if p.at("[") {
		return p.composite(p.typ())
	}
	p.index++
	e := &Expr{
		Pos:  t.Pos,
		Text: t.Text,
	}
	switch t.Kind {
	case Ident:
		e.Op = "name"
	case Integer:
		e.Op = "integer"
	case Float:
		e.Op = "float"
	case String:
		e.Op = "string"
	case FormatStart:
		e.Op = "format"
		for p.peek().Kind != FormatEnd {
			if p.peek().Kind == String {
				e.Args = append(e.Args, p.primary())
			} else {
				p.expect("{")
				e.Args = append(e.Args, p.expr())
				p.expect("}")
			}
		}
		p.index++
	default:
		t.Fail("expected expression, got %q", t.Text)
	}
	return e.checked()
}
