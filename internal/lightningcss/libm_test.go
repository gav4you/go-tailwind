package lightningcss

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"testing"
)

// TestLibm compares a million results of each function, for numbers of all
// sizes, with those of glibc 2.39 and 2.43 on x86-64: the hashes are the same.
func TestLibm(t *testing.T) {
	hash := func(step uint64, functions ...func(float32) float32) uint64 {
		h := fnv.New64a()
		for _, f := range functions {
			for bits := uint64(0); bits < 1<<32; bits += step {
				v := f(math.Float32frombits(uint32(bits)))
				if v != v {
					v = math.Float32frombits(0x7fc00000) // its sign depends on the processor
				}
				binary.Write(h, binary.LittleEndian, v)
			}
		}
		return h.Sum64()
	}
	for name, c := range map[string]struct {
		f    func(float32) float32
		want uint64
	}{
		"sin": {sin32, 0xd05b858fdd2483cc},
		"cos": {cos32, 0x4f6e133b6b10a95a},
		"exp": {exp32, 0x9181a69e4ea1817b},
		"log": {log32, 0x938ed245e781e080},
	} {
		if got := hash(4229, c.f); got != c.want {
			t.Errorf("%s: the hash is %#x", name, got)
		}
	}
	var powers []func(float32) float32
	for _, e := range []float32{
		float32(1) / float32(2.4), 2.4, float32(563) / 256, float32(256) / 563, 1.8, float32(1) / float32(1.8),
		float32(1) / float32(0.45), 0.45, -3, float32(math.Inf(1)),
	} {
		powers = append(powers, func(v float32) float32 { return pow32(v, e) })
	}
	if got := hash(42293, powers...); got != 0x3a785eca2ce17eeb {
		t.Errorf("pow: the hash is %#x", got)
	}
}
