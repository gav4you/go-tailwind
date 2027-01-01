// The part that the plugins for Vite and Bun share.

// createSignal makes a file that a build watches only to be told something. Nobody takes it
// away when the build is stopped, so it has the same name each time. Bun also reads it, as a
// stylesheet, and only builds one again that has the word tailwind near its start. So a file
// that someone else has put there is of no use.
function createSignal(root) {
  let folder = os.tmpdir()
  try {
    folder = fs.realpathSync(folder) // on a Mac it is a link, and changes are reported for where it leads
  } catch {}
  const user = process.getuid?.()
  const file = path.join(folder, `go4wind-tailwind-${user ?? ''}-${Buffer.from(root).toString('base64url').slice(-100)}.css`)
  change(file)
  const uid = fs.statSync(file, { throwIfNoEntry: false })?.uid
  if (uid === (user ?? uid)) return file
}

function change(file) {
  const { O_WRONLY, O_CREAT, O_NOFOLLOW } = fs.constants // others can put a link there
  try {
    // It is as long as before. Emptying the file first could lead to two builds
    fs.writeFileSync(file, `/* ${Date.now()} */`, { flag: O_WRONLY | O_CREAT | O_NOFOLLOW })
  } catch {} // without a folder for it, the next save has to do
}

