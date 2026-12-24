// Runs Tailwind 3's own test files with stand-ins for jest's functions and
// records every stylesheet that they build: the config, the CSS, and what npm
// tailwindcss makes of them, its error messages included.
//
// A config is recorded as JavaScript, with its functions. Each is built a
// second time from that text, in a fresh Tailwind, and only what gives the same
// CSS again is kept: a function that uses a variable around it does not.
//
// Run: cd reference && npm ci && node harvest-tailwind-tests.cjs <checkout>
//   <checkout>: tailwindlabs/tailwindcss at the tag of the installed version
// Writes ../testdata/tailwind3/tests.json.gz: {version, cases}, where a case is
//   {test, config, css, want} or {test, config, css, error}
const fs = require('fs'), os = require('os'), path = require('path');
const { Worker, isMainThread, parentPort, workerData } = require('worker_threads');
const { gzipSync } = require('zlib');
const { transform } = require('sucrase'); // a dependency of tailwindcss
const postcss = require('postcss');
const tailwind = require('tailwindcss');
const shared = require('tailwindcss/lib/lib/sharedState');
const { version } = require('tailwindcss/package.json');

if (isMainThread) main(process.argv[2]);
else {
  process.env.JEST_WORKER_ID = '1'; // then Tailwind prints no warnings
  parentPort.on('message', async (file) => parentPort.postMessage(await harvest(workerData, file)));
}

async function main(checkout) {
  if (!checkout) throw new Error('usage: node harvest-tailwind-tests.cjs <tailwindcss checkout>');
  checkout = path.resolve(checkout);
  const of = JSON.parse(fs.readFileSync(path.join(checkout, 'package.json'), 'utf8')).version;
  if (of !== version) throw new Error(`the checkout is ${of}, need ${version}`);

  const files = fs.readdirSync(path.join(checkout, 'tests'), { recursive: true })
    .map((f) => f.split(path.sep).join('/')).filter((f) => f.endsWith('.test.js')).sort();
  const results = new Map(), queue = [...files];
  await Promise.all(Array.from({ length: Math.min(4, os.cpus().length) }, () => new Promise((resolve, reject) => {
    const worker = new Worker(__filename, { workerData: checkout });
    const next = () => (queue.length ? worker.postMessage(queue.shift()) : resolve(worker.terminate()));
    worker.on('message', (r) => { results.set(r.file, r); next(); });
    worker.on('error', reject);
    next();
  })));

  const cases = [], skipped = new Map(), seen = new Map();
  for (const file of files) {
    const { failed, records } = results.get(file);
    if (failed) console.log(`${file} does not load: ${failed}`);
    for (const { skip, ...r } of records) {
      const n = (seen.get(r.test) ?? 0) + 1;
      seen.set(r.test, n);
      if (n > 1) r.test += ` (${n})`;
      if (skip) skipped.set(skip, [...(skipped.get(skip) ?? []), r.test]);
      else cases.push(r);
    }
  }
  for (const [why, tests] of skipped) console.log(`left out, ${why}:\n  ${tests.join('\n  ')}`);
  const errors = cases.filter((c) => c.error !== undefined).length;
  console.log(`${cases.length} stylesheets, ${errors} of them with an error`);

  const packed = gzipSync(JSON.stringify({ version, cases }), { level: 9 });
  packed[9] = 0xff; // the system it was made on, which is not part of the data
  const out = path.join(__dirname, '../testdata/tailwind3/tests.json.gz');
  fs.mkdirSync(path.dirname(out), { recursive: true });
  fs.writeFileSync(out, packed);
}

// ---- One test file

