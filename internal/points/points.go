// Package points represents loyalty point amounts as an exact number of hundredths.
package points

import (
	"fmt"
	"math/big"
)

// Points is an amount of loyalty points held as hundredths of a point, so that sums stay exact.
type Points int64

const perPoint = 100

// Hundredths returns the amount as a whole number of hundredths of a point.
func (p Points) Hundredths() int64 {
	return int64(p)
}

// String renders the amount as the shortest exact decimal representation.
func (p Points) String() string {
	sign := ""
	value := int64(p)
	if value < 0 {
		sign = "-"
		value = -value
	}

	whole, frac := value/perPoint, value%perPoint
	switch {
	case frac == 0:
		return fmt.Sprintf("%s%d", sign, whole)
	case frac%10 == 0:
		return fmt.Sprintf("%s%d.%d", sign, whole, frac/10)
	default:
		return fmt.Sprintf("%s%d.%02d", sign, whole, frac)
	}
}

// MarshalJSON writes the amount as a JSON number with at most two decimal places.
func (p Points) MarshalJSON() ([]byte, error) {
	return []byte(p.String()), nil
}

// UnmarshalJSON reads a JSON number without going through float64, rejecting values finer than a hundredth.
func (p *Points) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}

	rat, ok := new(big.Rat).SetString(string(data))
	if !ok {
		return fmt.Errorf("points: %s is not a number", data)
	}

	rat.Mul(rat, new(big.Rat).SetInt64(perPoint))
	if !rat.IsInt() {
		return fmt.Errorf("points: %s has more than two decimal places", data)
	}
	if !rat.Num().IsInt64() {
		return fmt.Errorf("points: %s is out of range", data)
	}

	*p = Points(rat.Num().Int64())

	return nil
}
