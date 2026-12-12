package compiler

// Stable values shared with src/runtime/core/failure.atl. Zero is an unmatched user message.
const (
	errOverflow = 1 + iota
	errDivision
	errBounds
	errMemory
	errInvalid
	errInexact
	errNotFound
	errIO
	errEmptyFile
)
