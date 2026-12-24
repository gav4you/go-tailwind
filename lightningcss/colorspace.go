// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Go port of the colour spaces of lightningcss 1.0.0-alpha.72
// (src/values/color.rs): the conversions (CSS Color 4's sample code), gamut
// mapping and the interpolation of color-mix().
//
// The crate computes in f32, so everything here does too: constants are
// float32 before they are combined, and a product that is then added is
// converted explicitly, float32(x*y) + z, because Go may otherwise round the
// two steps once on ARM, which Rust never does. Doubling and halving count as
// products there. The crate takes powf, atan2f, sinf and cosf from the
// platform's C library; here they are the float64 functions rounded once,
// which is the value those functions approximate.

package lightningcss

import "math"

type colorSpace uint8

const (
	spaceRGB colorSpace = iota // r, g, b from 0 to 255
	spaceHSL
	spaceHWB
	spaceLAB
	spaceLCH
	spaceOKLAB
	spaceOKLCH
	spaceSRGB
	spaceSRGBLinear
	spaceDisplayP3
	spaceA98
	spaceProPhoto
	spaceRec2020
	spaceXYZd50
	spaceXYZd65
	spaceNone // no components, only an alpha
)

// spaceColor is a colour in one colour space: its three components, in the
// order of the space's channels, and its alpha. A missing component (the
// none keyword) is NaN.
type spaceColor struct {
	Space colorSpace
	C     [3]float32
	Alpha float32
}

func isNaN32(v float32) bool { return v != v }

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }

func sqrt32(v float32) float32 { return float32(math.Sqrt(float64(v))) }

func cbrt32(v float32) float32 { return float32(math.Cbrt(float64(v))) }

func pow32(v, e float32) float32 { return float32(math.Pow(float64(v), float64(e))) }

// mod32 is Rust's % on f32.
func mod32(a, b float32) float32 { return float32(math.Mod(float64(a), float64(b))) }

func cube32(v float32) float32 { return v * v * v }

const pi32 = float32(math.Pi)

// ---- conversions ----

type colorMatrix [9]float32

func (m *colorMatrix) mul(v [3]float32) [3]float32 {
	return [3]float32{
		float32(m[0]*v[0]) + float32(m[1]*v[1]) + float32(m[2]*v[2]),
		float32(m[3]*v[0]) + float32(m[4]*v[1]) + float32(m[5]*v[2]),
		float32(m[6]*v[0]) + float32(m[7]*v[1]) + float32(m[8]*v[2]),
	}
}

