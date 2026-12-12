package compiler

import "github.com/ArtoriaLabs/artoria-lang/internal/ir"

var (
	voidType = &typ{
		name: "void",
	}
	boolType = &typ{
		name:   "bool",
		kind:   boolean,
		layout: ir.Byte,
	}
	stringType = &typ{
		name:   "string",
		kind:   text,
		layout: ir.Text,
	}
	decimalType = &typ{
		name:   "Decimal",
		kind:   decimal,
		layout: ir.Aggregate(16, 8),
	}
	intType    = numberType("int32", ir.I32)
	longType   = numberType("int64", ir.I64)
	byteType   = numberType("uint8", ir.Byte)
	doubleType = numberType("float64", ir.Type{
		Kind:  ir.Float,
		Size:  8,
		Align: 8,
	})
	arenaType = &typ{
		name:   "Arena",
		kind:   arena,
		layout: ir.Aggregate(24, 8),
	}
	writerType = &typ{
		name:   "ReprWriter",
		kind:   reprWriter,
		layout: ir.Aggregate(32, 8),
	}
	errorType = &typ{
		name:   "Error",
		kind:   failure,
		layout: ir.Aggregate(40, 8),
	}
)
