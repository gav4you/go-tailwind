// Opens each list of page.html in a real window and prints a picture of the screen around it.
//   DRIVER=msedgedriver.exe node lists.mjs
import { spawn, execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { tmpdir } from 'node:os'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const isWindows = process.platform === 'win32'
const wait = (ms) => new Promise((done) => setTimeout(done, ms))
const driver = spawn(process.env.DRIVER, ['--port=4577'], { stdio: 'inherit' })
await wait(3000)
async function call(method, path, body) {
  const res = await fetch('http://127.0.0.1:4577' + path, { method, headers: { 'content-type': 'application/json' }, body: body && JSON.stringify(body) })
  const { value } = await res.json()
  if (!res.ok) throw new Error(path + ' ' + JSON.stringify(value).slice(0, 400))
  return value
}
const options = { args: ['--no-first-run', '--window-position=0,0', '--window-size=900,760', ...(process.env.MORE ?? '').split(' ').filter(Boolean)] }
if (process.env.BROWSER) options.binary = process.env.BROWSER
const session = await call('POST', '/session', { capabilities: { alwaysMatch: { [isWindows ? 'ms:edgeOptions' : 'goog:chromeOptions']: options } } })
const at = '/session/' + session.sessionId
console.log(session.capabilities.browserName, session.capabilities.browserVersion, session.capabilities.platformName)

// picture prints a part of the screen as a PNG.
function picture(name, [x, y, w, h]) {
  const file = join(tmpdir(), name + '.png')
  if (isWindows) {
    execFileSync('powershell', ['-NoProfile', '-Command', `
      Add-Type -AssemblyName System.Windows.Forms, System.Drawing
      Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class D { [DllImport("user32.dll")] public static extern bool SetProcessDPIAware(); }'
      [void][D]::SetProcessDPIAware()
      $b = New-Object System.Drawing.Bitmap ${w}, ${h}
      $g = [System.Drawing.Graphics]::FromImage($b)
      $g.CopyFromScreen(${x}, ${y}, 0, 0, (New-Object System.Drawing.Size ${w}, ${h}))
      $b.Save('${file}', [System.Drawing.Imaging.ImageFormat]::Png)`], { stdio: 'inherit' })
  } else {
    execFileSync('import', ['-window', 'root', '-crop', `${w}x${h}+${x}+${y}`, '+repage', file])
  }
  console.log(`PICTURE ${name} ${readFileSync(file).toString('base64')}`)
}

for (const id of ['', 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h']) {
  try {
    await call('POST', at + '/url', { url: pathToFileURL(join(here, 'page.html')).href + '?' + id })
    await wait(700)
    if (!id) {
      picture('screen', [0, 0, 900, 760])
      continue
    }
    const element = Object.values(await call('POST', at + '/element', { using: 'css selector', value: '#' + id }))[0]
    // Where it is on the screen, in the pixels of the screen
    const box = await call('POST', at + '/execute/sync', { args: [{ 'element-6066-11e4-a52e-4f735466cecf': element }], script: `
      const r = arguments[0].getBoundingClientRect(), d = devicePixelRatio, side = (outerWidth - innerWidth) / 2;
      return [(screenX + side + r.left) * d, (screenY + outerHeight - innerHeight - side + r.top) * d, r.width * d, r.height * d].map(Math.round)` })
    if (!/[eh]/.test(id)) {
      await call('POST', `${at}/element/${element}/click`, {})
      await wait(1200)
    }
    console.log('BOX', id, box.join(' '))
    picture(id, [Math.max(0, box[0] - 10), Math.max(0, box[1] - 10), box[2] + 40, box[3] + 150])
  } catch (err) {
    console.log(id, String(err).slice(0, 400))
  }
}
await call('DELETE', at).catch(() => {})
driver.kill()
process.exit(0)
