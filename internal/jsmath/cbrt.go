package jsmath

import "math"

// Cbrt is Math.cbrt(x) as V8 (Node) computes it, with the algorithm of
// FreeBSD's s_cbrt.c:
//
// Copyright (C) 1993 by Sun Microsystems, Inc. All rights reserved.
//
// Developed at SunPro, a Sun Microsystems, Inc. business.
// Permission to use, copy, modify, and distribute this software is freely
// granted, provided that this notice is preserved.
//
// Optimized by Bruce D. Evans.
func Cbrt(x float64) float64 {
	const (
		p0 = 1.87595182427177009643
		p1 = -1.88497979543377169875
		p2 = 1.621429720105354466140
		p3 = -0.758397934778766047437
		p4 = 0.145996192886612446982
	)
	ax := math.Abs(x)
	if x != x || x == 0 || math.IsInf(x, 0) {
		return x
	}
	// A third of the exponent gives 5 bits.
	h := high(ax)/3 + 715094163 // (1023 - 1023/3 - 0.03306235651) * 2**20
	if ax < 0x1p-1022 {
		h = high(ax*0x1p54)/3 + 696219795 // the same for a number that is 2**54 times as large
	}
	t := math.Float64frombits(uint64(h) << 32)
	// 23 bits, and then the rest with a step of Newton's method.
	r := float64(t*t) * (t / ax)
	t *= float64(p0+float64(r*(p1+float64(r*p2)))) + float64(float64(float64(r*r)*r)*(p3+float64(r*p4)))
	t = math.Float64frombits((math.Float64bits(t) + 0x80000000) & 0xffffffffc0000000)
	r = ax / float64(t*t)
	r = (r - t) / (t + t + r)
	t += float64(t * r)
	return math.Copysign(t, x)
}

// high is the half of f that has the exponent.
func high(f float64) uint32 { return uint32(math.Float64bits(f) >> 32) }
