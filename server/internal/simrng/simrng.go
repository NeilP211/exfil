// Package simrng implements PCG32. It MUST match sim/src/rng.rs.
package simrng

import "math/bits"

const mult uint64 = 6364136223846793005
const inc uint64 = 1442695040888963407

// Pcg32 is a deterministic PCG32 (XSH-RR 64->32) generator.
type Pcg32 struct{ state uint64 }

func Seeded(seed uint64) *Pcg32 {
	r := &Pcg32{}
	r.step()
	r.state += seed
	r.step()
	return r
}

func (r *Pcg32) step() { r.state = r.state*mult + inc }

func (r *Pcg32) NextU32() uint32 {
	old := r.state
	r.step()
	xorshifted := uint32(((old >> 18) ^ old) >> 27)
	rot := uint32(old >> 59)
	return bits.RotateLeft32(xorshifted, -int(rot))
}
