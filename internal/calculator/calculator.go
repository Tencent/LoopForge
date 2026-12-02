// Package calculator provides exact rational arithmetic for the four
// basic operations. Values are decimal rationals, so sums such as
// 0.1 + 0.2 stay exact instead of drifting through binary floats.
package calculator

import (
	"errors"
	"math/big"
)

// ErrDivideByZero is returned when the divisor is zero.
var ErrDivideByZero = errors.New("division by zero")

// Add returns a + b.
func Add(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Add(a, b)
}

// Sub returns a - b.
func Sub(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Sub(a, b)
}

// Mul returns a * b.
func Mul(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Mul(a, b)
}

// Div returns a / b. It returns ErrDivideByZero when b is zero.
func Div(a, b *big.Rat) (*big.Rat, error) {
	if b.Sign() == 0 {
		return nil, ErrDivideByZero
	}
	return new(big.Rat).Quo(a, b), nil
}
