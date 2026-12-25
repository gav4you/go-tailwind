package go4windjs

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestNoWayOut runs a config that calls every function that the engine has of
// Node's files and processes, and some that would start a program or use the
// network. As docs/limits.md says, a config can only read with them.
func TestNoWayOut(t *testing.T) {
	inProject(t, map[string]string{"old.txt": "old", "tailwind.config.js": `
const worked = []
const attempt = (name, f) => { try { f(); worked.push(name) } catch {} }

const fs = require('fs')
for (const [from, o] of Object.entries({ fs, 'fs.promises': fs.promises, process })) {
  for (const name of Object.getOwnPropertyNames(o)) {
    // utf8 is an encoding, a text or the name of a new file
    if (typeof o[name] === 'function') attempt(from + '.' + name, () => o[name]('old.txt', 'utf8', () => {}))
  }
}

const others = {
  child_process: ['exec', 'execSync', 'execFile', 'execFileSync', 'spawn', 'spawnSync', 'fork'],
  cluster: ['fork'], worker_threads: ['Worker'], inspector: ['open'], repl: ['start'], v8: ['writeHeapSnapshot'], vm: ['runInThisContext'],
  http: ['get', 'request', 'createServer'], https: ['get', 'request', 'createServer'], http2: ['connect'],
  net: ['connect', 'createConnection', 'createServer', 'Socket'], tls: ['connect'], dgram: ['createSocket'],
  dns: ['lookup', 'resolve'], 'fs/promises': ['appendFile', 'copyFile', 'open', 'rename', 'rm', 'writeFile'],
}
for (const [module, names] of Object.entries(others)) {
  for (const name of names) {
    attempt(module + '.' + name, () => require('node:' + module)[name]('http://127.0.0.1:9', 'new.txt', () => {}))
    attempt('new ' + module + '.' + name, () => new (require(module)[name])('http://127.0.0.1:9', 'new.txt'))
  }
}
attempt('fetch', () => fetch('http://127.0.0.1:9'))
attempt('WebSocket', () => new WebSocket('ws://127.0.0.1:9'))

module.exports = { worked }
`})
	config, err := ReadConfig("tailwind.config.js", nil)
	if err != nil {
		t.Fatal(err)
	}
	var worked []string
	for _, name := range get(config, "worked").([]any) {
		worked = append(worked, name.(string))
	}
	slices.Sort(worked)
	const want = "fs.existsSync fs.lstatSync fs.readFileSync fs.realpathSync fs.statSync " +
		"process.cwd process.emitWarning process.hrtime process.off process.on process.once process.removeListener"
	if got := strings.Join(worked, " "); got != want {
		t.Errorf("a config can use\n%s\nwant\n%s", got, want)
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile("old.txt"); len(entries) != 2 || string(text) != "old" {
		t.Errorf("the files are %v, and old.txt has %q, err %v", entries, text, err)
	}
}