async function harvest(checkout, file) {
  const records = [];
  const jest = standIn();
  let seed = 1; // tests that shuffle their classes get the same order each time
  Math.random = () => (seed = (seed * 48271) % 2147483647) / 2147483647;
  try {
    load(checkout, file, jest, records);
  } catch (e) {
    return { file, records, failed: e.message.split('\n')[0] };
  }
  for (const { name, before, fn, after } of jest.tests) {
    jest.current = { name: `${file.replace('.test.js', '')}: ${name}`, pending: [] };
    for (const hook of before) await hook();
    try {
      await fn();
    } catch {} // the stylesheets until then count
    for (const hook of after) await hook();
    await Promise.all(jest.current.pending);
  }

  for (const r of records) {
    if (r.skip) continue;
    for (const map of ['contextMap', 'configContextMap', 'contextSourcesMap']) shared[map].clear();
    try {
      r.want = (await postcss(tailwind(evaluate(r.config))).process(r.css, { from: undefined })).css;
    } catch (e) {
      r.error = String(e.message);
      r.reason = reason(e);
    }
    if (r.want !== r.first.want || r.reason !== r.first.reason) r.skip = 'its config needs what is around it';
  }
  return { file, records: records.map(({ test, skip, config, css, want, error }) => (skip ? { test, skip } : { test, config, css, want, error })) };
}

const reason = (e) => String(e.reason ?? e.message);

/** Loads a test file, with the modules of the npm package in place of src. */
function load(checkout, test, jest, records) {
  const modules = new Map();
  const globals = Object.entries(jest.globals);

  const file = (name) => {
    if (!modules.has(name)) {
      const module = { exports: {} };
      modules.set(name, module);
      const { code } = transform(fs.readFileSync(name, 'utf8'), { transforms: ['imports'], filePath: name });
      new Function('module', 'exports', 'require', '__filename', '__dirname', ...globals.map(([k]) => k), code)(
        module, module.exports, (id) => from(name, id), name, path.dirname(name), ...globals.map(([, v]) => v));
    }
    return modules.get(name).exports;
  };
  const from = (name, id) => {
    if (!id.startsWith('.') && !path.isAbsolute(id)) return require(id);
    const target = path.resolve(path.dirname(name), id);
    const inside = path.relative(checkout, target).split(path.sep).join('/');
    if (inside === 'tests/util/run') return util;
    if (/^src(\/|$)/.test(inside)) return require('tailwindcss/' + inside.replace('src', 'lib'));
    if (inside.startsWith('stubs/')) return require('tailwindcss/' + inside);
    return file(fs.existsSync(target) ? target : target + '.js');
  };

  // tests/util/run.js, with a record of each stylesheet
  const run = (css, config = {}, plugin = tailwind, options) => {
    const r = { test: jest.current.name, css, first: {} };
    if (plugin === tailwind) {
      records.push(r);
      config = withContent(checkout, config);
      try {
        r.config = source(config);
      } catch (e) {
        if (!(e instanceof CannotWrite)) throw e;
        r.skip = `its config has ${e.message}`;
      }
      if (typeof config === 'string') r.skip = 'its config is a file';
      if (hasFiles(config)) r.skip = 'its content is in files that a pattern names';
      if (typeof css !== 'string') r.skip = 'its CSS is nodes, not text';
    }
    try {
      const result = postcss(plugin(config)).process(css, { from: `${__filename}?test=${jest.current.name}`, ...options });
      jest.current.pending.push(result.then((x) => { r.first.want = x.css; }, (e) => { r.first.reason = reason(e); }));
      return result;
    } catch (e) {
      r.first.reason = reason(e);
      throw e;
    }
  };
  const map = JSON.stringify({ version: 3, file: null, sources: [], names: [], mappings: '' });
  const util = {
    ...file(path.join(checkout, 'tests/util/strings.js')),
    ...file(path.join(checkout, 'tests/util/defaults.js')),
    map,
    run,
    runWithSourceMaps: (css, config, plugin) => run(css, config, plugin, { map: { prev: map } }),
  };
  file(path.join(checkout, 'tests', test));
}

// ---- Configs

/** config with the text of its content files instead of their names. */
function withContent(checkout, config) {
  const read = (c) => {
    const name = typeof c === 'string' && path.resolve(checkout, c);
    if (!name || !fs.existsSync(name) || !fs.statSync(name).isFile()) return c;
    return { raw: fs.readFileSync(name, 'utf8'), extension: path.extname(name).slice(1) };
  };
  const { content } = config;
  if (Array.isArray(content)) return { ...config, content: content.map(read) };
  if (Array.isArray(content?.files)) return { ...config, content: { ...content, files: content.files.map(read) } };
  return config;
}

