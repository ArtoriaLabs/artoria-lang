package compiler

import (
    "math/big"
    "strings"

    "github.com/ArtoriaLabs/artoria-lang/internal/ir"
    "github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func numberType(name string,layout ir.Type) *typ {
    t:=&typ{name:name,kind:integer,layout:layout}
    if layout.Kind==ir.Float {
        t.kind=floating
        return t
    }
    bits:=layout.Size*8
    if layout.Kind==ir.Signed {
        bits--
    }
    limit:=new(big.Int).Lsh(big.NewInt(1),uint(bits))
    lo:=new(big.Int)
    if layout.Kind==ir.Signed {
        lo.Neg(limit)
    }
    t.limits=interval{lo:lo,hi:new(big.Int).Sub(limit,big.NewInt(1))}
    return t
}

func builtins() map[string]*typ {
    types:=map[string]*typ{}
    for _,t:=range []*typ{intType,longType,byteType,doubleType,boolType,stringType,decimalType,errorType} {
        types[t.name]=t
    }
    for name,layout:=range map[string]ir.Type{
        "int8":{Kind:ir.Signed,Size:1,Align:1},
        "int16":{Kind:ir.Signed,Size:2,Align:2},
        "uint16":{Kind:ir.Unsigned,Size:2,Align:2},
        "uint32":{Kind:ir.Unsigned,Size:4,Align:4},
        "uint64":ir.Word,
        "float32":{Kind:ir.Float,Size:4,Align:4},
    } {
        types[name]=numberType(name,layout)
    }
    return types
}

func checkAttrs(attrs syntax.Attrs,allowed string) {
    for i,a:=range attrs {
        if !strings.Contains(" "+allowed+" "," "+a.Name+" ") {
            a.Fail("@%s is not supported here",a.Name)
        }
        if attrs[:i].Has(a.Name) {
            a.Fail("duplicate @%s",a.Name)
        }
        if len(a.Args)!=0 && a.Name!="borrow" && a.Name!="depends" {
            a.Fail("@%s takes no arguments",a.Name)
        }
    }
}

func access(attrs syntax.Attrs) mode {
    m:=plain
    for _,a:=range attrs {
        var next mode
        switch a.Name {
        case "owned":
            next=owned
        case "borrow":
            next=borrow
        case "borrow_mut":
            next=mutable
        default:
            continue
        }
        if m!=plain {
            a.Fail("conflicting ownership modes")
        }
        m=next
    }
    return m
}

func checkName(pos syntax.Pos,name string) {
    switch name {
    case "null","true","false","this","base","return","return_err","if","else","for","while","break","continue","defer","func","class","struct","var","const","from","import","switch_err","case","default","interface","in","is","as","move":
        pos.Fail("%q is reserved",name)
    }
}

func valueSpec(t *typ) spec {
    s:=spec{typ:t}
    if t.kind==result || t.kind==list || t.kind==class {
        s.mode=owned
    }
    if t.kind==slice {
        s.mode=borrow
    }
    return s
}
