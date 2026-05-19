// Package fixedp implements Q16.16 fixed-point math.
// It MUST match sim/src/fixed.rs — see protocol/SIMULATION.md.
package fixedp

const FracBits = 16
const One int32 = 1 << FracBits

// Fixed is a Q16.16 signed fixed-point number.
type Fixed int32

func FromInt(n int32) Fixed { return Fixed(n << FracBits) }
func (f Fixed) ToInt() int32 { return int32(f) >> FracBits }

func (f Fixed) Add(o Fixed) Fixed { return Fixed(int32(f) + int32(o)) }
func (f Fixed) Sub(o Fixed) Fixed { return Fixed(int32(f) - int32(o)) }

func (f Fixed) Mul(o Fixed) Fixed {
	return Fixed((int64(f) * int64(o)) >> FracBits)
}

func (f Fixed) Div(o Fixed) Fixed {
	return Fixed((int64(f) << FracBits) / int64(o))
}

func (f Fixed) ClampTo(lo, hi Fixed) Fixed {
	if f < lo {
		return lo
	}
	if f > hi {
		return hi
	}
	return f
}

// Sqrt returns the fixed-point square root of f (f must be >= 0). It uses an
// integer digit-by-digit method on the value scaled by 2^16, which is exact
// for perfect squares and deterministic across platforms.
func Sqrt(f Fixed) Fixed {
	if f <= 0 {
		return 0
	}
	n := uint64(f) << FracBits
	var res uint64
	bit := uint64(1) << 62
	for bit > n {
		bit >>= 2
	}
	for bit != 0 {
		if n >= res+bit {
			n -= res + bit
			res = (res >> 1) + bit
		} else {
			res >>= 1
		}
		bit >>= 2
	}
	return Fixed(res)
}
