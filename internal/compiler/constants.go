package compiler

const (
    voidKind kind = iota
    boolean
    integer
    floating
    text
    decimal
    result
    failure
    array
    slice
    list
    nullable
    structure
    class
    contract
)

const (
    plain mode = iota
    owned
    borrow
    mutable
)
