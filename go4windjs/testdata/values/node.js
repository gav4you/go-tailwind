// What Node's modules give a config: each property is compared with Node's
// value (reference/make-config-fixtures.cjs).
const fs = require('fs')
const path = require('node:path')
const url = require('url')
const util = require('util')
const os = require('os')
const { createRequire } = require('module')
const EventEmitter = require('events')
const assert = require('assert')
const crypto = require('crypto')
const stream = require('stream')

const files = path.join(__dirname, 'files')
const relative = (p) => path.relative(__dirname, p).split(path.sep).join('/')
// attempt is the value of f, or what it throws.
const attempt = (f) => { try { return f() } catch (e) { return [e.name, e.code || e.message] } }

class Counter extends EventEmitter {
  count = 0
  constructor() {
    super()
    this.on('add', (n) => { this.count += n }).once('add', () => { this.count += 100 })
  }
}
class Upper extends stream.Transform {}
function Old() { EventEmitter.call(this) }
util.inherits(Old, EventEmitter)

module.exports = {
  read: [fs.readFileSync(path.join(files, 'text.txt'), 'utf8'), fs.readFileSync(path.join(files, 'text.txt'), { encoding: 'latin1' }), fs.readFileSync(url.pathToFileURL(path.join(files, 'text.txt')), 'hex'), fs.readFileSync(new URL('files/text.txt', url.pathToFileURL(__filename))).length],
  image: `data:image/svg+xml;base64,${fs.readFileSync(path.join(files, 'icon.svg')).toString('base64')}`,
  list: [fs.readdirSync(files), fs.readdirSync(files, { withFileTypes: true }).map((d) => [d.name, d.isDirectory(), d.isFile(), d.isSymbolicLink(), d.isFIFO()]), fs.readdirSync(files, { recursive: true }), fs.readdirSync(files + '/', { recursive: true, withFileTypes: true }).map((d) => [d.name, relative(d.parentPath)])],
  stat: [fs.statSync(files).isDirectory(), fs.statSync(path.join(files, 'text.txt')).size, fs.lstatSync(__filename).isFile(), fs.statSync(__filename).mtime instanceof Date, fs.statSync('no such file', { throwIfNoEntry: false }) === undefined],
  exists: [fs.existsSync(files), fs.existsSync(path.join(files, 'nothing')), fs.existsSync(undefined), fs.existsSync(url.pathToFileURL(files))],
  missing: ['no such file', 'what?'].flatMap((file) => ['readFileSync', 'statSync', 'readdirSync', 'realpathSync'].map((name) => attempt(() => fs[name](file)))), // Windows refuses the second name
  open: (() => {
    const fd = fs.openSync(path.join(files, 'text.txt'), 'r'), b = Buffer.alloc(12, '.')
    const read = [fs.readSync(fd, b, 0, 3, 1), fs.readSync(fd, b, 3, 2), fs.readSync(fd, b, { offset: 5, length: 1 }), fs.readSync(fd, b, 6, 1, null), fs.readSync(fd, b, 7, 5, 999), b.toString('hex')]
    const log = [typeof fd, read, fs.fstatSync(fd).size, fs.readFileSync(fd, 'hex'), fs.readSync(fd, b), fs.closeSync(fd)]
    return log.concat([() => fs.readSync(fd, b), () => fs.closeSync(fd), () => fs.closeSync('x'), () => fs.openSync('no such file'), () => fs.readFileSync(999)].map(attempt))
  })(),
  access: [fs.accessSync(files), fs.accessSync(__filename, fs.constants.R_OK), attempt(() => fs.accessSync('no such file')), attempt(() => fs.accessSync(__filename, 'r'))],
  navigator: [typeof navigator, navigator.userAgent.replace(/\d+/, 'N'), /iPad|iPhone/.test(navigator.userAgent), navigator.hardwareConcurrency > 0, typeof navigator.platform, navigator.language === navigator.languages[0], 'navigator' in globalThis, typeof Navigator, navigator.product],
  program: [path.isAbsolute(process.execPath), fs.existsSync(process.execPath), process.release.name, process.argv0, process.exitCode, Array.isArray(require('module').globalPaths), os.type() === { darwin: 'Darwin', linux: 'Linux', win32: 'Windows_NT' }[process.platform]],
  real: relative(fs.realpathSync(path.join(files, 'sub', '..', 'text.txt'))),
  path: [path.basename(__filename), path.extname('a.config.ts'), relative(path.resolve(__dirname, 'files', '../x')), path.posix.join('a', '..', '..', 'b'), path.parse('/a/b.c').name, path.isAbsolute(__dirname)],
  url: [url.fileURLToPath(url.pathToFileURL(__filename)) === __filename, new URL('../b?c=1#d', 'https://user:pw@example.com:8080/x/y/z').href, new URL('https://example.com').pathname, JSON.stringify({ u: new URL('https://example.com/a b') }), attempt(() => new URL('nothing'))],
  parts: (({ protocol, username, password, host, hostname, port, pathname, search, hash, origin }) => ({ protocol, username, password, host, hostname, port, pathname, search, hash, origin }))(new URL('https://user:pw@example.com:8080/x/y?c=1#d')),
  require: [relative(require.resolve('./files/sub/data')), createRequire(__filename)('./files/sub/data.json').a, createRequire(url.pathToFileURL(files + '/x.js'))('./sub/data.json').a, attempt(() => require('./no/such/file')), attempt(() => require(5)), require.resolve('fs'), module.exports === exports, typeof module.id, relative(module.filename)],
  buffer: [Buffer.from('é').toString('hex'), Buffer.from('w6k=', 'base64').toString(), Buffer.from('w6k', 'base64url').toString('latin1'), Buffer.from([104, 105]).toString('utf-8'), Buffer.isBuffer(Buffer.from('')), Buffer.isBuffer('x'), Buffer.byteLength('é'), Buffer.from('a+/b').toString('base64url'), Buffer.from('ab')[1], Buffer.from('ab').length],
  base64: [btoa('hé'), atob('aOk='), attempt(() => btoa('✓'))[0] !== undefined],
  clone: structuredClone({ a: [1, { b: 2 }], d: new Date(0), r: /x/g.source }),
  formats: [util.format('%s %s %s %s %s', 5n, -0, Symbol('a'), new Date(0), /a/g), util.format('%d %d %i %i %f %f', '12px', '1e3', '12.7px', 5n, '1.5rem', 'x'), util.format('%d %% %s', null, 'a', 'b'), path.format({ name: 'a', ext: 'b' }), path.format({ dir: 'x', name: 'a', ext: '.b' }), process.platform === 'win32' ? ['\\', ';'] : [path.win32.sep, path.win32.delimiter], [files, __filename].map((f) => fs.statSync(f).mode & 0o170000)],
  clones: (() => {
    const kind = (v) => Object.prototype.toString.call(v), shared = { a: 1 }, ring = { list: [shared, , shared] }
    ring.self = ring
    class Point { x = 1; get y() { return 2 } }
    const map = new Map([['a', shared], [shared, new Set([shared, 2])]]), copy = structuredClone(map), again = structuredClone(ring)
    const all = [new Uint8Array([1, 2]), Buffer.from('ab').subarray(1), new Float64Array([1.5]), new Uint8Array([3]).buffer, new DataView(new Uint8Array([4, 5]).buffer, 1), /x/gi, new Date(5), new String('a'), new Number(1), new Boolean(false), new RangeError('wrong'), new Point(), { get a() { return 5 } }, Object.create({ a: 1 }), 5n].map((v) => structuredClone(v))
    return [
      [copy.get('a').a, copy.get('a') === shared, [...[...copy.values()][1]].length, [...copy.keys()][1] === copy.get('a')], [again.self === again, again.list[0] === again.list[2], 1 in again.list, again.list.length],
      all.map(kind), all.slice(0, 3).map((v) => Array.from(v)), all[3].byteLength, all[4].getUint8(0), all[5].flags, all[6].getTime(), all.slice(7, 10).map((v) => v.valueOf()), [all[10].name, all[10].message], Object.keys(all[11]), all[12], all[13], String(all[14]),
      [() => 1, Symbol('a'), { f: () => 1 }, new WeakMap(), Promise.resolve()].map((v) => { try { return structuredClone(v) } catch (e) { return e.name } }), attempt(() => structuredClone()),
    ]
  })(),
  environment: (() => {
    const old = process.env
    process.env.GO4WIND_1 = 5; process.env.GO4WIND_2 = undefined; Object.assign(process.env, { GO4WIND_3: ['a', 1], GO4WIND_4: null })
    const values = [1, 2, 3, 4, 5].map((i) => process.env[`GO4WIND_${i}`])
    delete process.env.GO4WIND_1
    const log = [values, values.map((v) => typeof v), 'GO4WIND_1' in process.env, Object.keys(process.env).filter((k) => /^GO4WIND_\d/.test(k)).sort(), { ...process.env }.GO4WIND_2, attempt(() => { process.env.GO4WIND_6 = Symbol('a') })[0]]
    process.env = { GO4WIND_1: 5 }
    log.push(process.env)
    process.env = old
    return log
  })(),
  console: ['assert', 'clear', 'count', 'countReset', 'timeLog', 'dirxml', 'group', 'groupEnd', 'time', 'timeEnd'].map((name) => typeof console[name]).concat([console.assert(true, 'not printed'), console.group(), console.groupEnd()]),
  events: (() => {
    const c = new Counter(), log = []
    c.prependListener('add', () => log.push('first'))
    log.push(c.emit('add', 1), c.emit('add', 2), c.count, c.listenerCount('add'), c.eventNames(), c.emit('nothing'))
    const twice = () => log.push('twice'), old = new Old()
    old.on('x', twice).addListener('x', twice).off('x', twice).emit('x')
    log.push(attempt(() => old.emit('error', new RangeError('unheard'))), old.removeAllListeners('x').listeners('x'))
    return log
  })(),
  storage: (() => {
    const { AsyncLocalStorage } = require('async_hooks')
    const a = new AsyncLocalStorage(), b = new AsyncLocalStorage(), both = (...more) => [a.getStore(), b.getStore(), ...more]
    const log = [both(), a.run(1, both, 'x', 'y'), a.run(1, () => [b.run(2, both), a.run(3, both), a.exit(both, 'z'), both()]), both()]
    const bound = a.run(4, () => AsyncLocalStorage.bind(both)), inside = a.run(5, () => AsyncLocalStorage.snapshot())
    a.enterWith(6)
    log.push(both(), bound('bound'), inside(both, 'inside'), attempt(() => a.run(7, () => { throw new RangeError('thrown') })), attempt(() => a.run(8))[0], both())
    a.disable()
    return [...log, both(), a.run(9, both), AsyncLocalStorage.name, a instanceof AsyncLocalStorage]
  })(),
  assert: [attempt(() => assert(0, 'no')), attempt(() => assert.equal(1, '1')) === undefined, attempt(() => assert.strictEqual(1, '1', 'differs')), attempt(() => assert.fail(new TypeError('own')))],
  hash: ['md5', 'sha1', 'sha256', 'sha512'].map((name) => crypto.createHash(name).update('a').update(Buffer.from('é')).digest('hex')).concat(crypto.createHash('md5').update('YQ', 'base64').digest('base64'), crypto.createHash('md5').update('a').digest().toString('hex')),
  util: [util.format('%s of %d%% %j', 'a', 5, { b: [1] }, 'more'), typeof util.promisify(fs.readFile), typeof util.promisify((x, done) => done(null, x))(1).then, util.deprecate((x) => x + 1, 'old')(1), util.debuglog('x')('y') === undefined, typeof util.inspect.custom],
  os: [typeof os.homedir(), typeof os.tmpdir(), os.platform() === process.platform, os.arch() === process.arch, os.cpus().length > 0, typeof os.EOL],
  process: [process.env.GO4WIND_TEST, 'NO_SUCH_VARIABLE' in process.env, process.cwd() === __dirname, typeof process.version, process.argv.length > 1, process.hrtime(process.hrtime())[0], typeof process.nextTick(() => {}), typeof process.pid, process === require('process')],
  globals: [globalThis === global, typeof performance.now(), require('perf_hooks').performance === performance, require('tty').isatty(99), typeof setTimeout(() => {}, 0), clearTimeout(undefined), typeof queueMicrotask, typeof setImmediate],
  onlyNamed: [typeof Upper, typeof fs.promises.readFile, typeof require('child_process').spawnSync, typeof require('http').createServer, typeof fs.watch],
}
