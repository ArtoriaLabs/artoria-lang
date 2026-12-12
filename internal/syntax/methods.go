package syntax

import "fmt"

func (p Pos) String() string {
	return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Column)
}

func (d *Diagnostic) Error() string {
	return d.Pos.String() + ": " + d.Message
}

func (p Pos) Fail(format string, args ...any) {
	panic(&Diagnostic{
		p,
		fmt.Sprintf(format, args...),
	})
}

func (a Attrs) Get(name string) *Attr {
	for i := range a {
		if a[i].Name == name {
			return &a[i]
		}
	}
	return nil
}

func (a Attrs) Has(name string) bool {
	return a.Get(name) != nil
}
