package compiler

import (
    "math/big"

    "github.com/ArtoriaLabs/artoria-lang/internal/ir"
)

func (r interval) contains(n *big.Int) bool {
    return !(r.nonzero && n.Sign()==0) && n.Cmp(r.lo)>=0 && n.Cmp(r.hi)<=0
}

func (r interval) excludesZero() bool {
    return r.nonzero || r.lo.Sign()>0 || r.hi.Sign()<0
}

func (r interval) fits(t *typ) bool {
    return r.lo.Cmp(t.limits.lo)>=0 && r.hi.Cmp(t.limits.hi)<=0
}

func (r interval) union(other interval) interval {
    return interval{
        lo:smaller(r.lo,other.lo),
        hi:larger(r.hi,other.hi),
        nonzero:r.excludesZero() && other.excludesZero(),
    }
}

func (r interval) compute(op ir.Op,y interval) interval {
    switch op {
    case ir.Add:
        return interval{lo:new(big.Int).Add(r.lo,y.lo),hi:new(big.Int).Add(r.hi,y.hi)}
    case ir.Sub:
        return interval{lo:new(big.Int).Sub(r.lo,y.hi),hi:new(big.Int).Sub(r.hi,y.lo)}
    case ir.Mul:
        a:=new(big.Int).Mul(r.lo,y.lo)
        b:=new(big.Int).Mul(r.lo,y.hi)
        c:=new(big.Int).Mul(r.hi,y.lo)
        d:=new(big.Int).Mul(r.hi,y.hi)
        return interval{lo:smaller(smaller(a,b),smaller(c,d)),hi:larger(larger(a,b),larger(c,d))}
    }
    panic("unsupported range operation")
}

func (r interval) refine(op string,n *big.Int) interval {
    old:=r
    switch op {
    case "<":
        r.hi=smaller(r.hi,new(big.Int).Sub(n,big.NewInt(1)))
    case "<=":
        r.hi=smaller(r.hi,n)
    case ">":
        r.lo=larger(r.lo,new(big.Int).Add(n,big.NewInt(1)))
    case ">=":
        r.lo=larger(r.lo,n)
    case "==":
        if r.contains(n) {
            r.lo=n
            r.hi=n
        }
    case "!=":
        if n.Cmp(r.lo)==0 {
            r.lo=new(big.Int).Add(n,big.NewInt(1))
        }
        if n.Cmp(r.hi)==0 {
            r.hi=new(big.Int).Sub(n,big.NewInt(1))
        }
        if n.Sign()==0 {
            r.nonzero=true
        }
    }
    if r.lo.Cmp(r.hi)>0 {
        return old
    }
    return r
}
