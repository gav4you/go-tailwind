// Package jsmath has the arithmetic of JavaScript that Go's math package does
// not do to the last digit, which matters when a config works out its sizes
// (1.2 ** -2 + "rem") and in the paths of a minified SVG image. It also has
// JavaScript's ways to read, round and print a number.
package jsmath

import "math"

// Pow is x ** y as Node 24 and newer compute it on Linux. V8 leaves it to the C
// library since then, and glibc has the function from Arm. This is a port of pow of
// Arm's Optimized Routines 25.01, under the MIT License, see
// licenses/arm-optimized-routines.txt: Copyright (c) 2018-2024, Arm Limited.
//
// The multiplications that math.FMA joins with an addition are those that are joined
// in glibc on processors which can. float64() keeps Go from joining others.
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
	log, rest := logarithm(ax)
	product := float64(y * log)
	z := exponential(product, math.FMA(y, rest, math.FMA(y, log, -product)))
	if negative && odd {
		return -z
	}
	return z
}

// logarithm is the one of x > 0, as the sum of two numbers.
func logarithm(x float64) (log, rest float64) {
	const (
		ln2     = 0x1.62e42fefa38p-1
		ln2Rest = 0x1.ef35793c7673p-45
		a1      = 0x1.555555555556p-2 * -2
		a2      = -0x1.0000000000006p-2 * -2
		a3      = 0x1.999999959554ep-3 * 4
		a4      = -0x1.555555529a47ap-3 * 4
		a5      = 0x1.2495b9b4845e9p-3 * -8
		a6      = -0x1.0002b8b263fc3p-3 * -8
	)
	bits := math.Float64bits(x)
	if x < 0x1p-1022 { // subnormal
		bits = math.Float64bits(x*0x1p52) - 52<<52
	}
	// x is 2**k * z, and z is close to a c in the table
	offset := bits - 0x3fe6955500000000
	k := float64(int64(offset) >> 52)
	c := &logs[offset>>45&127]
	z := math.Float64frombits(bits - offset&(0xfff<<52))
	r := math.FMA(z, c.inverse, -1) // z/c - 1

	t1 := math.FMA(k, ln2, c.log)
	t2 := t1 + r
	half := float64(-0.5 * r)
	r2 := float64(r * half)
	hi := t2 + r2
	lo := math.FMA(k, ln2Rest, c.rest) + (t1 - t2 + r) + math.FMA(half, r, -r2) + (t2 - hi + r2)
	p := math.FMA(r2, math.FMA(r2, math.FMA(r, a6, a5), math.FMA(r, a4, a3)), math.FMA(r, a2, a1))
	lo = math.FMA(r*r2, p, lo)
	log = hi + lo
	return log, hi - log + lo
}

// exponential is e ** (x + rest).
func exponential(x, rest float64) float64 {
	const (
		steps   = 0x1.71547652b82fep0 * 128 // in ln 2
		ln2     = -0x1.62e42fefap-8         // of a step
		ln2Rest = -0x1.cf79abc9e3b3ap-47
		shift   = 0x1.8p52
		c2      = 0x1.ffffffffffdbdp-2
		c3      = 0x1.555555555543cp-3
		c4      = 0x1.55555cf172b91p-5
		c5      = 0x1.1111167a4d017p-7
	)
	ax := math.Abs(x)
	switch {
	case ax < 0x1p-54:
		return 1
	case ax >= 1024 && x > 0:
		return math.Inf(1)
	case ax >= 1024:
		return 0
	}
	// e**x is 2**(k/128) * e**r
	shifted := math.FMA(steps, x, shift)
	n := math.Float64bits(shifted)
	k := shifted - shift
	r := math.FMA(k, ln2Rest, math.FMA(k, ln2, x)) + rest
	root := &roots[n&127]
	bits := root.bits + n<<45
	r2 := float64(r * r)
	t := math.FMA(r2*r2, math.FMA(r, c5, c4), math.FMA(r2, math.FMA(r, c3, c2), math.Float64frombits(root.rest)+r))
	switch {
	case ax < 512:
		scale := math.Float64frombits(bits)
		return math.FMA(scale, t, scale)
	case x > 0: // the exponent can be too large
		scale := math.Float64frombits(bits - 1009<<52)
		return 0x1p1009 * math.FMA(scale, t, scale)
	}
	scale := math.Float64frombits(bits + 1022<<52)
	t = float64(scale * t)
	z := scale + t
	if z < 1 { // round only once, to the digits that a subnormal number has
		sum := 1 + z
		z = sum + (1 - sum + z + (scale - z + t)) - 1
	}
	return 0x1p-1022 * z
}
