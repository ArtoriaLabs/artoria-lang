package compiler

var errorsByName = map[string]int{
	"Overflow":       errOverflow,
	"DivisionByZero": errDivision,
	"Bounds":         errBounds,
	"OutOfMemory":    errMemory,
	"Invalid":        errInvalid,
	"Inexact":        errInexact,
	"NotFound":       errNotFound,
	"IO":             errIO,
	"EmptyFile":      errEmptyFile,
}
