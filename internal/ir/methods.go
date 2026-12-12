package ir

import "strconv"

func (v Value) IsConst() bool {
	return v.Type.Kind != Invalid && v.Local == nil && v.Symbol == ""
}

func (v Value) Valid() bool {
	return v.Type.Kind != Invalid
}

func (v Value) At(offset int, t Type) Value {
	v.Type = t
	v.Offset += offset
	return v
}

func (v Value) Addr() Value {
	if v.Indirect || v.Address || v.IsConst() {
		panic("address requires direct storage")
	}
	v.Address = true
	v.Type = Pointer
	return v
}

func (v Value) Deref(t Type) Value {
	if v.Address {
		v.Address = false
	} else {
		if v.Indirect || v.Offset != 0 || v.Type != Pointer {
			panic("dereference requires a pointer slot")
		}
		v.Indirect = true
	}
	v.Type = t
	return v
}

func (f *Func) Local(name string, t Type) Value {
	l := &Local{
		ID:   len(f.Locals),
		Name: name,
		Type: t,
	}
	f.Locals = append(f.Locals, l)
	return Value{
		Type:  t,
		Local: l,
	}
}

func (f *Func) Param(name string, t Type) Value {
	v := f.Local(name, t)
	f.Params = append(f.Params, v)
	return v
}

func (f *Func) Label() Label {
	f.Labels++
	return Label(f.Labels)
}

func (p *Program) String(s string) Value {
	if p.Strings == nil {
		p.Strings = make(map[string]Value)
	}

	if value, ok := p.Strings[s]; ok {
		return value
	}

	name := ".Latl_str" + strconv.Itoa(len(p.Strings))
	p.Globals = append(p.Globals, Data{
		Name:  name,
		Bytes: s,
		Type:  Text,
		Text:  true,
	})
	v := Global(name, Text)
	p.Strings[s] = v
	return v
}