const hasFiles = (config) => [config.content?.files ?? config.content ?? []].flat().some((c) => typeof c === 'string' && c !== '');

class CannotWrite extends Error {}

/** A value as JavaScript that makes it. */
function source(v, within = []) {
  if (typeof v === 'function') return functionSource(v);
  if (v === undefined || typeof v === 'number') return String(v);
  if (v === null || typeof v !== 'object') {
    if (typeof v === 'bigint' || typeof v === 'symbol') throw new CannotWrite(`a ${typeof v}`);
    return JSON.stringify(v);
  }
  if (within.includes(v)) throw new CannotWrite('an object inside itself');
  within = [...within, v];
  if (v instanceof RegExp) return String(v);
  if (Array.isArray(v)) return `[${v.map((x) => source(x, within)).join(', ')}]`;
  const proto = Object.getPrototypeOf(v);
  if (proto !== Object.prototype && proto !== null) throw new CannotWrite(`a ${v.constructor?.name}`);
  return `{ ${Object.keys(v).map((k) => `${JSON.stringify(k)}: ${source(v[k], within)}`).join(', ')} }`;
}

function functionSource(f) {
  if (Object.keys(f).length) throw new CannotWrite('a function with properties');
  const text = String(f);
  // A method, `name() {}`, is a function only with that word in front
  for (const code of [text, `function ${text}`]) {
    try {
      if (typeof evaluate(code) === 'function') return `(${code})`;
    } catch {}
  }
  throw new CannotWrite('a function that is not JavaScript');
}

const evaluate = (code) => new Function(`return (${code}\n)`)();

// ---- jest

function standIn() {
  const jest = { tests: [], current: null };
  let inside = { names: [], before: [], after: [] }; // of the describe() that runs

  const expect = (value) => {
    if (typeof value === 'function') {
      try { value = value(); } catch { value = undefined; }
    }
    const settled = Promise.resolve(value).then(() => {}, () => {});
    jest.current.pending.push(settled);
    const chain = new Proxy(() => {}, {
      get: (_, key) => (key === 'then' ? undefined : chain),
      apply: () => settled,
    });
    return chain;
  };
  for (const k of ['any', 'arrayContaining', 'assertions', 'objectContaining', 'stringContaining']) expect[k] = () => {};

  // test.each([[1, 2], ...])(name, fn) and test.each`a | b ${1} | ${2} ...`(name, fn)
  const each = (register) => (table, ...values) => (name, fn) => {
    let rows = table;
    if (table.raw) {
      const keys = table[0].split('|').map((k) => k.trim());
      rows = [];
      for (let i = 0; i < values.length; i += keys.length) {
        rows.push([Object.fromEntries(keys.map((k, j) => [k, values[i + j]]))]);
      }
    }
    rows.forEach((row, i) => register(`${name} #${i}`, () => fn(...(Array.isArray(row) ? row : [row]))));
  };
  const describe = (name, fn) => {
    const outer = inside;
    inside = { names: [...outer.names, name], before: [...outer.before], after: [...outer.after] };
    fn();
    inside = outer;
  };
  const test = (name, fn) => jest.tests.push({ ...inside, name: [...inside.names, name].join(' > '), fn });
  describe.each = each(describe);
  test.each = each(test);
  test.only = test;
  test.skip = test.todo = describe.skip = () => {};

  const mock = (fn = () => {}) => Object.assign((...args) => fn(...args), {
    mock: { calls: [] },
    mockImplementation(f) { fn = f; return this; },
    mockClear() {}, mockReset() {}, mockRestore() {},
  });
  jest.globals = {
    describe, test, it: test, expect,
    beforeEach: (fn) => inside.before.push(fn),
    afterEach: (fn) => inside.after.push(fn),
    jest: { fn: mock, spyOn: (object, key) => (object[key] = mock()) },
  };
  return jest;
}
