package jsmath

import "math"

// Sin, Cos, Tan, Asin, Acos, Atan and Atan2 are JavaScript's functions as V8 (Node)
// computes them, with the algorithms of fdlibm:
//
// Copyright (C) 1993 by Sun Microsystems, Inc. All rights reserved.
//
// Developed at SunPro, a Sun Microsystems, Inc. business.
// Permission to use, copy, modify, and distribute this software is freely
// granted, provided that this notice is preserved.
//
// A number with "Rest" in its name continues the one before it, with digits
// that this one has no room for. The float64() keep the compiler from merging a
// multiplication with an addition, which rounds differently.

const (
	halfPi        = 1.57079632679489655800e+00
	halfPiRest    = 6.12323399573676603587e-17
	quarterPi     = 7.85398163397448278999e-01
	quarterPiRest = 3.06161699786838301793e-17
)

// Sin is Math.sin(x).
func Sin(x float64) float64 {
	if tooLarge(x) {
		return math.Sin(x)
	}
	switch y, rest, quarters := reduce(x); quarters & 3 {
	case 0:
		return sin(y, rest)
	case 1:
		return cos(y, rest)
	case 2:
		return -sin(y, rest)
	default:
		return -cos(y, rest)
	}
}

// Cos is Math.cos(x).
func Cos(x float64) float64 {
	if tooLarge(x) {
		return math.Cos(x)
	}
	switch y, rest, quarters := reduce(x); quarters & 3 {
	case 0:
		return cos(y, rest)
	case 1:
		return -sin(y, rest)
	case 2:
		return -cos(y, rest)
	default:
		return sin(y, rest)
	}
}

// Tan is Math.tan(x).
func Tan(x float64) float64 {
	if tooLarge(x) {
		return math.Tan(x)
	}
	y, rest, quarters := reduce(x)
	return tan(y, rest, quarters&1 != 0)
}

// tooLarge says of more than a hundred thousand turns, and of what is no
// number, that Go's functions have to do. They can differ in the last digit.
func tooLarge(x float64) bool { return !(math.Abs(x) < 1<<19*halfPi) }

// reduce takes quarters of a turn from x, so that an eighth at most is left.
func reduce(x float64) (y, rest float64, quarters int) {
	const (
		perRadian = 6.36619772367581382433e-01
		// A quarter of a turn, with 33, 66 and 99 bits, and what is missing then
		quarter1, quarter1Rest = 1.57079632673412561417e+00, 6.07710050650619224932e-11
		quarter2, quarter2Rest = 6.07710050630396597660e-11, 2.02226624879595063154e-21
		quarter3, quarter3Rest = 2.02226624871116645580e-21, 8.47842766036889956997e-32
	)
	t := math.Abs(x)
	switch size := high(t); {
	case size <= high(quarterPi):
		return x, 0, 0
	case size < high(3*quarterPi):
		quarters = 1
		z := t - quarter1
		less := quarter1Rest
		if size == high(halfPi) {
			z -= quarter2
			less = quarter2Rest
		}
		y = z - less
		rest = (z - y) - less
	default:
		quarters = int(float64(t*perRadian) + 0.5)
		n := float64(quarters)
		r := t - float64(n*quarter1)
		less := float64(n * quarter1Rest)
		y = r - less
		// lost is how many bits are gone because y is so much smaller than x.
		lost := func() int { return int(size>>20) - int(high(y)>>20&0x7ff) }
		if (quarters >= 32 || size == high(n*halfPi)) && lost() > 16 {
			t = r
			less = float64(n * quarter2)
			r = t - less
			less = float64(n*quarter2Rest) - ((t - r) - less)
			y = r - less
			if lost() > 49 {
				t = r
				less = float64(n * quarter3)
				r = t - less
				less = float64(n*quarter3Rest) - ((t - r) - less)
				y = r - less
			}
		}
		rest = (r - y) - less
	}
	if x < 0 {
		return -y, -rest, -quarters
	}
	return y, rest, quarters
}

// polynomial is c[0] + c[1]*x + c[2]*x*x and so on.
func polynomial(x float64, c ...float64) float64 {
	sum := c[len(c)-1]
	for i := len(c) - 2; i >= 0; i-- {
		sum = c[i] + float64(x*sum)
	}
	return sum
}

