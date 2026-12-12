package syntax

import "strconv"

func (p *parser) peek() Token {
	return p.tokens[p.index]
}

func (p *parser) at(s string) bool {
	t := p.peek()
	return t.Text == s && (t.Kind == Punct || t.Kind == Ident || t.Kind == Newline)
}

func (p *parser) more() bool {
	return p.peek().Kind != EOF
}

func (p *parser) match(s string) bool {
	if p.at(s) {
		p.index++
		return true
	}

	return false
}

func (p *parser) expect(s string) {
	if !p.match(s) {
		t := p.peek()
		t.Fail("expected %q, got %q", s, t.Text)
	}
}

func (p *parser) name() Token {
	t := p.peek()
	if t.Kind != Ident {
		t.Fail("expected a name, got %q", t.Text)
	}
	p.index++
	return t
}

func (p *parser) lines() {
	for p.match("\n") {
	}
}

func (p *parser) end() {
	if !p.match(";") && !p.at("\n") && !p.at("}") && !p.at(")") && p.more() {
		t := p.peek()
		t.Fail("expected newline or ';' before %q", t.Text)
	}
	p.lines()
}

func (p *parser) enter() {
	p.nesting++
	if p.nesting > 512 {
		p.peek().Fail("nesting limit exceeded")
	}
}

func (p *parser) leave() {
	p.nesting--
}

func (p *parser) attrs() Attrs {
	var attrs Attrs
	for p.match("@") {
		name := p.name()
		a := Attr{
			Pos:  name.Pos,
			Name: name.Text,
		}
		if p.match("(") {
			for {
				a.Args = append(a.Args, p.name().Text)
				if !p.match(",") {
					break
				}
			}
			p.expect(")")
		}
		attrs = append(attrs, a)
		p.lines()
	}
	return attrs
}

func (p *parser) file(path string) *File {
	f := &File{
		Path: path,
	}
	p.lines()
	for p.at("from") {
		im := Import{
			Pos: p.peek().Pos,
		}
		p.index++
		im.Module = p.name().Text
		for p.match(".") {
			im.Module += "." + p.name().Text
		}
		p.expect("import")
		grouped := p.match("(")
		if grouped {
			p.lines()
		}
		for {
			t := p.name()
			alias := t.Text
			if p.match("as") {
				alias = p.name().Text
			}
			im.Names = append(im.Names, ImportName{
				t.Pos,
				t.Text,
				alias,
			})
			if !p.match(",") {
				break
			}

			if grouped {
				p.lines()
				if p.at(")") {
					break
				}
			}
		}
		if grouped {
			p.lines()
			p.expect(")")
		}
		p.end()
		f.Imports = append(f.Imports, im)
	}
	for p.more() {
		attrs := p.attrs()
		switch {
		case p.at("func"):
			f.Decls = append(f.Decls, p.function(attrs, attrs.Has("extern")))
		case p.at("class"), p.at("struct"), p.at("interface"):
			f.Decls = append(f.Decls, p.record(attrs))
		case p.match("enum"):
			f.Decls = append(f.Decls, p.enumeration(attrs))
		case p.at("var"), p.at("const"):
			keyword := p.name()
			for _, v := range p.fields(attrs) {
				f.Decls = append(f.Decls, &Decl{
					Pos:   v.Pos,
					Attrs: v.Attrs,
					Name:  v.Name,
					Kind:  keyword.Text,
					Type:  v.Type,
					Init:  v.Init,
				})
			}
		default:
			t := p.peek()
			t.Fail("expected declaration, got %q", t.Text)
		}
		p.end()
	}
	return f
}

func (p *parser) enumeration(attrs Attrs) *Decl {
	name := p.name()
	d := &Decl{
		Pos:   name.Pos,
		Kind:  "enum",
		Name:  name.Text,
		Attrs: attrs,
	}
	if p.match(":") {
		d.Type = p.typ()
	}
	p.lines()
	p.expect("{")
	p.lines()
	for !p.at("}") {
		if p.at("func") || p.at("@") || p.at("static") {
			a := p.memberAttrs()
			d.Methods = append(d.Methods, p.function(a, false))
			p.end()
			continue
		}

		t := p.name()
		item := Field{
			Pos:  t.Pos,
			Name: t.Text,
		}
		if p.match("=") {
			item.Init = p.expr()
		}
		d.Fields = append(d.Fields, item)
		if !p.match(",") {
			p.end()
		}
		p.lines()
	}
	p.expect("}")
	if len(d.Fields) == 0 {
		name.Fail("enum must declare at least one member")
	}

	return d
}

