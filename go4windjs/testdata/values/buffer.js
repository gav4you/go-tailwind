// Node's class Buffer: each property is compared with Node's value
// (reference/make-config-fixtures.cjs).
const { createHash } = require('crypto')

const attempt = (f) => { try { return f() } catch (e) { return [e.name, e.code] } }
const list = (b) => Array.from(b)
const letters = () => Buffer.from('abcé')
const zeros = () => Buffer.alloc(9)
const encodings = ['utf8', 'latin1', 'ascii', 'hex', 'base64', 'base64url', 'utf16le']
const digest = createHash('sha256').update('go4wind').digest()

const numbers = {
  UInt8: 200, Int8: -100, UInt16LE: 40000, Uint16BE: 40000, Int16LE: -30000, Int16BE: -30000, UInt32LE: 4e9, Uint32BE: 4e9, Int32LE: -2e9, Int32BE: -2e9,
  FloatLE: 1.1, FloatBE: -Infinity, DoubleLE: 1.1, DoubleBE: NaN, BigInt64LE: -5n, BigInt64BE: 2n ** 62n, BigUInt64LE: 2n ** 64n - 1n, BigUint64BE: 7n,
}

module.exports = {
  part: [digest.slice(0, 4).toString('hex'), digest.subarray(-3).toString('base64'), digest.slice(2, -29).length, digest.readUInt32BE(0) % 360, letters().slice(1).toString(), letters().slice('1', NaN).length, letters().subarray(9).length, Buffer.isBuffer(letters().slice(1))],
  shared: (() => { const b = letters(), copy = Buffer.from(b); b.slice(1, 3).fill('z'); b.subarray(3)[0] = 33; return [b.toString('latin1'), copy.toString(), list(new Uint8Array(b.buffer, b.byteOffset, 2))] })(),
  from: [Buffer.from('é').toString('hex'), Buffer.from(letters()).toString(), Buffer.from(new Uint8Array([104, 105])).toString(), Buffer.from([1.7, -1, '7', 'x', null, 256]), Buffer.from(new Uint16Array([1, 256, 257])), Buffer.from({ type: 'Buffer', data: [1, 2] }), Buffer.from({ length: 2, 0: 5, 1: 300 }), Buffer.from({ length: 'a' }), Buffer.from(new String('boxed')).toString(), Buffer.from({ [Symbol.toPrimitive]: () => 'own' }).toString()],
  view: (() => { const b = new Uint8Array([1, 2, 3, 4]).buffer; return [Buffer.from(b, 1), Buffer.from(b, 1, 2), Buffer.from(b, 2, -1), attempt(() => Buffer.from(b, 5)), attempt(() => Buffer.from(b, 1, 4))] })(),
  wrong: [5, null, undefined, {}, true, () => 1].map((v) => attempt(() => Buffer.from(v))).concat([attempt(() => Buffer.from('a', 'nope')), attempt(() => letters().toString('nope')), attempt(() => Buffer.prototype.toString.call({}))[0]]),
  old: [new Buffer('hé').toString('hex'), Buffer('6869', 'hex').toString(), new Buffer(2), attempt(() => new Buffer(2, 'hex'))],
  encodings: encodings.map((name) => [Buffer.from('aé✓', name).toString('hex'), Buffer.from('61c3a9e29c9361', 'hex').toString(name), Buffer.byteLength('aGk=', name), Buffer.isEncoding(name.toUpperCase())]),
  names: ['UTF-8', 'binary', 'ucs2', 'UCS-2', 'utf-16le', 'nope', '', 5, undefined].map((name) => [Buffer.isEncoding(name), attempt(() => Buffer.from('ab').toString(name))]),
  hex: ['6', 'abxx', '61 62', 'AbCd1'].map((s) => Buffer.from(s, 'hex')),
  base64: ['aGk', 'a-_/+A', 'ab=cd', '=ab', 'YWJjZ', ' Y\nW%Jj', 'YéWJj'].map((s) => [Buffer.from(s, 'base64'), Buffer.byteLength(s, 'base64')]),
  characters: [Buffer.from('a\ud83dz'), Buffer.from([0xf0, 0x9f, 0x98, 0x80, 0xf0, 0x9f, 97, 0xc3]).toString(), Buffer.from([97, 0, 0, 216, 98]).toString('utf16le').length, Buffer.from('😀').toString('utf8', 1, 3)],
  range: [[1], [1, 3], [-2, 2], [3, 1], ['1', '2'], [1.9, 3.9], [NaN, NaN], [0, Infinity], [9]].map(([from, to]) => letters().toString('latin1', from, to)),
  text: [`${letters()}`, letters() + '!', String(letters()), letters().toLocaleString(), JSON.stringify({ b: letters() })],
  list: [[...letters()], list(letters().entries()), letters().length, letters()[1], letters()[9] === undefined, Object.keys(letters()), letters().at(-1), letters().join('-')],
  species: [letters().map((x) => x + 1), letters().filter((x) => x > 98), Buffer.of(3, 1, 2).sort(), Buffer.of(3, 1, 2).reverse()].map((b) => [Buffer.isBuffer(b), b]),
  class: [letters() instanceof Uint8Array, letters() instanceof Buffer, letters().constructor === Buffer, Buffer.name, Object.getPrototypeOf(Buffer) === Uint8Array, Buffer.isBuffer(new Uint8Array(1)), Buffer.isBuffer('a'), ArrayBuffer.isView(letters()), Object.prototype.toString.call(letters())],
  alloc: [Buffer.alloc(3), Buffer.alloc(5, 'ab').toString(), Buffer.alloc(3, 300), Buffer.alloc(4, 'YWI=', 'base64').toString(), Buffer.alloc(2, letters()), Buffer.allocUnsafe(3).length, attempt(() => Buffer.alloc('3')), attempt(() => Buffer.alloc(-1)), attempt(() => Buffer.alloc(2, 'x', 'nope'))],
  concat: [Buffer.concat([letters(), new Uint8Array([33]), Buffer.alloc(0)]).toString(), Buffer.concat([letters()], 2).toString(), Buffer.concat([letters()], 7), Buffer.concat([]).length, attempt(() => Buffer.concat('ab')), attempt(() => Buffer.concat([letters(), 'x']))],
  compare: [Buffer.compare(letters(), Buffer.from('b')), Buffer.compare(letters(), letters()), letters().equals(new Uint8Array(letters())), letters().compare(Buffer.from('zabc'), 1), letters().compare(Buffer.from('bc'), 0, 2, 1, 3), letters().compare(Buffer.from('bc'), 5), attempt(() => letters().equals('abcé')), attempt(() => letters().compare(letters(), 0, 99))],
  copy: (() => { const to = zeros(); return [letters().copy(to), letters().copy(to, 6), letters().copy(to, 4, 1, 3), letters().copy(to, 99), list(to), attempt(() => letters().copy(to, -1)), attempt(() => letters().copy('x'))] })(),
  fill: [['x'], ['ab', 1], ['ab', 1, 4], ['6162', 'hex'], ['6162', 2, 'hex'], [''], [257], [-1], [true], [Buffer.from('xy'), 3], [1, 99], ['x', undefined, 2]].map((args) => list(zeros().fill(...args))).concat([[1, 1.5], [1, 0, 99], ['zz', 'hex'], [Buffer.alloc(0)], ['x', 0, 1, 'nope']].map((args) => attempt(() => zeros().fill(...args)))),
  write: [['héé'], ['héé', 7], ['hé', 1, 2], ['6162', 'hex'], ['6162', 3, 'hex'], ['6162', 3, 1, 'hex'], ['ab', 7, 'utf16le'], ['a', undefined, 1, 'hex'], [5], ['a', 10], ['a', 0, 10], ['a', 0, 'nope']].map((args) => { const b = zeros(); return [attempt(() => b.write(...args)), list(b)] }),
  find: (() => {
    const b = Buffer.from('abcabcé')
    return [['c'], ['c', 3], ['c', -4], ['c', '3', 'latin1'], [98], [98 + 256], ['bc', 2], ['é'], ['x'], ['', 3], ['', 99], ['6263', 'hex'], ['6263', 2, 'hex'], [Buffer.from('ca')], [new Uint8Array([97]), 1], ['c', NaN], ['c', null], ['a', 99], ['a', -99]]
      .map((args) => [attempt(() => b.indexOf(...args)), attempt(() => b.lastIndexOf(...args)), attempt(() => b.includes(...args))]).concat([[attempt(() => b.indexOf({}))]])
  })(),
  find16: [0, 1, 2, 3, 5, -4, -3].map((at) => { const b = Buffer.from('abab', 'utf16le'); return [b.indexOf('a', at, 'utf16le'), b.lastIndexOf('a', at, 'ucs2'), Buffer.from([1, 97, 0, 97, 0]).indexOf('a', at, 'utf16le')] }),
  odd16: [-1, -2, -3, -5, 1].map((at) => { const b = Buffer.from([97, 0, 97, 0, 97]); return [b.indexOf(Buffer.from([97, 0]), at, 'utf16le'), b.lastIndexOf(Buffer.from([97, 0]), at, 'utf16le'), b.lastIndexOf('a', at, 'utf16le'), b.indexOf(Buffer.alloc(0), at, 'utf16le')] }),
  swap: [Buffer.from('0102030405060708', 'hex').swap16().toString('hex'), Buffer.from('0102030405060708', 'hex').swap32().toString('hex'), Buffer.from('0102030405060708', 'hex').swap64().toString('hex'), attempt(() => Buffer.alloc(3).swap16())],
  numbers: Object.entries(numbers).map(([name, n]) => { const b = zeros(); return [name, b[`write${name}`](n, 1), b.toString('hex'), String(b[`read${name}`](1)), String(b[`read${name}`]()), attempt(() => b[`read${name}`](9)), attempt(() => b[`write${name}`](n, -1))] }),
  sizes: [1, 2, 3, 4, 5, 6].map((size) => { const b = zeros(), high = 2 ** (8 * size - 1); return [b.writeUIntLE(high, 0, size), b.readUIntBE(0, size), b.readIntLE(0, size), b.writeIntBE(-high, 2, size), b.readIntBE(2, size), b.readUintLE(2, size), b.toString('hex')] }),
  halves: [['writeIntLE', 5], ['writeIntBE', 6], ['writeIntLE', 4]].map(([name, size]) => { const b = zeros(); b[name](-0.5, 0, size); return b.toString('hex') }),
  bounds: [() => zeros().writeUInt8(256), () => zeros().writeUInt8(256, '1'), () => zeros().writeInt8(-129), () => zeros().writeUInt16LE(-1), () => zeros().readUInt8(1.5), () => zeros().readUInt8('1'), () => zeros().readUIntLE(0, 7), () => zeros().readIntBE(0), () => zeros().readUIntBE(), () => Buffer.alloc(1).readInt32LE(), () => zeros().writeBigInt64LE(5), () => zeros().writeBigUInt64LE(-1n)].map(attempt),
  decoder: [new TextDecoder().decode(letters()), new TextDecoder('utf-16le').decode(Buffer.from('é✓', 'utf16le')), new TextDecoder('UTF-16LE').decode(new Uint8Array([97, 0, 0, 216, 98])), new TextDecoder('latin1').decode(new Uint8Array([128, 233])), new TextDecoder().decode(new Uint8Array([239, 187, 191, 97, 255])), new TextDecoder('utf-8', { ignoreBOM: true }).decode(new Uint8Array([239, 187, 191])).length, attempt(() => new TextDecoder('utf-8', { fatal: true }).decode(new Uint8Array([255]))), new TextDecoder().decode(new Uint16Array([24930]).buffer), new TextDecoder().encoding, list(new TextEncoder().encode('é'))],
}
