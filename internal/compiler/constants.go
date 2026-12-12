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
	reprWriter
	arena
	thread
	shared
	array
	slice
	list
	nullable
	structure
	resource
	class
	contract
	enumeration
)

const (
	plain mode = iota
	owned
	borrow
	mutable
)