func (p *parser) typeClose() {
	if p.at(">>") || p.at(">=") {
		t := &p.tokens[p.index]
		t.Text = t.Text[1:]
		t.Column++
		return
	}
	p.expect(">")
}

func (p *parser) typeArgs() []*Type {
	p.expect("<")
	var args []*Type
	for {
		p.lines()
		args = append(args, p.typ())
		if !p.match(",") {
			break
		}
	}
	p.typeClose()
	return args
}

func (p *parser) typ() *Type {
	p.enter()
	defer p.leave()
	t := &Type{
		Pos:   p.peek().Pos,
		Attrs: p.attrs(),
	}
	if p.match("[") {
		t.Name = "[]"
		if !p.at("]") {
			tok := p.peek()
			n, err := strconv.ParseUint(tok.Text, 10, 31)
			if tok.Kind != Integer || err != nil {
				tok.Fail("expected array length")
			}
			p.index++
			t.Length = int(n)
			t.Name = "array"
		}
		p.expect("]")
		t.Args = []*Type{
			p.typ(),
		}
	} else {
		t.Name = p.name().Text
		if p.at("<") {
			t.Args = p.typeArgs()
		}
	}
	t.Nullable = p.match("?")
	return t
}

func (p *parser) names() []Token {
	names := []Token{
		p.name(),
	}
	for p.match(",") {
		names = append(names, p.name())
	}
	return names
}

func (p *parser) typeParams() []string {
	var params []string
	if p.match("<") {
		for _, name := range p.names() {
			params = append(params, name.Text)
		}
		p.typeClose()
	}

	return params
}

func (p *parser) fields(attrs Attrs) []Field {
	grouped := p.match("(")
	var fields []Field
	for {
		p.lines()
		a := append(attrs[:len(attrs):len(attrs)], p.attrs()...)
		names := p.names()
		var typ *Type
		if !p.at("=") {
			typ = p.typ()
		}

		var init *Expr
		if p.match("=") {
			if len(names) != 1 {
				names[0].Fail("use a separate initializer for each name")
			}
			init = p.expr()
		}
		for _, t := range names {
			fields = append(fields, Field{
				t.Pos,
				a,
				t.Text,
				typ,
				init,
			})
		}
		if !grouped {
			break
		}
		p.end()
		if p.match(")") {
			break
		}
	}
	return fields
}

func (p *parser) function(attrs Attrs, signature bool) *Decl {
	p.expect("func")
	name := p.name()
	f := &Decl{
		Pos:    name.Pos,
		Kind:   "func",
		Name:   name.Text,
		Attrs:  attrs,
		Params: p.typeParams(),
	}
	p.expect("(")
	p.lines()
	for !p.at(")") {
		a := p.attrs()
		names := p.names()
		typ := p.typ()
		for _, n := range names {
			f.Args = append(f.Args, Field{
				Pos:   n.Pos,
				Attrs: a,
				Name:  n.Text,
				Type:  typ,
			})
		}
		if !p.match(",") {
			break
		}
		p.lines()
	}
	p.lines()
	p.expect(")")
	if p.peek().Kind == Ident || p.at("@") || p.at("[") {
		f.Type = p.typ()
	}

	if !signature {
		f.Body, _ = p.block()
	}

	return f
}

func (p *parser) memberAttrs() Attrs {
	a := p.attrs()
	if p.at("static") {
		a = append(a, Attr{
			Pos:  p.peek().Pos,
			Name: "static",
		})
		p.index++
	}

	return a
}

func (p *parser) record(attrs Attrs) *Decl {
	kind := p.name()
	name := p.name()
	d := &Decl{
		Pos:    name.Pos,
		Kind:   kind.Text,
		Name:   name.Text,
		Attrs:  attrs,
		Params: p.typeParams(),
	}
	if p.match(":") {
		for {
			d.Bases = append(d.Bases, p.typ())
			if !p.match(",") {
				break
			}
		}
	}
	p.lines()
	p.expect("{")
	p.lines()
	for !p.match("}") {
		a := p.memberAttrs()
		if p.at("func") {
			d.Methods = append(d.Methods, p.function(a, d.Kind == "interface"))
		} else {
			p.expect("var")
			d.Fields = append(d.Fields, p.fields(a)...)
		}
		p.end()
	}
	return d
}