// sin is the sine of x + rest, an eighth of a turn at most.
func sin(x, rest float64) float64 {
	const s1 = -1.66666666666666324348e-01
	if math.Abs(x) < 0x1p-27 {
		return x
	}
	z := float64(x * x)
	cube := float64(z * x)
	r := polynomial(z, 8.33333333332248946124e-03, -1.98412698298579493134e-04, 2.75573137070700676789e-06, -2.50507602534068634195e-08, 1.58969099521155010221e-10)
	if rest == 0 {
		return x + float64(cube*(s1+float64(z*r)))
	}
	return x - ((float64(z*(float64(0.5*rest)-float64(cube*r))) - rest) - float64(cube*s1))
}

// cos is the cosine of x + rest, an eighth of a turn at most.
func cos(x, rest float64) float64 {
	size := high(math.Abs(x))
	if math.Abs(x) < 0x1p-27 {
		return 1
	}
	z := float64(x * x)
	r := polynomial(z, 4.16666666666666019037e-02, -1.38888888888741095749e-03, 2.48015872894767294178e-05, -2.75573143513906633035e-07, 2.08757232129817482790e-09, -1.13596475577881948265e-11)
	half, tail := float64(0.5*z), float64(z*float64(z*r))-float64(x*rest)
	if size < 0x3fd33333 { // 0.3
		return 1 - (half - tail)
	}
	first := 0.28125
	if size <= 0x3fe90000 { // 0.78125
		first = math.Float64frombits(uint64(size-0x00200000) << 32) // a quarter of x
	}
	return (1 - first) - ((half - first) - tail)
}

// tan is the tangent of x + rest, an eighth of a turn at most, or -1 divided by
// it.
func tan(x, rest float64, inverse bool) float64 {
	const t0 = 3.33333333333334091986e-01
	if math.Abs(x) < 0x1p-28 {
		if inverse {
			return inverseSum(x+rest, x, rest)
		}
		return x
	}
	negative := x < 0
	large := high(math.Abs(x)) >= 0x3fe59428 // 0.6744
	if large {
		if negative {
			x, rest = -x, -rest
		}
		x, rest = (quarterPi-x)+(quarterPiRest-rest), 0
	}
	z := float64(x * x)
	w := float64(z * z)
	r := polynomial(w, 1.33333333333201242699e-01, 2.18694882948595424599e-02, 3.59207910759131235356e-03, 5.88041240820264096874e-04, 7.81794442939557092300e-05, -1.85586374855275456654e-05)
	r += float64(z * polynomial(w, 5.39682539762260521377e-02, 8.86323982359930005737e-03, 1.45620945432529025516e-03, 2.46463134818469906812e-04, 7.14072491382608190305e-05, 2.59073051863633712884e-05))
	cube := float64(z * x)
	r = rest + float64(z*(float64(cube*r)+rest))
	r += float64(t0 * cube)
	w = x + r
	switch {
	case large:
		one := 1.0
		if inverse {
			one = -1
		}
		w = one - float64(2*(x-(float64(w*w)/(w+one)-r)))
		if negative {
			return -w
		}
		return w
	case inverse:
		return inverseSum(w, x, r)
	}
	return w
}

// inverseSum is -1 / (x + y). It gets the sum too.
func inverseSum(sum, x, y float64) float64 {
	z := firstHalf(sum)
	rest := y - (z - x)
	all := -1 / sum
	t := firstHalf(all)
	return t + float64(all*(1+float64(t*z)+float64(t*rest)))
}

// Asin is Math.asin(x).
func Asin(x float64) float64 {
	ax := math.Abs(x)
	switch {
	case !(ax <= 1):
		return math.NaN()
	case ax < 0x1p-27:
		return x
	case ax < 0.5:
		return x + float64(x*arcRatio(float64(x*x)))
	}
	t := float64((1 - ax) * 0.5)
	r, s := arcRatio(t), math.Sqrt(t)
	if high(ax) >= 0x3fef3333 { // 0.975
		t = halfPi - (float64(2*(s+float64(s*r))) - halfPiRest)
	} else {
		w := firstHalf(s)
		c := (t - float64(w*w)) / (s + w)
		p := float64(2*s*r) - (halfPiRest - float64(2*c))
		t = quarterPi - (p - (quarterPi - float64(2*w)))
	}
	return math.Copysign(t, x)
}

