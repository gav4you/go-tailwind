// Package jsmath has the arithmetic of JavaScript that Go's math package does
// not do to the last digit, which matters when a config works out its sizes
// (1.2 ** -2 + "rem") and in the paths of a minified SVG image. It also has
// JavaScript's ways to read, round and print a number.
package jsmath

import "math"

// Pow is x ** y as V8 (Node) computes it. V8 has the algorithm of fdlibm's
// e_pow.c, with a different last step:
//
// Copyright (C) 2004 by Sun Microsystems, Inc. All rights reserved.
//
// Permission to use, copy, modify, and distribute this software is freely
// granted, provided that this notice is preserved.
func Pow(x, y float64) float64 {
	negative := math.Signbit(x)
	odd, integer := false, y == math.Trunc(y)
	if integer && math.Abs(y) < 1<<53 {
		odd = math.Mod(y, 2) != 0
	}
	ax := math.Abs(x)
	switch {
	case y == 0:
		return 1
	case x != x || y != y || ax == 1 && math.IsInf(y, 0):
		return math.NaN()
	case math.IsInf(y, 0):
		if (ax > 1) == (y > 0) {
			return math.Inf(1)
		}
		return 0
	case y == 1:
		return x
	case y == -1:
		return 1 / x
	case y == 2:
		return x * x
	case y == 0.5 && !negative:
		return math.Sqrt(x)
	case ax == 0 || math.IsInf(ax, 0) || ax == 1 && (integer || !negative):
		z := ax
		if y < 0 {
			z = 1 / z
		}
		if negative && odd {
			z = -z
		}
		return z
	case negative && !integer:
		return math.NaN()
	}
	z := powAbs(ax, y)
	if negative && odd {
		return -z
	}
	return z
}

