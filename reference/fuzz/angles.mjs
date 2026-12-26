// Math's functions for angles as V8 computes them on x64. On ARM the last bit is another one
// for up to one number in 100, because the compiler joins multiplications and additions there,
// and in few images that decides. With these functions a recording is the same everywhere.
//
// The algorithms are fdlibm's, as in internal/jsmath/angles.go, which explains the names:
//
// Copyright (C) 1993 by Sun Microsystems, Inc. All rights reserved.
//
// Developed at SunPro, a Sun Microsystems, Inc. business.
// Permission to use, copy, modify, and distribute this software is freely
// granted, provided that this notice is preserved.

const [halfPi, halfPiRest] = [1.5707963267948966, 6.123233995736766e-17]
const [quarterPi, quarterPiRest] = [7.85398163397448279e-1, 3.06161699786838301793e-17]

const float = new Float64Array(1)
const [low, high] = new Uint8Array(new Uint32Array([1]).buffer)[0] ? [0, 1] : [1, 0]
const bits = new Uint32Array(float.buffer)

/** The half of a number that has the exponent. */
function top(x) {
  float[0] = x
  return bits[high]
}

/** The number without the other half of its bits. */
function firstHalf(x) {
  float[0] = x
  bits[low] = 0
  return float[0]
}

/** c[0] + c[1] * x + c[2] * x * x and so on. */
const polynomial = (x, ...c) => c.reduceRight((sum, factor) => factor + x * sum)

/** Takes quarters of a turn from x, so that an eighth at most is left. */
function reduce(x) {
  const [quarter1, quarter1Rest] = [1.57079632673412561417, 6.07710050650619224932e-11]
  const [quarter2, quarter2Rest] = [6.0771005063039659766e-11, 2.02226624879595063154e-21]
  const [quarter3, quarter3Rest] = [2.0222662487111664558e-21, 8.47842766036889956997e-32]
  let t = Math.abs(x)
  const size = top(t)
  if (size <= top(quarterPi)) return [x, 0, 0]
  let y, rest
  let quarters = 1
  if (size < top(3 * quarterPi)) {
    const near = size === top(halfPi)
    const z = near ? t - quarter1 - quarter2 : t - quarter1
    const less = near ? quarter2Rest : quarter1Rest
    y = z - less
    rest = z - y - less
  } else {
    quarters = Math.trunc(t * 6.36619772367581382433e-1 + 0.5)
    let r = t - quarters * quarter1
    let less = quarters * quarter1Rest
    y = r - less
    const lost = () => (size >>> 20) - ((top(y) >>> 20) & 0x7ff)
    if ((quarters >= 32 || size === top(quarters * halfPi)) && lost() > 16) {
      t = r
      less = quarters * quarter2
      r = t - less
      less = quarters * quarter2Rest - (t - r - less)
      y = r - less
      if (lost() > 49) {
        t = r
        less = quarters * quarter3
        r = t - less
        less = quarters * quarter3Rest - (t - r - less)
        y = r - less
      }
    }
    rest = r - y - less
  }
  return x < 0 ? [-y, -rest, -quarters] : [y, rest, quarters]
}

function sine(x, rest) {
  const s1 = -1.66666666666666324348e-1
  if (Math.abs(x) < 2 ** -27) return x
  const z = x * x
  const cube = z * x
  const r = polynomial(z, 8.33333333332248946124e-3, -1.98412698298579493134e-4, 2.75573137070700676789e-6, -2.50507602534068634195e-8, 1.58969099521155010221e-10)
  return rest === 0 ? x + cube * (s1 + z * r) : x - (z * (0.5 * rest - cube * r) - rest - cube * s1)
}

function cosine(x, rest) {
  if (Math.abs(x) < 2 ** -27) return 1
  const size = top(Math.abs(x))
  const z = x * x
  const r = polynomial(z, 4.16666666666666019037e-2, -1.38888888888741095749e-3, 2.48015872894767294178e-5, -2.75573143513906633035e-7, 2.0875723212981748279e-9, -1.13596475577881948265e-11)
  const [half, tail] = [0.5 * z, z * (z * r) - x * rest]
  if (size < 0x3fd33333) return 1 - (half - tail)
  let first = 0.28125
  if (size <= 0x3fe90000) {
    bits[low] = 0
    bits[high] = size - 0x00200000
    first = float[0]
  }
  return 1 - first - (half - first - tail)
}

function tangent(x, rest, inverse) {
  if (Math.abs(x) < 2 ** -28) return inverse ? inverseSum(x + rest, x, rest) : x
  const negative = x < 0
  const large = top(Math.abs(x)) >= 0x3fe59428
  if (large) {
    if (negative) [x, rest] = [-x, -rest]
    ;[x, rest] = [quarterPi - x + (quarterPiRest - rest), 0]
  }
  const z = x * x
  let w = z * z
  let r = polynomial(w, 1.33333333333201242699e-1, 2.18694882948595424599e-2, 3.59207910759131235356e-3, 5.88041240820264096874e-4, 7.817944429395570923e-5, -1.85586374855275456654e-5)
  r += z * polynomial(w, 5.39682539762260521377e-2, 8.86323982359930005737e-3, 1.45620945432529025516e-3, 2.46463134818469906812e-4, 7.14072491382608190305e-5, 2.59073051863633712884e-5)
  const cube = z * x
  r = rest + z * (cube * r + rest)
  r += 3.33333333333334091986e-1 * cube
  w = x + r
  if (large) {
    const one = inverse ? -1 : 1
    w = one - 2 * (x - ((w * w) / (w + one) - r))
    return negative ? -w : w
  }
  return inverse ? inverseSum(w, x, r) : w
}

