package ir

func Align(size, alignment int) int {
	return (size + alignment - 1) & -alignment
}

func Aggregate(size, alignment int) Type {
	return Type{
		Block,
		Align(max(size, 1), alignment),
		alignment,
	}
}

func Imm(t Type, bits uint64) Value {
	return Value{
		Type: t,
		Bits: bits,
	}
}

func Int(n int) Value {
	return Imm(I64, uint64(n))
}

func Global(name string, t Type) Value {
	return Value{
		Type:   t,
		Symbol: name,
	}
}