var (
	xyzD50ToD65 = colorMatrix{
		0.9554734527042182, -0.023098536874261423, 0.0632593086610217,
		-0.028369706963208136, 1.0099954580058226, 0.021041398966943008,
		0.012314001688319899, -0.020507696433477912, 1.3303659366080753,
	}
	xyzD65ToD50 = colorMatrix{
		1.0479298208405488, 0.022946793341019088, -0.05019222954313557,
		0.029627815688159344, 0.990434484573249, -0.01707382502938514,
		-0.009243058152591178, 0.015055144896577895, 0.7518742899580008,
	}
	xyzToSRGB = colorMatrix{
		3.2409699419045226, -1.537383177570094, -0.4986107602930034,
		-0.9692436362808796, 1.8759675015077202, 0.04155505740717559,
		0.05563007969699366, -0.20397695888897652, 1.0569715142428786,
	}
	srgbToXYZ = colorMatrix{
		0.41239079926595934, 0.357584339383878, 0.1804807884018343,
		0.21263900587151027, 0.715168678767756, 0.07219231536073371,
		0.01933081871559182, 0.11919477979462598, 0.9505321522496607,
	}
	lmsToXYZ = colorMatrix{
		1.2268798733741557, -0.5578149965554813, 0.28139105017721583,
		-0.04057576262431372, 1.1122868293970594, -0.07171106666151701,
		-0.07637294974672142, -0.4214933239627914, 1.5869240244272418,
	}
	oklabToLMS = colorMatrix{
		0.99999999845051981432, 0.39633779217376785678, 0.21580375806075880339,
		1.0000000088817607767, -0.1055613423236563494, -0.063854174771705903402,
		1.0000000546724109177, -0.089484182094965759684, -1.2914855378640917399,
	}
	xyzToLMS = colorMatrix{
		0.8190224432164319, 0.3619062562801221, -0.12887378261216414,
		0.0329836671980271, 0.9292868468965546, 0.03614466816999844,
		0.048177199566046255, 0.26423952494422764, 0.6335478258136937,
	}
	lmsToOKLAB = colorMatrix{
		0.2104542553, 0.7936177850, -0.0040720468,
		1.9779984951, -2.4285922050, 0.4505937099,
		0.0259040371, 0.7827717662, -0.8086757660,
	}
	xyzToP3 = colorMatrix{
		2.493496911941425, -0.9313836179191239, -0.40271078445071684,
		-0.8294889695615747, 1.7626640603183463, 0.023624685841943577,
		0.03584583024378447, -0.07617238926804182, 0.9568845240076872,
	}
	p3ToXYZ = colorMatrix{
		0.4865709486482162, 0.26566769316909306, 0.1982172852343625,
		0.2289745640697488, 0.6917385218365064, 0.079286914093745,
		0, 0.04511338185890264, 1.043944368900976,
	}
	a98ToXYZ = colorMatrix{
		0.5766690429101305, 0.1855582379065463, 0.1882286462349947,
		0.29734497525053605, 0.6273635662554661, 0.07529145849399788,
		0.02703136138641234, 0.07068885253582723, 0.9913375368376388,
	}
	xyzToA98 = colorMatrix{
		2.0415879038107465, -0.5650069742788596, -0.34473135077832956,
		-0.9692436362808795, 1.8759675015077202, 0.04155505740717557,
		0.013444280632031142, -0.11836239223101838, 1.0151749943912054,
	}
	proPhotoToXYZ = colorMatrix{
		0.7977604896723027, 0.13518583717574031, 0.0313493495815248,
		0.2880711282292934, 0.7118432178101014, 0.00008565396060525902,
		0, 0, 0.8251046025104601,
	}
	xyzToProPhoto = colorMatrix{
		1.3457989731028281, -0.25558010007997534, -0.05110628506753401,
		-0.5446224939028347, 1.5082327413132781, 0.02053603239147973,
		0, 0, 1.2119675456389454,
	}
	rec2020ToXYZ = colorMatrix{
		0.6369580483012914, 0.14461690358620832, 0.1688809751641721,
		0.2627002120112671, 0.6779980715188708, 0.05930171646986196,
		0, 0.028072693049087428, 1.060985057710791,
	}
	xyzToRec2020 = colorMatrix{
		1.7166511879712674, -0.35567078377639233, -0.25336628137365974,
		-0.6666843518324892, 1.6164812366349395, 0.01576854581391113,
		0.017639857445310783, -0.042770613257808524, 0.9421031212354738,
	}
)

// whiteD50 is the D50 reference white.
var whiteD50 = [3]float32{
	float32(0.3457) / float32(0.3585),
	1,
	(float32(1) - float32(0.3457) - float32(0.3585)) / float32(0.3585),
}

const (
	labKappa   = float32(24389) / float32(27)  // 29^3/3^3
	labEpsilon = float32(216) / float32(24389) // 6^3/29^3
)

func labToXYZ(c [3]float32) [3]float32 {
	f1 := (c[0] + 16) / 116
	f0 := c[1]/500 + f1
	f2 := f1 - c[2]/200
	inverse := func(f float32) float32 {
		if v := cube32(f); v > labEpsilon {
			return v
		}
		return (float32(116*f) - 16) / labKappa
	}
	y := c[0] / labKappa
	if c[0] > labKappa*labEpsilon {
		y = cube32((c[0] + 16) / 116)
	}
	return [3]float32{inverse(f0) * whiteD50[0], y * whiteD50[1], inverse(f2) * whiteD50[2]}
}

func xyzToLAB(c [3]float32) [3]float32 {
	f := func(v float32) float32 {
		if v > labEpsilon {
			return cbrt32(v)
		}
		return (float32(labKappa*v) + 16) / 116
	}
	f0, f1, f2 := f(c[0]/whiteD50[0]), f(c[1]/whiteD50[1]), f(c[2]/whiteD50[2])
	return [3]float32{float32(116*f1) - 16, 500 * (f0 - f1), 200 * (f1 - f2)}
}

