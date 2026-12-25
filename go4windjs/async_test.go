package go4windjs

import (
	"testing"

	"github.com/gav4you/go4wind/internal/jsmodule"
)

// TestAsyncLocalStorage: what waits for a promise goes on with the value that it had
// before, in the order of Node.
func TestAsyncLocalStorage(t *testing.T) {
	t.Parallel()
	const src = `const { AsyncLocalStorage } = require('node:async_hooks')
const storage = new AsyncLocalStorage(), seen = module.exports = []
const look = (when) => seen.push(when + ': ' + storage.getStore())
storage.run(1, async () => { look('at once'); await null; look('after await'); await null; look('after another') })
storage.run(2, () => Promise.resolve().then(() => look('then')).finally(() => look('finally')))
storage.run(3, () => queueMicrotask(() => look('microtask')))
Promise.resolve().then(() => { look('outside'); storage.enterWith(4) }).then(() => look('next'))
look('end')`
	e := newEngine(jsmodule.FromDisk)
	e.run(func() { e.load("/config.js", []byte(src), jiti) })
	got := ""
	e.run(func() { got = e.json(e.modules["/config.js"].exports(), 0) })
	same(t, "seen", got, `["at once: 1","end: undefined","after await: 1","then: 2","microtask: 3","outside: undefined","after another: 1","finally: 2","next: undefined"]`)
}
