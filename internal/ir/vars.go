package ir

var (
	Byte = Type{
		Unsigned,
		1,
		1,
	}
	I32 = Type{
		Signed,
		4,
		4,
	}
	I64 = Type{
		Signed,
		8,
		8,
	}
	Word = Type{
		Unsigned,
		8,
		8,
	}
	Pointer = Word
	Text    = Type{
		Block,
		16,
		8,
	}
)
