// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the 32-bit half of dtoa 1.0.9 (src/dtoa.rs and src/diyfp.rs),
// under the MIT License, see licenses/dtoa.txt. That is a port of RapidJSON's
// dtoa.h, under the same license: Copyright (C) 2015 THL A29 Limited, a Tencent
// company, and Milo Yip.

package lightningcss

import (
	"math"
	"math/bits"
)

// A diyFp is the number f * 2^e.
type diyFp struct {
	f uint32
	e int
}

func (a diyFp) mul(b diyFp) diyFp {
	return diyFp{uint32((uint64(a.f)*uint64(b.f) + 1<<31) >> 32), a.e + b.e + 32}
}

// tens are 10^-36, 10^-28, ..., 10^52.
var tens = [...]diyFp{
	{0xaa242499, -151}, {0xfd87b5f3, -125}, {0xbce50865, -98}, {0x8cbccc09, -71},
	{0xd1b71759, -45}, {0x9c400000, -18}, {0xe8d4a510, 8}, {0xad78ebc6, 35},
	{0x813f3979, 62}, {0xc097ce7c, 88}, {0x8f7e32ce, 115}, {0xd5d238a5, 141},
}

// grisu2 returns digits that are read as v, a number over 0, and the power of
// ten that the last one stands for. For 2% of all numbers they are not the
// shortest, which strconv has. With 32 bits it can't be sure of digits at the
// very edge of what is read as v, so it takes others.
func grisu2(v float32) (digits []byte, k int) {
	const hiddenBit = 1 << 23
	b := math.Float32bits(v)
	f, e := b&(hiddenBit-1), int(b>>23&0xff)
	if e == 0 {
		e = 1
	} else {
		f += hiddenBit
	}

	// All between v - below and v + above is read as v.
	shift := bits.LeadingZeros32(f)
	above := uint32(1) << (shift - 1)
	below := above
	if f == hiddenBit {
		below /= 2
	}
	f <<= shift
	e -= 127 + 23 + shift

	// A power of ten brings them into a range where the first digits are whole.
	i := int(math.Ceil(float64(-29-e)*0.30102999566398114+35))>>3 + 1
	k = 36 - 8*i
	w := diyFp{f, e}.mul(tens[i])
	high := diyFp{f + above, e}.mul(tens[i])
	low := diyFp{f - below, e}.mul(tens[i])
	high.f-- // both are rounded, by at most 1
	low.f++
	delta := high.f - low.f
	point := -high.e
	fraction := uint32(1)<<point - 1

	// The digits of high, until what is left of it is less than delta.
	whole, rest := high.f>>point, high.f&fraction
	unit := uint32(1)
	for whole/unit >= 10 {
		unit *= 10
		k++
	}
	for ; unit > 0; unit /= 10 {
		digits = append(digits, byte('0'+whole/unit))
		whole %= unit
		if left := whole<<point + rest; left <= delta {
			return nearest(digits, delta, left, unit<<point, high.f-w.f), k
		}
		k--
	}
	for scale := uint32(10); ; scale *= 10 {
		rest *= 10
		delta *= 10
		digits = append(digits, byte('0'+rest>>point))
		rest &= fraction
		if rest < delta {
			return nearest(digits, delta, rest, fraction+1, (high.f-w.f)*scale), k
		}
		k--
	}
}

// nearest lowers the last digit, which stands for unit, as long as that brings
// the number closer to v. The number is left below the high end, and v is
// distance below it.
func nearest(digits []byte, delta, left, unit, distance uint32) []byte {
	for left < distance && delta-left >= unit && (left+unit < distance || distance-left > left+unit-distance) {
		digits[len(digits)-1]--
		left += unit
	}
	return digits
}
