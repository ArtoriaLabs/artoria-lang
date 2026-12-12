package ir

const (
	Invalid Kind = iota
	Signed
	Unsigned
	Float
	Block
)

const (
	Nop Op = iota
	Mark
	Jump
	If
	Unless
	Call
	Return
	Copy
	Zero
	Convert
	Bitcast
	Sqrt
	Abs
	Neg
	Not
	Add
	Sub
	Mul
	Div
	Mod
	And
	Or
	Xor
	Shl
	Shr
	Eq
	Ne
	Lt
	Le
	Gt
	Ge
)
