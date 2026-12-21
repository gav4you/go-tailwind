package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/evanw/esbuild/pkg/api"
)

const entry = `
const postcss = require('postcss');
const tw = require('tailwindcss');
if (process.env.TWCFG) globalThis.__cfg = require(process.env.TWCFG);
globalThis.run = function (css, raw, cb) {
  const cfg = globalThis.__cfg ? Object.assign({}, globalThis.__cfg, { content: [{ raw }] }) : { content: [{ raw }], corePlugins: { preflight: false } };
  postcss([tw(cfg)])
    .process(css, { from: undefined })
    .then(r => cb(null, r.css), e => cb(String((e && e.stack) || e)));
};
`

const shim = `
var TextEncoder = function () {}, TextDecoder = function () {};
var global = globalThis; var __dirname = '/tw/lib';
var process = { env: { NODE_ENV: 'production' }, cwd: () => '/', platform: 'linux', versions: { node: '20.0.0' }, argv: [], hrtime: { bigint: () => 0n }, emitWarning() {} };
var __mods = {
  path: { sep: '/', delimiter: ':', resolve: (...a) => a.filter(Boolean).join('/'), join: (...a) => a.join('/'), dirname: p => p.replace(/\/[^/]*$/, ''), basename: p => p.replace(/^.*\//, ''), extname: p => (p.match(/\.[^./]*$/) || [''])[0], isAbsolute: p => p[0] === '/', relative: (a, b) => b, normalize: p => p, posix: null },
  fs: { existsSync: () => false, readFileSync(p) { if (/preflight\.css$/.test(p)) return globalThis.__preflight; throw new Error('no fs: ' + p); }, statSync() { throw new Error('no fs'); } },
  url: { pathToFileURL: p => ({ href: 'file://' + p }), fileURLToPath: u => String(u) },
  os: { EOL: '\n', platform: () => 'linux', cpus: () => [1], homedir: () => '/', tmpdir: () => '/' }, crypto: { createHash: () => { let s = ''; const h = { update: x => { s += x; return h; }, digest: () => String(s.length) + s.slice(0, 64) }; return h; } }, module: {}, v8: {}, util: { inspect: x => String(x), promisify: f => f, deprecate: f => f, inherits() {}, TextEncoder, TextDecoder }, 'worker_threads': {}, 'child_process': {}, tty: { isatty: () => false }, events: function () {},
};
__mods.path.posix = __mods.path;
var __missing = {}; var require = n => { n = n.replace(/^node:/, ''); if (n in __mods) return __mods[n]; __missing[n] = 1; return new Proxy(function () {}, { get: (t, k) => k === 'prototype' ? {} : (k in t ? t[k] : function () {}) }); };
var console = { log() {}, warn() {}, error() {} };
var setTimeout = f => f(), clearTimeout = () => {}, queueMicrotask = f => Promise.resolve().then(f);
`

func main() {
	ref := os.Args[1] // reference dir with node_modules
	t0 := time.Now()
	ext := []string{"fs", "path", "url", "os", "crypto", "module", "v8", "util", "worker_threads", "child_process", "tty", "events", "stream", "assert", "buffer", "string_decoder", "zlib", "http", "https", "net", "readline", "perf_hooks", "vm", "constants", "node:*", "jiti", "sucrase", "lightningcss", "fsevents"}
	res := api.Build(api.BuildOptions{
		Stdin:      &api.StdinOptions{Contents: entry, ResolveDir: ref, Loader: api.LoaderJS},
		Bundle:     true,
		Platform:   api.PlatformNeutral,
		MainFields: []string{"main"},
		Format:     api.FormatIIFE,
		Target:     api.ES2020,
		External:   ext,
		Define:     map[string]string{"process.env.NODE_ENV": `"production"`, "process.env.TWCFG": fmt.Sprintf("%q", os.Getenv("TWCFG"))},
		LogLevel:   api.LogLevelSilent,
	})
	for _, e := range res.Errors {
		fmt.Println("esbuild error:", e.Text)
	}
	if len(res.Errors) > 0 {
		os.Exit(1)
	}
	code := string(res.OutputFiles[0].Contents)
	fmt.Printf("esbuild: bundle %d bytes in %v\n", len(code), time.Since(t0))
	vm := goja.New()
	pf, _ := os.ReadFile(ref + "/node_modules/tailwindcss/src/css/preflight.css")
	vm.Set("__preflight", string(pf))
	t1 := time.Now()
	if _, err := vm.RunString(shim + code); err != nil {
		fmt.Println("goja load error:", strings.SplitN(err.Error(), "\n", 3)[0])
		os.Exit(1)
	}
	fmt.Printf("goja: loaded in %v\n", time.Since(t1))
	css, _ := os.ReadFile(os.Args[2])
	var out, errS string
	run, _ := goja.AssertFunction(vm.Get("run"))
	t2 := time.Now()
	_, err := run(goja.Undefined(), vm.ToValue(string(css)), vm.ToValue(rawArg(os.Args[3])), vm.ToValue(func(e goja.Value, r string) {
		if !goja.IsNull(e) && !goja.IsUndefined(e) {
			errS = e.String()
		}
		out = r
	}))
	if err != nil {
		fmt.Println("goja run error:", err)
	}
	fmt.Printf("goja: run in %v, err=%q, out %d bytes\n", time.Since(t2), firstLine(errS), len(out))
	os.WriteFile(os.Args[4], []byte(out), 0o644)
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }

func rawArg(a string) string {
	if strings.HasPrefix(a, "@") {
		b, _ := os.ReadFile(a[1:])
		return string(b)
	}
	return a
}