// powAbs is x ** y for the ordinary cases, with x > 0. The numbers with the
// names of fdlibm: a variable that ends in H has the first half of the digits,
// and its counterpart in L the rest. float64() keeps the compiler from merging
// a multiplication with an addition, which rounds differently.
func powAbs(x, y float64) float64 {
	const (
		l1     = 5.99999999999994648725e-01
		l2     = 4.28571428578550184252e-01
		l3     = 3.33333329818377432918e-01
		l4     = 2.72728123808534006489e-01
		l5     = 2.30660745775561754067e-01
		l6     = 2.06975017800338417784e-01
		p1     = 1.66666666666666019037e-01
		p2     = -2.77777777770155933842e-03
		p3     = 6.61375632143793436117e-05
		p4     = -1.65339022054652515390e-06
		p5     = 4.13813679705723846039e-08
		ln2    = 6.93147180559945286227e-01
		ln2H   = 6.93147182464599609375e-01
		ln2L   = -1.90465429995776804525e-09
		ovt    = 8.0085662595372944372e-17  // -(1024 - log2(overflow + half a unit in the last place))
		cp     = 9.61796693925975554329e-01 // 2/(3 ln2)
		cpH    = 9.61796700954437255859e-01
		cpL    = -7.02846165095275826516e-09
		ivln2  = 1.44269504088896338700e+00 // 1/ln2
		ivln2H = 1.44269502162933349609e+00
		ivln2L = 1.92596299112661746887e-08
	)
	infinite, zero := math.Inf(1), 0.0
	if y < 0 {
		infinite, zero = zero, infinite
	}
	ix, iy := high(x), high(y)&0x7fffffff

	// t1 + t2 = log2(x)
	var t1, t2 float64
	if iy > 0x41e00000 { // |y| > 2**31
		switch {
		case ix < 0x3fefffff, iy > 0x43f00000 && x < 1:
			return zero
		case ix > 0x3ff00000, iy > 0x43f00000:
			return infinite
		}
		// x is close to 1: log(x) is x - x**2/2 + x**3/3 - x**4/4
		t := x - 1
		w := float64(t*t) * (0.5 - float64(t*(0.3333333333333333333333-float64(t*0.25))))
		u := float64(ivln2H * t)
		v := float64(t*ivln2L) - float64(w*ivln2)
		t1 = firstHalf(u + v)
		t2 = v - (t1 - u)
	} else {
		n := 0
		if ix < 0x00100000 { // subnormal
			x *= 1 << 53
			n = -53
			ix = high(x)
		}
		n += int(ix>>20) - 0x3ff
		ix &= 0x000fffff
		// x becomes a number close to bp
		bp, dpH, dpL, k := 1.0, 0.0, 0.0, uint32(0)
		exponent := uint32(0x3ff00000)
		switch {
		case ix <= 0x3988e: // x < sqrt(3/2)
		case ix < 0xbb67a: // x < sqrt(3)
			bp, dpH, dpL, k = 1.5, 5.84962487220764160156e-01, 1.35003920212974897128e-08, 1
		default:
			n++
			exponent -= 0x00100000
		}
		ix |= exponent
		x = math.Float64frombits(uint64(ix)<<32 | math.Float64bits(x)&0xffffffff)

		// ss = sH + sL = (x-bp)/(x+bp)
		u := x - bp
		v := 1 / (x + bp)
		ss := float64(u * v)
		sH := firstHalf(ss)
		tH := math.Float64frombits(uint64((ix>>1|0x20000000)+0x00080000+k<<18) << 32) // x + bp
		tL := x - (tH - bp)
		sL := float64(v * ((u - float64(sH*tH)) - float64(sH*tL)))
		// log(x)
		s2 := float64(ss * ss)
		r := float64(float64(s2*s2) * (l1 + float64(s2*(l2+float64(s2*(l3+float64(s2*(l4+float64(s2*(l5+float64(s2*l6)))))))))))
		r += float64(sL * (sH + ss))
		s2 = float64(sH * sH)
		tH = firstHalf(3 + s2 + r)
		tL = r - ((tH - 3) - s2)
		// u + v = ss * (1 + ...)
		u = float64(sH * tH)
		v = float64(sL*tH) + float64(tL*ss)
		// pH + pL = 2/(3 log2) * (ss + ...)
		pH := firstHalf(u + v)
		pL := v - (pH - u)
		zH := float64(cpH * pH)
		zL := float64(cpL*pH) + float64(pL*cp) + dpL
		t := float64(n)
		t1 = firstHalf(((zH + zL) + dpH) + t)
		t2 = zL - (((t1 - t) - dpH) - zH)
	}

	// pH + pL = y * log2(x)
	y1 := firstHalf(y)
	pL := float64((y-y1)*t1) + float64(y*t2)
	pH := float64(y1 * t1)
	z := pL + pH
	switch {
	case z > 1024, z == 1024 && pL+ovt > z-pH:
		return math.Inf(1)
	case z < -1075, z == -1075 && pL <= z-pH:
		return 0
	}

	// 2 ** (pH + pL)
	n := 0.0
	if high(z)&0x7fffffff > 0x3fe00000 { // |z| > 0.5
		n = math.Copysign(math.Floor(math.Abs(z)+0.5), z)
		pH -= n
	}
	t := firstHalf(pL + pH)
	u := float64(t * ln2H)
	v := float64((pL-(t-pH))*ln2) + float64(t*ln2L)
	z = u + v
	w := v - (z - u)
	t = float64(z * z)
	t1 = z - float64(t*(p1+float64(t*(p2+float64(t*(p3+float64(t*(p4+float64(t*p5)))))))))
	r := float64(z*t1) / ((t1 - 2) - (w + float64(z*w))) // fdlibm: z*t1/(t1-2) - (w + z*w)
	return math.Ldexp(1-(r-z), int(n))
}

// high is the half of f that has the exponent.
func high(f float64) uint32 { return uint32(math.Float64bits(f) >> 32) }

// firstHalf is f without the other half.
func firstHalf(f float64) float64 {
	return math.Float64frombits(math.Float64bits(f) &^ 0xffffffff)
}