// Acos is Math.acos(x).
func Acos(x float64) float64 {
	switch ax := math.Abs(x); {
	case !(ax <= 1):
		return math.NaN()
	case ax < 0x1p-57:
		return halfPi
	case ax < 0.5:
		return halfPi - (x - (halfPiRest - float64(x*arcRatio(float64(x*x)))))
	case x < 0:
		z := float64((1 + x) * 0.5)
		s := math.Sqrt(z)
		return math.Pi - float64(2*(s+(float64(arcRatio(z)*s)-halfPiRest)))
	case x == 1:
		return 0
	}
	z := float64((1 - x) * 0.5)
	s := math.Sqrt(z)
	w := firstHalf(s)
	c := (z - float64(w*w)) / (s + w)
	return 2 * (w + (float64(arcRatio(z)*s) + c))
}

func arcRatio(t float64) float64 {
	p := float64(t * polynomial(t, 1.66666666666666657415e-01, -3.25565818622400915405e-01, 2.01212532134862925881e-01, -4.00555345006794114027e-02, 7.91534994289814532176e-04, 3.47933107596021167570e-05))
	return p / polynomial(t, 1, -2.40339491173441421878e+00, 2.02094576023350569471e+00, -6.88283971605453293030e-01, 7.70381505559019352791e-02)
}

// Atan is Math.atan(x).
func Atan(x float64) float64 {
	ax := math.Abs(x)
	var known, knownRest float64 // the arc tangent of a number near x
	t := x
	switch {
	case x != x, ax < 0x1p-27:
		return x
	case ax < 7./16:
	case ax < 11./16:
		known, knownRest = 4.63647609000806093515e-01, 2.26987774529616870924e-17
		t = (float64(2*ax) - 1) / (2 + ax)
	case ax < 19./16:
		known, knownRest = quarterPi, quarterPiRest
		t = (ax - 1) / (ax + 1)
	case ax < 39./16:
		known, knownRest = 9.82793723247329054082e-01, 1.39033110312309984516e-17
		t = (ax - 1.5) / (1 + float64(1.5*ax))
	default:
		known, knownRest = halfPi, halfPiRest
		t = -1 / ax
	}
	z := float64(t * t)
	w := float64(z * z)
	s := float64(z * polynomial(w, 3.33333333333329318027e-01, 1.42857142725034663711e-01, 9.09088713343650656196e-02, 6.66107313738753120669e-02, 4.97687799461593236017e-02, 1.62858201153657823623e-02))
	s += float64(w * polynomial(w, -1.99999999998764832476e-01, -1.11111104054623557880e-01, -7.69187620504482999495e-02, -5.83357013379057348645e-02, -3.65315727442169155270e-02))
	if known == 0 {
		return t - float64(t*s)
	}
	return math.Copysign(known-((float64(t*s)-knownRest)-t), x)
}

// Atan2 is Math.atan2(y, x).
func Atan2(y, x float64) float64 {
	const piRest = 1.2246467991473531772e-16
	if x != x || y != y || x == 0 || y == 0 || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return math.Atan2(y, x) // a part of a turn that nothing has to be worked out for
	}
	if x == 1 {
		return Atan(y)
	}
	var z float64
	switch k := int32(high(math.Abs(y))-high(math.Abs(x))) >> 20; {
	case k > 60:
		z = halfPi + 0.5*piRest
		if x < 0 {
			return math.Copysign(z, y)
		}
	case x > 0 || k >= -60:
		z = Atan(math.Abs(y / x))
	}
	if x < 0 {
		z = math.Pi - (z - piRest)
	}
	return math.Copysign(z, y)
}

// Hypot is Math.hypot(n...).
func Hypot(n ...float64) float64 {
	largest, none := 0.0, false
	for _, x := range n {
		if x = math.Abs(x); x != x {
			none = true
		} else {
			largest = max(largest, x)
		}
	}
	switch {
	case math.IsInf(largest, 1):
		return largest
	case none:
		return math.NaN()
	case largest == 0:
		return 0
	}
	// A sum by Kahan, which keeps what rounding takes away.
	sum, tooMuch := 0.0, 0.0
	for _, x := range n {
		x /= largest
		add := float64(x*x) - tooMuch
		next := sum + add
		tooMuch = (next - sum) - add
		sum = next
	}
	return math.Sqrt(sum) * largest
}

// firstHalf is f without the other half of its bits.
func firstHalf(f float64) float64 {
	return math.Float64frombits(math.Float64bits(f) &^ 0xffffffff)
}