func rectangularToPolar(c [3]float32) [3]float32 {
	h := float32(math.Atan2(float64(c[2]), float64(c[1]))) * 180 / pi32
	if h < 0 {
		h += 360
	}
	chroma := sqrt32(float32(c[1]*c[1]) + float32(c[2]*c[2]))
	return [3]float32{c[0], chroma, mod32(h, 360)}
}

func polarToRectangular(c [3]float32) [3]float32 {
	h := float64(c[2] * pi32 / 180)
	return [3]float32{c[0], c[1] * float32(math.Cos(h)), c[1] * float32(math.Sin(h))}
}

// mapComponents applies a transfer function to each component.
func mapComponents(c [3]float32, f func(float32) float32) [3]float32 {
	return [3]float32{f(c[0]), f(c[1]), f(c[2])}
}

func signOf(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}

// gammaSRGB and linearSRGB are the sRGB transfer functions; display-p3 has
// the same ones.
func gammaSRGB(v float32) float32 {
	if a := abs32(v); a > 0.0031308 {
		return signOf(v) * (float32(1.055*pow32(a, float32(1)/float32(2.4))) - 0.055)
	}
	return 12.92 * v
}

func linearSRGB(v float32) float32 {
	a := abs32(v)
	if a < 0.04045 {
		return v / 12.92
	}
	return signOf(v) * pow32((a+0.055)/1.055, 2.4)
}

func linearA98(v float32) float32 {
	return signOf(v) * pow32(abs32(v), float32(563)/float32(256))
}

func gammaA98(v float32) float32 {
	return signOf(v) * pow32(abs32(v), float32(256)/float32(563))
}

// linearProPhoto raises the signed value, as the crate does: a negative one
// outside the linear part becomes NaN.
func linearProPhoto(v float32) float32 {
	if abs32(v) <= float32(16)/float32(512) {
		return v / 16
	}
	return signOf(v) * pow32(v, 1.8)
}

func gammaProPhoto(v float32) float32 {
	if a := abs32(v); a >= float32(1)/float32(512) {
		return signOf(v) * pow32(a, float32(1)/float32(1.8))
	}
	return 16 * v
}

const (
	rec2020A = float32(1.09929682680944)
	rec2020B = float32(0.018053968510807)
)

func linearRec2020(v float32) float32 {
	a := abs32(v)
	if a < rec2020B*4.5 {
		return v / 4.5
	}
	return signOf(v) * pow32((a+rec2020A-1)/rec2020A, float32(1)/float32(0.45))
}

func gammaRec2020(v float32) float32 {
	if a := abs32(v); a > rec2020B {
		return signOf(v) * (float32(rec2020A*pow32(a, 0.45)) - (rec2020A - 1))
	}
	return 4.5 * v
}

func srgbToHSL(c [3]float32) [3]float32 {
	r, g, b := c[0], c[1], c[2]
	hi, lo := max(r, g, b), min(r, g, b)
	h, s, l := float32(math.NaN()), float32(0), float32((lo+hi)/2)
	if d := hi - lo; d != 0 {
		if l != 0 && l != 1 {
			s = (hi - l) / min(l, 1-l)
		}
		switch hi {
		case r:
			h = (g - b) / d
			if g < b {
				h += 6
			}
		case g:
			h = (b-r)/d + 2
		case b:
			h = (r-g)/d + 4
		}
		h *= 60
	}
	return [3]float32{h, s * 100, l * 100}
}

func hslToSRGB(c [3]float32) [3]float32 {
	h := (c[0] - float32(360*float32(math.Floor(float64(c[0]/360))))) / 360
	r, g, b := hslToRGB(h, c[1]/100, c[2]/100)
	return [3]float32{r, g, b}
}

func srgbToHWB(c [3]float32) [3]float32 {
	w, b := min(c[0], c[1], c[2]), 1-max(c[0], c[1], c[2])
	return [3]float32{srgbToHSL(c)[0], w * 100, b * 100}
}

func hwbToSRGB(c [3]float32) [3]float32 {
	w, b := c[1]/100, c[2]/100
	if w+b >= 1 {
		gray := w / (w + b)
		return [3]float32{gray, gray, gray}
	}
	x := 1 - w - b
	return mapComponents(hslToSRGB([3]float32{c[0], 100, 50}), func(v float32) float32 { return float32(v*x) + w })
}

