// Package numbers implements bounded integer proofs and constant folding.
package numbers

import "math/big"

// Interval endpoints are inclusive and never modified after publication.
type Interval struct {
	Lo, Hi  *big.Int
	Nonzero bool
}
