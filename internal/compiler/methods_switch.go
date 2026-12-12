package compiler

import (
    "maps"

    "github.com/ArtoriaLabs/artoria-lang/internal/ir"
    "github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) switchError(s *syntax.Stmt) bool {
    x:=b.eval(s.Right,nil)
    if x.typ.kind!=result || x.binding==nil {
        s.Fail("switch_err requires a named Result")
    }
    end:=b.label()
    labels:=make([]ir.Label,len(s.Arms))
    var otherwise ir.Label
    for i,arm:=range s.Arms {
        labels[i]=b.label()
        if arm.Targets==nil {
            if otherwise!=0 {
                arm.Fail("duplicate default arm")
            }
            otherwise=labels[i]
        }
        for _,target:=range arm.Targets {
            b.branch(ir.If,b.errorMatch(x,target),labels[i])
        }
    }
    if otherwise==0 {
        s.Fail("switch_err needs a default arm")
    }
    b.jump(otherwise)
    before,outer:=b.state,b.handler
    var after flow
    for i,arm:=range s.Arms {
        b.mark(labels[i])
        b.state=maps.Clone(before)
        b.handler=x.binding
        if arm.Targets!=nil {
            f:=b.state[x.binding]
            f.tag=-1
            b.state[x.binding]=f
        }
        if b.block(arm.Body) {
            b.obligation(x.binding,b.state[x.binding],false)
            after=b.join(after,b.state)
            b.jump(end)
        }
    }
    b.mark(end)
    b.handler=outer
    b.state=after
    return after!=nil
}