// to converts c to another colour space, taking the crate's route: missing
// components become zero at every step.
func (c spaceColor) to(t colorSpace) spaceColor {
	if c.Space == t {
		return c
	}
	type route struct{ from, to colorSpace }
	r := route{c.Space, t}
	switch r {
	case route{spaceSRGB, spaceRGB}:
		return spaceColor{t, mapComponents(c.C, func(v float32) float32 { return v * 255 }), c.Alpha}
	case route{spaceRGB, spaceSRGB}:
		return spaceColor{t, mapComponents(c.C, func(v float32) float32 { return v / 255 }), c.Alpha}
	case route{spaceSRGB, spaceHSL}, route{spaceSRGB, spaceHWB}:
		c = c.resolve()
	default:
		c = c.resolveMissing()
	}
	var v [3]float32
	switch r {
	case route{spaceLAB, spaceLCH}, route{spaceOKLAB, spaceOKLCH}:
		v = rectangularToPolar(c.C)
	case route{spaceLCH, spaceLAB}, route{spaceOKLCH, spaceOKLAB}:
		v = polarToRectangular(c.C)
	case route{spaceLAB, spaceXYZd50}:
		v = labToXYZ(c.C)
	case route{spaceXYZd50, spaceLAB}:
		v = xyzToLAB(c.C)
	case route{spaceProPhoto, spaceXYZd50}:
		v = proPhotoToXYZ.mul(mapComponents(c.C, linearProPhoto))
	case route{spaceXYZd50, spaceProPhoto}:
		v = mapComponents(xyzToProPhoto.mul(c.C), gammaProPhoto)
	case route{spaceXYZd50, spaceXYZd65}:
		v = xyzD50ToD65.mul(c.C)
	case route{spaceXYZd65, spaceXYZd50}:
		v = xyzD65ToD50.mul(c.C)
	case route{spaceOKLAB, spaceXYZd65}:
		v = lmsToXYZ.mul(mapComponents(oklabToLMS.mul(c.C), cube32))
	case route{spaceXYZd65, spaceOKLAB}:
		v = lmsToOKLAB.mul(mapComponents(xyzToLMS.mul(c.C), cbrt32))
	case route{spaceSRGBLinear, spaceXYZd65}:
		v = srgbToXYZ.mul(c.C)
	case route{spaceXYZd65, spaceSRGBLinear}:
		v = xyzToSRGB.mul(c.C)
	case route{spaceDisplayP3, spaceXYZd65}:
		v = p3ToXYZ.mul(mapComponents(c.C, linearSRGB))
	case route{spaceXYZd65, spaceDisplayP3}:
		v = mapComponents(xyzToP3.mul(c.C), gammaSRGB)
	case route{spaceA98, spaceXYZd65}:
		v = a98ToXYZ.mul(mapComponents(c.C, linearA98))
	case route{spaceXYZd65, spaceA98}:
		v = mapComponents(xyzToA98.mul(c.C), gammaA98)
	case route{spaceRec2020, spaceXYZd65}:
		v = rec2020ToXYZ.mul(mapComponents(c.C, linearRec2020))
	case route{spaceXYZd65, spaceRec2020}:
		v = mapComponents(xyzToRec2020.mul(c.C), gammaRec2020)
	case route{spaceSRGB, spaceSRGBLinear}:
		v = mapComponents(c.C, linearSRGB)
	case route{spaceSRGBLinear, spaceSRGB}:
		v = mapComponents(c.C, gammaSRGB)
	case route{spaceSRGB, spaceHSL}:
		v = srgbToHSL(c.C)
	case route{spaceHSL, spaceSRGB}:
		v = hslToSRGB(c.C)
	case route{spaceSRGB, spaceHWB}:
		v = srgbToHWB(c.C)
	case route{spaceHWB, spaceSRGB}:
		v = hwbToSRGB(c.C)
	default:
		return c.to(conversionStep(c.Space, t)).to(t)
	}
	return spaceColor{t, v, c.Alpha}
}

