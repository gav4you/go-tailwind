package jsmath

import "math"

// Exp, Log, Log2 and Log10 are JavaScript's functions as V8 (Node) computes them, with
// the algorithms of fdlibm, like those for angles. See Sin.

const (
	ln2     = 6.93147180369123816490e-01
	ln2Rest = 1.90821492927058770002e-10
)

// Exp is Math.exp(x).
func Exp(x float64) float64 {
	switch {
	case x != x:
		return x
	case x > 7.09782712893383973096e+02:
		return math.Inf(1)
	case x < -7.45133219101941108420e+02:
		return 0
	case x == 1:
		return math.E
	case math.Abs(x) < 0x1p-28:
		return 1 + x
	}
	// x becomes what is left without k * ln 2.
	k, start, rest := 0, x, 0.0
	if size := high(math.Abs(x)); size > 0x3fd62e42 {
		if k = int(math.Copysign(1, x)); size >= 0x3ff0a2b2 {
			k = int(float64(1.44269504088896338700e+00*x) + math.Copysign(0.5, x))
		}
		start, rest = x-float64(float64(k)*ln2), float64(float64(k)*ln2Rest)
		x = start - rest
	}
	t := float64(x * x)
	c := x - float64(t*polynomial(t, 1.66666666666666019037e-01, -2.77777777770155933842e-03, 6.61375632143793436117e-05, -1.65339022054652515390e-06, 4.13813679705723846039e-08))
	if k == 0 {
		return 1 - (float64(x*c)/(c-2) - x)
	}
	return math.Ldexp(1-((rest-float64(x*c)/(2-c))-start), k)
}

// Log is Math.log(x).
func Log(x float64) float64 {
	if !(x > 0) || math.IsInf(x, 1) {
		return math.Log(x)
	}
	f, k, digits := nearOne(x)
	log, rest := float64(k*ln2), float64(k*ln2Rest)
	if f >= -0x1p-20 && f < 0x1p-20 {
		if f == 0 {
			return log + rest
		}
		r := float64(float64(f*f) * (0.5 - float64(0.33333333333333333*f)))
		return log - ((r - rest) - f)
	}
	s, r := logSeries(f)
	if digits < 0x6147a || digits > 0x6b851 {
		return log - ((float64(s*(f-r)) - rest) - f)
	}
	half := float64(float64(0.5*f) * f)
	return log - ((half - (float64(s*(half+r)) + rest)) - f)
}

// Log2 is Math.log2(x).
func Log2(x float64) float64 {
	if !(x > 0) || math.IsInf(x, 1) || x == 1 {
		return math.Log2(x)
	}
	const (
		inverse     = 1.44269504072144627571e+00 // of ln 2
		inverseRest = 1.67517131648865118353e-10
	)
	f, k, _ := nearOne(x)
	half := float64(float64(0.5*f) * f)
	s, r := logSeries(f)
	log := firstHalf(f - half)
	rest := (f - log) - half + float64(s*(half+r))
	rest = float64((rest+log)*inverseRest) + float64(rest*inverse)
	log = float64(log * inverse)
	sum := k + log
	return rest + ((k - sum) + log) + sum
}

// Log10 is Math.log10(x).
func Log10(x float64) float64 {
	if !(x > 0) || math.IsInf(x, 1) || x == 1 {
		return math.Log10(x)
	}
	fraction, exponent := math.Frexp(x)
	fraction, exponent = 2*fraction, exponent-1
	if exponent < 0 {
		fraction, exponent = fraction/2, exponent+1
	}
	k := float64(exponent)
	z := float64(k*3.69423907715893078616e-13) + float64(4.34294481903251816668e-01*Log(fraction))
	return z + float64(k*3.01029995663611771306e-01)
}

// nearOne splits x into 2**k * (1+f), with 1+f from the square root of a half to that of
// 2. digits are the first of x.
func nearOne(x float64) (f, k float64, digits uint32) {
	fraction, exponent := math.Frexp(x) // from a half to 1
	digits = high(fraction) & 0xfffff
	if digits < 0x6a09c {
		fraction, exponent = 2*fraction, exponent-1
	}
	return fraction - 1, float64(exponent), digits
}

// logSeries is what the logarithm of 1+f is made of.
func logSeries(f float64) (s, r float64) {
	s = f / (2 + f)
	z := float64(s * s)
	w := float64(z * z)
	even := float64(w * polynomial(w, 3.999999999940941908e-01, 2.222219843214978396e-01, 1.531383769920937332e-01))
	odd := float64(z * polynomial(w, 6.666666666666735130e-01, 2.857142874366239149e-01, 1.818357216161805012e-01, 1.479819860511658591e-01))
	return s, odd + even
}
