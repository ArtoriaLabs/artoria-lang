package compiler

import (
    "github.com/ArtoriaLabs/artoria-lang/internal/ir"
    "github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (b *builder) format(e *syntax.Expr) value {
    out:=b.temp(ir.Text)
    b.zero(out)
    b.temps=append(b.temps,out)
    writer:=b.temp(ir.Aggregate(32,8))
    b.zero(writer)
    // The writer publishes its current allocation to out, including partial
    // text. An early return from a nested expression can therefore drop it.
    b.copy(writer.At(0,ir.Pointer),out.Addr())
    for _,part:=range e.Args {
        b.write(writer.Addr(),b.eval(part,nil))
    }
    b.invoke("atl_format_end",writer.Addr())
    return value{spec:spec{typ:stringType,mode:owned},loc:out,ephemeral:true}
}

func (b *builder) print(name string,args []*syntax.Expr) value {
    target:=0
    if name=="eprintln" {
        target=1
    }
    writer:=b.temp(ir.Aggregate(32,8))
    b.zero(writer)
    b.copy(writer.At(16,ir.I64),ir.Int(target))
    for i,arg:=range args {
        v:=b.eval(arg,nil)
        if i!=0 && name!="print" {
            b.invoke("atl_write_text",writer.Addr(),b.message(" "))
        }
        b.write(writer.Addr(),v)
    }
    if name!="print" {
        b.invoke("atl_write_text",writer.Addr(),b.message("\n"))
    }
    return noValue()
}

func (b *builder) write(writer ir.Value,v value) {
    if v.mode==owned && v.binding==nil && !v.ephemeral {
        b.pos.Fail("bind the owner before formatting it")
    }
    switch v.typ.kind {
    case integer:
        name:="atl_write_u64"
        if v.typ.layout.Kind==ir.Signed {
            name="atl_write_i64"
        }
        b.invoke(name,writer,v.loc)
    case boolean:
        b.invoke("atl_write_bool",writer,v.loc)
    case floating:
        b.invoke("atl_write_float",writer,b.cast(v.loc,doubleType.layout),ir.Int(v.typ.layout.Size))
    case text:
        b.invoke("atl_write_text",writer,b.address(v.loc))
    case decimal:
        b.invoke("atl_write_decimal",writer,b.address(v.loc))
    case failure:
        b.invoke("atl_write_error",writer,b.address(v.loc))
    case nullable:
        none,end:=b.label(),b.label()
        b.branch(ir.Unless,v.typ.flag(v.loc),none)
        b.write(writer,makeValue(v.typ.elem.typ,v.typ.payload(v.loc)))
        b.jump(end)
        b.mark(none)
        b.invoke("atl_write_text",writer,b.message("null"))
        b.mark(end)
    default:
        b.pos.Fail("cannot format %s",v.spec)
    }
}