// conversionStep is the space that a conversion with no direct formula goes
// through (the crate's via! list).
func conversionStep(from, to colorSpace) colorSpace {
	hue := func(s colorSpace) bool { return s == spaceHSL || s == spaceHWB }
	switch {
	case from == spaceRGB || to == spaceRGB || hue(from) && hue(to):
		return spaceSRGB
	case from != spaceXYZd65 && to != spaceXYZd65:
		return spaceXYZd65
	case from == spaceXYZd65:
		from = to
	}
	switch from {
	case spaceLCH:
		return spaceLAB
	case spaceOKLCH:
		return spaceOKLAB
	case spaceSRGB:
		return spaceSRGBLinear
	case spaceHSL, spaceHWB:
		return spaceSRGB
	}
	return spaceXYZd50 // lab, prophoto-rgb
}

// ---- gamut mapping ----

// resolveMissing replaces the missing components with zero.
func (c spaceColor) resolveMissing() spaceColor {
	for i, v := range c.C {
		if isNaN32(v) {
			c.C[i] = 0
		}
	}
	if isNaN32(c.Alpha) {
		c.Alpha = 0
	}
	return c
}

// resolve replaces the missing components with zero and maps the colour into
// the gamut of its space.
func (c spaceColor) resolve() spaceColor {
	c = c.resolveMissing()
	if !c.inGamut() {
		c = c.mapGamut()
	}
	return c
}

// gamut returns the upper bound of the components that are bounded (their
// lower bound is 0) and the index of the first of them. ok is false for the
// spaces without bounds.
func (s colorSpace) gamut() (first int, bound float32, ok bool) {
	switch s {
	case spaceRGB:
		return 0, 255, true
	case spaceHSL, spaceHWB:
		return 1, 100, true
	case spaceSRGB, spaceSRGBLinear, spaceDisplayP3, spaceA98, spaceProPhoto, spaceRec2020:
		return 0, 1, true
	}
	return 0, 0, false
}

func (c spaceColor) inGamut() bool {
	first, bound, ok := c.Space.gamut()
	if !ok {
		return true
	}
	for _, v := range c.C[first:] {
		if !(v >= 0 && v <= bound) {
			return false
		}
	}
	return true
}

func (c spaceColor) clip() spaceColor {
	first, bound, ok := c.Space.gamut()
	if !ok {
		return c
	}
	for i := first; i < len(c.C); i++ {
		c.C[i] = clamp32(c.C[i], 0, bound)
	}
	if first == 1 {
		c.C[0] = mod32(c.C[0], 360)
	}
	c.Alpha = clamp32(c.Alpha, 0, 1)
	return c
}

// deltaEOK is the distance of two colours in OKLab.
func deltaEOK(a, b spaceColor) float32 {
	x, y := a.to(spaceOKLAB).C, b.to(spaceOKLAB).C
	dl, da, db := x[0]-y[0], x[1]-y[1], x[2]-y[2]
	return sqrt32(float32(dl*dl) + float32(da*da) + float32(db*db))
}

// mapGamut is CSS Color 4's binary search in OKLCH: it reduces the chroma
// until the clipped colour is not noticeably different.
func (c spaceColor) mapGamut() spaceColor {
	const (
		jnd     = float32(0.02)
		epsilon = float32(0.00001)
	)
	cur := c.to(spaceOKLCH)
	if l := cur.C[0]; abs32(l-1) < epsilon || l > 1 {
		return spaceColor{spaceOKLCH, [3]float32{1, 0, 0}, cur.Alpha}.to(c.Space)
	} else if l < epsilon {
		return spaceColor{spaceOKLCH, [3]float32{0, 0, 0}, cur.Alpha}.to(c.Space)
	}
	lo, hi := float32(0), cur.C[1]
	for hi-lo > epsilon {
		chroma := (lo + hi) / 2
		cur.C[1] = chroma
		converted := cur.to(c.Space)
		if converted.inGamut() {
			lo = chroma
			continue
		}
		clipped := converted.clip()
		if deltaEOK(clipped, cur) < jnd {
			return clipped
		}
		hi = chroma
	}
	return cur.to(c.Space)
}

// ---- interpolation ----

// hueMethod is HueInterpolationMethod.
type hueMethod uint8

const (
	hueShorter hueMethod = iota
	hueLonger
	hueIncreasing
	hueDecreasing
	hueSpecified
)

// hueIndex is the position of the hue component, or -1.
func (s colorSpace) hueIndex() int {
	switch s {
	case spaceHSL, spaceHWB:
		return 0
	case spaceLCH, spaceOKLCH:
		return 2
	}
	return -1
}

