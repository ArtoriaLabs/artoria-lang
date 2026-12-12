package compiler

import (
    "github.com/ArtoriaLabs/artoria-lang/internal/ir"
    "github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) indexArg(e *syntax.Expr) ir.Value {
    v:=b.eval(e,longType)
    if v.typ.kind!=integer || v.typ.layout==ir.Word {
        e.Fail("expected an index representable as int64")
    }
    return b.cast(v.loc,ir.I64)
}

func (b *builder) contents(x value) (data,count ir.Value,elem *typ) {
    if x.mode==owned && x.binding==nil && !x.ephemeral {
        b.pos.Fail("bind the owner before accessing its contents")
    }
    elem=x.typ.elem.typ
    switch x.typ.kind {
    case array:
        return b.address(x.loc),ir.Int(x.typ.length),elem
    case text:
        elem=byteType
    case list,slice:
    default:
        b.pos.Fail("%s is not a collection",x.typ.name)
    }
    return x.loc.At(0,ir.Pointer),x.loc.At(8,ir.I64),elem
}

func (b *builder) element(data,index ir.Value,elem *typ) ir.Value {
    delta:=index
    if elem.layout.Size!=1 {
        delta=b.op(ir.Mul,ir.I64,index,ir.Int(elem.layout.Size))
    }
    ptr:=b.op(ir.Add,ir.Pointer,data,delta)
    return ptr.Deref(elem.layout)
}

func (b *builder) index(x value,e *syntax.Expr) value {
    i:=b.indexArg(e)
    data,n,t:=b.contents(x)
    v:=b.newResult(valueSpec(t))
    fail,end:=b.label(),b.label()
    b.branch(ir.If,b.op(ir.Ge,ir.Byte,b.cast(i,ir.Word),b.cast(n,ir.Word)),fail)
    b.copy(v.typ.payload(v.loc),b.element(data,i,t))
    b.zero(v.typ.flag(v.loc))
    b.jump(end)
    b.mark(fail)
    b.setError(v,"index out of bounds",errBounds)
    b.mark(end)
    return v
}

func (b *builder) newList(base *syntax.Expr,args []*syntax.Expr) value {
    if len(args)>1 {
        b.pos.Fail("List.new expects an optional capacity")
    }
    s:=b.resolve(b.file,&syntax.Type{Pos:base.Pos,Name:"List",Args:base.Types},b.genericTypes())
    n:=ir.Int(0)
    if len(args)!=0 {
        n=b.indexArg(args[0])
    }
    return b.runtimeResult(s,"atl_list_new",n,ir.Int(s.typ.elem.typ.layout.Size))
}

func (b *builder) collectionMethod(x value,name string,args []*syntax.Expr) value {
    if x.mode==owned && x.binding==nil && !x.ephemeral {
        b.pos.Fail("bind the owner before calling %s",name)
    }
    switch name {
    case "len":
        b.arity(name,args,0)
        return b.length(x)
    case "clone":
        b.arity(name,args,0)
        b.require(x,stringType)
        return b.runtimeResult(spec{typ:stringType,mode:owned},"atl_clone",b.address(x.loc))
    case "view","slice":
        return b.view(x,name,args)
    case "set":
        b.arity(name,args,2)
        b.writable(x)
        if x.typ==stringType {
            b.pos.Fail("strings are immutable")
        }
        index:=b.snapshot(b.indexArg(args[0]))
        item:=b.eval(args[1],x.typ.elem.typ)
        b.require(item,x.typ.elem.typ)
        data,n,t:=b.contents(x)
        v:=b.newResult(valueSpec(voidType))
        fail,end:=b.label(),b.label()
        b.branch(ir.If,b.op(ir.Ge,ir.Byte,b.cast(index,ir.Word),b.cast(n,ir.Word)),fail)
        b.copy(b.element(data,index,t),item.loc)
        b.zero(v.typ.flag(v.loc))
        b.jump(end)
        b.mark(fail)
        b.setError(v,"index out of bounds",errBounds)
        b.mark(end)
        return v
    case "append","reserve":
        b.arity(name,args,1)
        if x.typ.kind!=list {
            b.pos.Fail("%s requires a List",name)
        }
        b.writable(x)
        width:=ir.Int(x.typ.elem.typ.layout.Size)
        if name=="reserve" {
            capacity:=b.indexArg(args[0])
            return b.runtimeResult(valueSpec(voidType),"atl_reserve",b.address(x.loc),capacity,width)
        }
        item:=b.eval(args[0],x.typ.elem.typ)
        b.require(item,x.typ.elem.typ)
        return b.runtimeResult(valueSpec(voidType),"atl_append",b.address(x.loc),b.address(b.snapshotToSlot(item.loc)),width)
    }
    b.pos.Fail("unknown collection method %s",name)
    return noValue()
}

func (b *builder) view(x value,name string,args []*syntax.Expr) value {
    data,n,elem:=b.contents(x)
    t:=stringType
    if x.typ!=stringType {
        t=b.composite(slice,spec{typ:elem},0)
    }
    s:=spec{typ:t,mode:borrow}
    if name=="view" {
        b.arity(name,args,0)
        loc:=b.temp(t.layout)
        b.copy(loc.At(0,ir.Pointer),data)
        b.copy(loc.At(8,ir.I64),n)
        return value{spec:s,loc:loc,source:x.origin(),ephemeral:x.ephemeral}
    }
    b.arity(name,args,2)
    start:=b.snapshot(b.indexArg(args[0]))
    stop:=b.indexArg(args[1])
    v:=b.newResult(s)
    v.source=x.origin()
    v.ephemeral=x.ephemeral
    fail,end:=b.label(),b.label()
    b.branch(ir.If,b.op(ir.Gt,ir.Byte,b.cast(start,ir.Word),b.cast(stop,ir.Word)),fail)
    b.branch(ir.If,b.op(ir.Gt,ir.Byte,b.cast(stop,ir.Word),b.cast(n,ir.Word)),fail)
    b.copy(v.loc.At(0,ir.Pointer),b.address(b.element(data,start,elem)))
    b.copy(v.loc.At(8,ir.I64),b.op(ir.Sub,ir.I64,stop,start))
    b.zero(v.typ.flag(v.loc))
    b.jump(end)
    b.mark(fail)
    b.setError(v,"slice out of bounds",errBounds)
    b.mark(end)
    return v
}
