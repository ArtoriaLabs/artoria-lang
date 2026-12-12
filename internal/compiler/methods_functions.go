package compiler

import (
    "fmt"

    "github.com/ArtoriaLabs/artoria-lang/internal/ir"
    "github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (p *program) entry() {
    code:=&ir.Func{Name:"main"}
    b:=&builder{program:p,code:code,file:p.files[0],locals:make(map[string]*binding),state:make(flow)}
    p.output.Funcs=append(p.output.Funcs,code)
    argc:=code.Param("argc",ir.I32)
    argv:=code.Param("argv",ir.Pointer)
    b.invoke("atl_start",argc,argv)
    for _,g:=range p.globals {
        b.initGlobal(g)
    }
    status:=b.temp(ir.I32)
    b.zero(status)
    start:=syntax.Pos{File:p.files[0].source.Path,Line:1,Column:1}
    if p.options.Test {
        if len(p.tests)==0 {
            start.Fail("no @test functions found")
        }
        for _,fn:=range p.tests {
            b.pos=fn.decl.Pos
            b.invoke("atl_test",b.message(fn.decl.Name))
            got:=b.callATL(fn,nil)
            if got.typ.kind==result {
                b.report(status,got)
            }
        }
    } else if !p.options.Library {
        fn:=p.main
        if fn==nil {
            start.Fail("entry file needs func main()")
        }
        b.pos=fn.decl.Pos
        t:=fn.result.typ
        if len(fn.params)!=0 || t!=voidType && t!=intType && t!=p.resultType(spec{typ:voidType}) && t!=p.resultType(spec{typ:intType}) {
            b.pos.Fail("main takes no parameters and returns nothing, int32, Result or Result<int32>")
        }
        v:=b.callATL(fn,nil)
        if t==intType {
            b.copy(status,v.loc)
        } else if t.kind==result {
            b.report(status,v)
        }
    }
    b.emit(ir.Inst{Op:ir.Return,X:status})
}

func (b *builder) report(status ir.Value,v value) {
    success,end:=b.label(),b.label()
    b.branch(ir.Unless,v.typ.flag(v.loc),success)
    b.invoke("atl_report",b.address(v.loc))
    b.copy(status,ir.Imm(ir.I32,1))
    b.jump(end)
    b.mark(success)
    if v.typ.elem.typ==intType {
        b.copy(status,v.typ.payload(v.loc))
    }
    b.mark(end)
}

func (b *builder) initGlobal(g *global) {
    d:=g.decl
    b.file=g.file
    b.pos=d.Pos
    s:=b.resolve(b.file,d.Type,nil)
    var v value
    if d.Init!=nil {
        v=b.eval(d.Init,s.typ)
        if d.Type==nil {
            s=v.spec
        }
        if v.typ!=s.typ || v.mode!=plain || !v.literal && !v.loc.IsConst() {
            d.Fail("global initializer must be a constant of type %s",s)
        }
    } else if d.Kind=="const" || s.typ==voidType {
        d.Fail("expected global initializer")
    }
    if !s.typ.plainData() && s.typ!=stringType || s.mode!=plain {
        d.Fail("global must have a self-contained type")
    }
    sym:=g.binding
    sym.spec=s
    sym.loc.Type=s.typ.layout
    if d.Kind=="const" {
        sym.constant=&v
    } else {
        b.output.Globals=append(b.output.Globals,ir.Data{Name:sym.loc.Symbol,Type:s.typ.layout})
        if d.Init!=nil {
            b.copy(sym.loc,v.loc)
        }
    }
    g.init=true
}

func (p *program) lower(fn *function) {
    code:=fn.code
    p.output.Funcs=append(p.output.Funcs,code)
    b:=&builder{
        program:p,fn:fn,file:fn.file,code:code,pos:fn.decl.Pos,
        locals:make(map[string]*binding),state:make(flow),exit:code.Label(),
        uses:make(map[string]int),last:make(map[*syntax.Stmt]int),
    }
    b.scan(fn.decl.Body)
    b.step=0
    t:=fn.result.typ
    var out ir.Value
    if t.layout.Kind==ir.Block {
        out=code.Param("out",ir.Pointer)
    }
    if t!=voidType {
        b.ret=code.Local("return",t.layout)
    }
    for _,arg:=range fn.params {
        indirect:=arg.typ.layout.Kind==ir.Block || (arg.mode==mutable || arg.mode==borrow) && arg.typ.kind!=class
        layout:=arg.typ.layout
        if indirect {
            layout=ir.Pointer
        }
        loc:=code.Param(arg.name,layout)
        if indirect {
            loc=loc.Deref(arg.typ.layout)
        }
        sym:=&binding{spec:arg.spec,name:arg.name,pos:arg.pos,param:true,loc:loc,readonly:arg.mode==borrow}
        b.bind(sym,fact{bounds:arg.typ.limits})
    }
    if b.block(fn.decl.Body) {
        if t!=voidType && (t.kind!=result || t.elem.typ!=voidType) {
            fn.decl.Fail("missing return of %s",fn.result)
        }
        b.finish(false)
    }
    b.mark(b.exit)
    b.cleanup()
    if out.Valid() {
        b.copy(out.Deref(t.layout),b.ret)
        b.emit(ir.Inst{Op:ir.Return,X:out})
    } else {
        b.emit(ir.Inst{Op:ir.Return,X:b.ret})
    }
}

func (b *builder) bind(sym *binding,f fact) {
    if old:=b.locals[sym.name];old!=nil {
        sym.pos.Fail("%s already declared at %s",sym.name,old.pos)
    }
    sym.level=b.level
    sym.lastUse=b.uses[sym.name]
    b.locals[sym.name]=sym
    b.state[sym]=f
}

func (b *builder) lookup(name string) *binding {
    if s:=b.locals[name];s!=nil {
        return s
    }
    if sym:=b.file.symbols[name];sym!=nil && sym.global!=nil {
        if !sym.global.init {
            b.pos.Fail("global %s is not initialized yet",name)
        }
        return sym.global.binding
    }
    b.pos.Fail("unknown name %q",name)
    return nil
}

func (b *builder) genericTypes() map[string]*typ {
    if b.fn==nil {
        return nil
    }
    return b.fn.generics
}

func (b *builder) instantiate(sym *symbol,refs []*syntax.Type) *function {
    d:=sym.decl
    if len(refs)!=len(d.Params) {
        b.pos.Fail("%s expects %d type arguments",d.Name,len(d.Params))
    }
    if len(refs)==0 {
        return sym.fn
    }
    types:=make(map[string]*typ)
    var actual []*typ
    for i,ref:=range refs {
        s:=b.resolve(b.file,ref,b.genericTypes())
        if s.mode!=plain || !s.typ.plainData() || s.immutable {
            ref.Fail("generic parameters require plain values")
        }
        types[d.Params[i]]=s.typ
        actual=append(actual,s.typ)
    }
    key:=specialization(d,actual)
    if f:=b.instances[key];f!=nil {
        return f
    }
    if len(b.instances)>=4096 {
        b.pos.Fail("generic specialization limit exceeded")
    }
    fn:=b.signature(sym.file,d,nil,types)
    b.instances[key]=fn
    return fn
}

func (b *builder) require(v value,t *typ) {
    if v.typ!=t {
        message:=fmt.Sprintf("expected %s, got %s",t.name,v.spec)
        if v.typ.kind==result {
            message+=" (handle the Result or use .return_err())"
        }
        b.pos.Fail("%s",message)
    }
}