// mixColors is the computation of CssColor::interpolate: the part p1 of a and
// the part p2 of b, mixed in the space t.
func mixColors(a, b spaceColor, p1, p2 float32, t colorSpace, method hueMethod) spaceColor {
	convert := func(c spaceColor) spaceColor {
		if c.Space == t {
			return c
		}
		c = c.to(t)
		if !c.inGamut() {
			c = c.mapGamut()
		}
		c.adjustPowerless()
		return c
	}
	a, b = convert(a), convert(b)
	a.fillMissing(b)
	b.fillMissing(a)
	if i := t.hueIndex(); i >= 0 {
		method.adjust(&a.C[i], &b.C[i])
	}
	a.premultiply()
	b.premultiply()

	alphaMultiplier := p1 + p2
	if alphaMultiplier != 1 {
		p1, p2 = p1/alphaMultiplier, p2/alphaMultiplier
		if alphaMultiplier > 1 {
			alphaMultiplier = 1
		}
	}
	mix := func(x, y float32) float32 { return float32(x*p1) + float32(y*p2) }
	r := spaceColor{Space: t, Alpha: mix(a.Alpha, b.Alpha)}
	for i := range r.C {
		r.C[i] = mix(a.C[i], b.C[i])
	}
	r.unpremultiply(alphaMultiplier)
	return r
}

// adjustPowerless makes the components that have no effect missing.
func (c *spaceColor) adjustPowerless() {
	zero := func(v float32) bool { return abs32(v) < epsilon32 }
	nan := float32(math.NaN())
	switch c.Space {
	case spaceLAB, spaceOKLAB:
		if zero(c.C[0]) {
			c.C[1], c.C[2] = nan, nan
		}
	case spaceLCH, spaceOKLCH:
		if zero(c.C[1]) {
			c.C[2] = nan
		}
		if zero(c.C[0]) {
			c.C[1], c.C[2] = nan, nan
		}
	case spaceHSL:
		if zero(c.C[1]) {
			c.C[0] = nan
		}
		if zero(c.C[2]) || zero(c.C[2]-100) {
			c.C[0], c.C[1] = nan, nan
		}
	case spaceHWB:
		if zero(c.C[1] + c.C[2] - 100) {
			c.C[0] = nan
		}
	}
}

// epsilon32 is f32::EPSILON.
const epsilon32 = float32(1.1920929e-7)

// fillMissing takes c's missing components from o.
func (c *spaceColor) fillMissing(o spaceColor) {
	for i, v := range c.C {
		if isNaN32(v) {
			c.C[i] = o.C[i]
		}
	}
	if isNaN32(c.Alpha) {
		c.Alpha = o.Alpha
	}
}

// adjust is HueInterpolationMethod::interpolate.
func (m hueMethod) adjust(a, b *float32) {
	if m == hueSpecified {
		return
	}
	*a = mod32(mod32(*a, 360)+360, 360)
	*b = mod32(mod32(*b, 360)+360, 360)
	d := *b - *a
	switch m {
	case hueShorter:
		if d > 180 {
			*a += 360
		} else if d < -180 {
			*b += 360
		}
	case hueLonger:
		if 0 < d && d < 180 {
			*a += 360
		} else if -180 < d && d < 0 {
			*b += 360
		}
	case hueIncreasing:
		if *b < *a {
			*b += 360
		}
	case hueDecreasing:
		if *a < *b {
			*a += 360
		}
	}
}

func (c *spaceColor) premultiply() {
	if isNaN32(c.Alpha) {
		return
	}
	hue := c.Space.hueIndex()
	for i := range c.C {
		if i != hue {
			c.C[i] *= c.Alpha
		}
	}
}

// unpremultiply also applies color-mix()'s alpha multiplier. A space with a
// hue divides even by a zero alpha.
func (c *spaceColor) unpremultiply(alphaMultiplier float32) {
	hue := c.Space.hueIndex()
	if hue >= 0 {
		c.C[hue] = mod32(c.C[hue], 360)
	}
	if isNaN32(c.Alpha) || hue < 0 && c.Alpha == 0 {
		return
	}
	for i := range c.C {
		if i != hue {
			c.C[i] /= c.Alpha
		}
	}
	c.Alpha *= alphaMultiplier
}
