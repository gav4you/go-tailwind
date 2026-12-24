// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of sinf, cosf, powf, logf and expf of Arm's Optimized Routines 25.01,
// under the MIT License, see licenses/arm-optimized-routines.txt: Copyright (c)
// 1999-2022, Arm Limited.

package lightningcss

import (
	"encoding/binary"
	"math"
)

// lightningcss leaves sines, powers and the like to the C library. Most of its
// functions round correctly, as those of package math do once their result is a
// float32. The five here don't always: they are a bit off for up to one number
// in 70, and the last digit of a colour shows it. glibc has them from Arm.
//
// The conversions to float64 keep a processor from joining a multiplication and
// an addition, so that every system has the same results. C joins them where the
// processor can, but that shows only where x is taken into the range of sineOf.

// sin32 is sinf.
func sin32(v float32) float32 { return sineOf(v, 0) }

// cos32 is cosf.
func cos32(v float32) float32 { return sineOf(v, 1) }

// fourOverPi has the digits of 4/pi, after three zeros.
const fourOverPi = "\x00\x00\x00\xa2\xf9\x83\x6e\x4e\x44\x15\x29\xfc\x27\x57\xd1\xf5\x34\xdd\xc0\xdb\x62\x95\x99\x3c\x43\x90\x41"

// sineOf returns the sine of v and a number of right angles.
func sineOf(v float32, angles int32) float32 {
	x, bits := float64(v), math.Float32bits(v)
	negative := false
	switch top := bits >> 20 & 0x7ff; {
	case top < 0x398: // below 1/4096
		if angles == 0 {
			return v
		}
		return 1
	case top < 0x3f4: // below 0.78125, almost pi/4
	case top < 0x42f: // below 120
		n := (int32(x*(1<<24*2/math.Pi)) + 1<<23) >> 24
		x = math.FMA(float64(n), -math.Pi/2, x)
		angles += n
	case top < 0x7f8:
		at := func(i uint32) uint32 { return binary.BigEndian.Uint32([]byte(fourOverPi[bits>>26&15+i:][:4])) }
		m := (bits&0xffffff | 0x800000) << (bits >> 23 & 7)
		turns := uint64(m*at(0))<<32 | uint64(m)*uint64(at(8))>>32 + uint64(m)*uint64(at(4))
		n := (turns + 1<<61) >> 62
		x = float64(int64(turns-n<<62)) * (math.Pi / (1 << 63))
		negative = v < 0 && angles == 0
		angles += int32(n)
	default:
		return float32(math.NaN())
	}
	x2 := x * x
	var y float32
	if angles&1 == 0 {
		x3 := x * x2
		y = float32(x + float64(x3*-0x1.555545995a603p-3) + float64(x3*x2*(0x1.1107605230bc4p-7+float64(x2*-0x1.994eb3774cf24p-13))))
	} else {
		x4 := x2 * x2
		y = float32(1 + float64(x2*-0x1.ffffffd0c621cp-2) + float64(x4*0x1.55553e1068f19p-5) + float64(x4*x2*(-0x1.6c087e89a359dp-10+float64(x2*0x1.99343027bf8c3p-16))))
	}
	if angles&2 != 0 != negative {
		return -y
	}
	return y
}

// log2Offset is about the square root of 1/2: numbers are split in a power of
// two and one from here to twice as much.
const log2Offset = 0x3f330000

// logTable has 1/c for a c in each sixteenth of the numbers from log2Offset on,
// and the logarithms of c to the bases 2 and e.
var logTable = [16][3]float64{
	{0x1.661ec79f8f3bep+0, -0x1.efec65b963019p-2, -0x1.57bf7808caadep-2},
	{0x1.571ed4aaf883dp+0, -0x1.b0b6832d4fca4p-2, -0x1.2bef0a7c06ddbp-2},
	{0x1.49539f0f010bp+0, -0x1.7418b0a1fb77bp-2, -0x1.01eae7f513a67p-2},
	{0x1.3c995b0b80385p+0, -0x1.39de91a6dcf7bp-2, -0x1.b31d8a68224e9p-3},
	{0x1.30d190c8864a5p+0, -0x1.01d9bf3f2b631p-2, -0x1.6574f0ac07758p-3},
	{0x1.25e227b0b8eap+0, -0x1.97c1d1b3b7afp-3, -0x1.1aa2bc79c81p-3},
	{0x1.1bb4a4a1a343fp+0, -0x1.2f9e393af3c9fp-3, -0x1.a4e76ce8c0e5ep-4},
	{0x1.12358f08ae5bap+0, -0x1.960cbbf788d5cp-4, -0x1.1973c5a611cccp-4},
	{0x1.0953f419900a7p+0, -0x1.a6f9db6475fcep-5, -0x1.252f438e10c1ep-5},
	{1, 0, 0},
	{0x1.e608cfd9a47acp-1, 0x1.338ca9f24f53dp-4, 0x1.aa5aa5df25984p-5},
	{0x1.ca4b31f026aap-1, 0x1.476a9543891bap-3, 0x1.c5e53aa362eb4p-4},
	{0x1.b2036576afce6p-1, 0x1.e840b4ac4e4d2p-3, 0x1.526e57720db08p-3},
	{0x1.9c2d163a1aa2dp-1, 0x1.40645f0c6651cp-2, 0x1.bc2860d22477p-3},
	{0x1.886e6037841edp-1, 0x1.88e9c2c1b9ff8p-2, 0x1.1058bc8a07ee1p-2},
	{0x1.767dcf5534862p-1, 0x1.ce0a44eb17bccp-2, 0x1.4043057b6ee09p-2},
}

