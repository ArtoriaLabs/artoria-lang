package syntax

func (p *parser) block() ([]*Stmt, Pos) {
	p.enter()
	defer p.leave()
	p.lines()
	p.expect("{")
	p.lines()
	var body []*Stmt
	for !p.at("}") {
		body = p.statement(body)
		p.end()
	}
	end := p.peek().Pos
	p.index++
	return body, end
}

func (p *parser) statement(body []*Stmt) []*Stmt {
	attrs := p.attrs()
	if !p.at("var") && !p.at("const") {
		return append(body, p.stmt(attrs))
	}

	keyword := p.name()
	for _, v := range p.fields(attrs) {
		body = append(body, &Stmt{
			Pos:   v.Pos,
			Attrs: v.Attrs,
			Name:  v.Name,
			Op:    keyword.Text,
			Type:  v.Type,
			Right: v.Init,
		})
	}

	return body
}

func (p *parser) stmt(a Attrs) *Stmt {
	p.enter()
	defer p.leave()
	tok := p.peek()
	s := &Stmt{
		Pos:   tok.Pos,
		Attrs: a,
		Op:    tok.Text,
	}
	switch {
	case p.match("if"):
		s.Right = p.cond()
		s.Body, s.End = p.block()
		saved := p.index
		p.lines()
		if p.match("else") {
			if p.at("if") {
				s.Else = []*Stmt{
					p.stmt(nil),
				}
			} else {
				s.Else, s.End = p.block()
			}
		} else {
			p.index = saved
		}
	case p.match("while"), p.match("for"):
		if s.Op == "for" && !p.at("{") {
			s.Attrs = append(s.Attrs, p.attrs()...)
			if p.peek().Kind == Ident &&
				(p.tokens[p.index+1].Text == "in" || p.tokens[p.index+1].Text == ",") {
				s.Name = p.name().Text
				if p.match(",") {
					s.Index = s.Name
					s.Name = p.name().Text
				}
				p.expect("in")
			}
		}

		if !p.at("{") {
			s.Right = p.cond()
		}
		s.Body, s.End = p.block()
	case p.match("switch_err"), p.match("switch"):
		s.Right = p.cond()
		p.lines()
		p.expect("{")
		p.lines()
		for !p.match("}") {
			arm := Arm{
				Pos: p.peek().Pos,
			}
			if p.match("case") {
				for {
					arm.Targets = append(arm.Targets, p.expr())
					if !p.match(",") {
						break
					}
				}
			} else {
				p.expect("default")
			}
			p.expect(":")
			p.lines()
			for !p.at("case") && !p.at("default") && !p.at("}") {
				arm.Body = p.statement(arm.Body)
				p.end()
			}
			s.Arms = append(s.Arms, arm)
		}
	case p.match("return"):
		if !p.at(";") && !p.at("\n") && !p.at("}") {
			s.Right = p.expr()
		}
	case p.match("return_err"), p.match("defer"):
		s.Right = p.expr()
	case p.match("break"), p.match("continue"):
	case tok.Kind == Ident && p.tokens[p.index+1].Text == ":=":
		s.Op = "var"
		s.Name = p.name().Text
		p.expect(":=")
		s.Right = p.expr()
	case p.at("{"):
		s.Op = "block"
		s.Body, s.End = p.block()
	default:
		s.Op = "expr"
		s.Left = p.expr()
		t := p.peek()
		switch t.Text {
		case "=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "??=":
			if t.Kind == Punct {
				p.index++
				s.Op = t.Text
				s.Right = p.expr()
			}
		}
	}
	return s
}

func (p *parser) cond() *Expr {
	p.condition = true
	e := p.expr()
	p.condition = false
	return e
}
