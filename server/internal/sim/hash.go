package sim

import "encoding/binary"

const fnvOffset uint64 = 14695981039346656037
const fnvPrime uint64 = 1099511628211

type fnv1a uint64

func (h *fnv1a) write(b []byte) {
	for _, c := range b {
		*h ^= fnv1a(c)
		*h *= fnv1a(fnvPrime)
	}
}

// HashWorld is the deterministic world hash from the simulation contract.
func HashWorld(w *WorldState) uint64 {
	h := fnv1a(fnvOffset)
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], w.Tick)
	h.write(buf[:])
	for _, p := range w.Players {
		occ := byte(0)
		if p.Occupied {
			occ = 1
		}
		h.write([]byte{occ})
		binary.LittleEndian.PutUint32(buf[:], uint32(p.PosX))
		h.write(buf[:])
		binary.LittleEndian.PutUint32(buf[:], uint32(p.PosY))
		h.write(buf[:])
		binary.LittleEndian.PutUint32(buf[:], uint32(p.Health))
		h.write(buf[:])
	}
	return uint64(h)
}