// splitLog returns r, k and a row of logTable for a positive number, which is
// (r + 1) * 2^k * c.
func splitLog(v float32) (r, k float64, row *[3]float64) {
	bits := math.Float32bits(v)
	if bits < 1<<23 { // too small for all its digits
		bits = math.Float32bits(v*(1<<23)) - 23<<23
	}
	above := bits - log2Offset
	row = &logTable[above>>19&15]
	return float64(float64(math.Float32frombits(bits-above&0xff800000))*row[0]) - 1, float64(int32(above) >> 23), row
}

// log32 is logf.
func log32(v float32) float32 {
	if !(v > 0) || v > math.MaxFloat32 {
		return float32(math.Log(float64(v)))
	}
	r, k, row := splitLog(v)
	r2 := r * r
	y := float64(r*0x1.5575b0be00b6ap-2) + -0x1.ffffef20a4123p-2
	y = float64(r2*-0x1.00ea348b88334p-2) + y
	return float32(float64(y*r2) + (row[2] + float64(k*0x1.62e42fefa39efp-1) + r))
}

// pow32 is powf.
func pow32(v, e float32) float32 {
	switch {
	case v < 0 && v >= -math.MaxFloat32 && e == float32(math.Trunc(float64(e))) && e-e == 0:
		if math.Mod(float64(e), 2) == 0 {
			return pow32(-v, e)
		}
		return -pow32(-v, e)
	case !(v > 0) || v > math.MaxFloat32 || e == 0 || e-e != 0:
		return float32(math.Pow(float64(v), float64(e)))
	}
	r, k, row := splitLog(v)
	r2 := r * r
	y := float64(r*0x1.27616c9496e0bp-2) + -0x1.71969a075c67ap-2
	p := float64(r*0x1.ec70a6ca7baddp-2) + -0x1.7154748bef6c8p-1
	q := float64(r*0x1.71547652ab82bp0) + (row[1] + k)
	log := float64(y*float64(r2*r2)) + (float64(p*r2) + q)
	switch x := float64(e) * log; {
	case x >= 128:
		return float32(math.Inf(1))
	case x <= -150:
		return 0
	default:
		const shift = 0x1.8p+52 / 32
		return exp2(x+shift, x-(x+shift-shift), 1)
	}
}

// exp32 is expf.
func exp32(v float32) float32 {
	switch {
	case v != v:
		return v
	case v > 0x1.62e42ep6:
		return float32(math.Inf(1))
	case v < -0x1.9fe368p6:
		return 0
	}
	const shift = 0x1.8p+52
	x := float64(v) * (0x1.71547652b82fep+0 * 32)
	return exp2(x+shift, x-(x+shift-shift), 32)
}

// exp2Table has the bits of 2^(i/32), less i in the lowest bits of the exponent.
var exp2Table = [32]uint64{
	0x3ff0000000000000, 0x3fefd9b0d3158574, 0x3fefb5586cf9890f, 0x3fef9301d0125b51,
	0x3fef72b83c7d517b, 0x3fef54873168b9aa, 0x3fef387a6e756238, 0x3fef1e9df51fdee1,
	0x3fef06fe0a31b715, 0x3feef1a7373aa9cb, 0x3feedea64c123422, 0x3feece086061892d,
	0x3feebfdad5362a27, 0x3feeb42b569d4f82, 0x3feeab07dd485429, 0x3feea47eb03a5585,
	0x3feea09e667f3bcd, 0x3fee9f75e8ec5f74, 0x3feea11473eb0187, 0x3feea589994cce13,
	0x3feeace5422aa0db, 0x3feeb737b0cdc5e5, 0x3feec49182a3f090, 0x3feed503b23e255d,
	0x3feee89f995ad3ad, 0x3feeff76f2fb5e47, 0x3fef199bdd85529c, 0x3fef3720dcef9069,
	0x3fef5818dcfba487, 0x3fef7c97337b9b5f, 0x3fefa4afa2a490da, 0x3fefd0765b6e4540,
}

// exp2 returns 2^(k/32 + r/scale). The lowest bits of shifted are k.
func exp2(shifted, r, scale float64) float32 {
	k := math.Float64bits(shifted)
	s := math.Float64frombits(exp2Table[k%32] + k<<47)
	z := float64(r*(0x1.c6af84b912394p-5/scale/scale/scale)) + 0x1.ebfce50fac4f3p-3/scale/scale
	y := float64(r*(0x1.62e42ff0c52d6p-1/scale)) + 1
	return float32((float64(z*float64(r*r)) + y) * s)
}