function inverseSum(sum, x, y) {
  const z = firstHalf(sum)
  const rest = y - (z - x)
  const all = -1 / sum
  const t = firstHalf(all)
  return t + all * (1 + t * z + t * rest)
}

function arcRatio(t) {
  const p = t * polynomial(t, 1.66666666666666657415e-1, -3.25565818622400915405e-1, 2.01212532134862925881e-1, -4.00555345006794114027e-2, 7.91534994289814532176e-4, 3.47933107596021167570e-5)
  return p / polynomial(t, 1, -2.40339491173441421878, 2.02094576023350569471, -6.88283971605453293030e-1, 7.70381505559019352791e-2)
}

const copySign = (x, sign) => (sign < 0 || Object.is(sign, -0) ? -x : x)
/** What reduce is no good for: more than a hundred thousand turns. */
const tooLarge = (x) => !(Math.abs(x) < 2 ** 19 * halfPi)

export const angles = {
  sin(x) {
    if (tooLarge(x)) return Math.sin(x)
    const [y, rest, quarters] = reduce(x)
    return [sine, cosine, (...a) => -sine(...a), (...a) => -cosine(...a)][quarters & 3](y, rest)
  },
  cos(x) {
    if (tooLarge(x)) return Math.cos(x)
    const [y, rest, quarters] = reduce(x)
    return [cosine, (...a) => -sine(...a), (...a) => -cosine(...a), sine][quarters & 3](y, rest)
  },
  tan(x) {
    if (tooLarge(x)) return Math.tan(x)
    const [y, rest, quarters] = reduce(x)
    return tangent(y, rest, (quarters & 1) !== 0)
  },
  asin(x) {
    const ax = Math.abs(x)
    if (!(ax <= 1)) return NaN
    if (ax < 2 ** -27) return +x
    if (ax < 0.5) return x + x * arcRatio(x * x)
    let t = (1 - ax) * 0.5
    const [r, s] = [arcRatio(t), Math.sqrt(t)]
    if (top(ax) >= 0x3fef3333) {
      t = halfPi - (2 * (s + s * r) - halfPiRest)
    } else {
      const w = firstHalf(s)
      const c = (t - w * w) / (s + w)
      const p = 2 * s * r - (halfPiRest - 2 * c)
      t = quarterPi - (p - (quarterPi - 2 * w))
    }
    return copySign(t, x)
  },
  acos(x) {
    const ax = Math.abs(x)
    if (!(ax <= 1)) return NaN
    if (ax < 2 ** -57) return halfPi
    if (ax < 0.5) return halfPi - (x - (halfPiRest - x * arcRatio(x * x)))
    if (x == 1) return 0
    const z = (1 - ax) * 0.5
    const s = Math.sqrt(z)
    if (x < 0) return Math.PI - 2 * (s + (arcRatio(z) * s - halfPiRest))
    const w = firstHalf(s)
    const c = (z - w * w) / (s + w)
    return 2 * (w + (arcRatio(z) * s + c))
  },
  atan(x) {
    const ax = Math.abs(x)
    if (!(ax >= 2 ** -27)) return +x
    let [known, knownRest, t] = [0, 0, +x]
    if (ax >= 39 / 16) [known, knownRest, t] = [halfPi, halfPiRest, -1 / ax]
    else if (ax >= 19 / 16) [known, knownRest, t] = [9.82793723247329054082e-1, 1.39033110312309984516e-17, (ax - 1.5) / (1 + 1.5 * ax)]
    else if (ax >= 11 / 16) [known, knownRest, t] = [quarterPi, quarterPiRest, (ax - 1) / (ax + 1)]
    else if (ax >= 7 / 16) [known, knownRest, t] = [4.63647609000806093515e-1, 2.26987774529616870924e-17, (2 * ax - 1) / (2 + ax)]
    const z = t * t
    const w = z * z
    let s = z * polynomial(w, 3.33333333333329318027e-1, 1.42857142725034663711e-1, 9.09088713343650656196e-2, 6.66107313738753120669e-2, 4.97687799461593236017e-2, 1.62858201153657823623e-2)
    s += w * polynomial(w, -1.99999999998764832476e-1, -1.1111110405462355788e-1, -7.69187620504482999495e-2, -5.83357013379057348645e-2, -3.6531572744216915527e-2)
    return known === 0 ? t - t * s : copySign(known - (t * s - knownRest - t), x)
  },
}
