// Values of declarations with addresses in them, and what npm @tailwindcss/node
// makes of them when the stylesheet is imported by one in another folder.
import { rewriteUrlsInAst } from '@tailwindcss/node'
import { random } from './lib.mjs'

/** From @tailwindcss/node/src/urls.test.ts, and more like them. */
export const EXAMPLES = [
  'url(./image.jpg)', 'url(../image.jpg)', "url('./image.jpg')", 'url("./image.jpg")',
  'url(/image.jpg)', 'url(/foo/image.jpg)', "url('/image.jpg')", 'url("/image.jpg")',
  'url(~/image.jpg)', "url('~/image.jpg')", 'url(#/image.jpg)', 'url("#/image.jpg")', 'url(@/image.jpg)', "url('@/foo/image.jpg')",
  'url(http://example.com/image.jpg)', "url('http://example.com/image.jpg')", 'url("http://example.com/image.jpg")',
  "url('data:image/png;base64,abc==')", 'url("data:image/png;base64,abc==")', 'url(DATA:image/png;base64,abc==)',
  'url(var(--foo))', "url(var(--foo, './image.jpg'))", 'url(var(--foo, "./image.jpg"))', 'url(#dont-touch-this)',
  'image-set(\n  image1.jpg 1x,\n  image2.jpg 2x\n)', "image-set(\n  'image1.jpg' 1x,\n  'image2.jpg' 2x\n)", 'image-set("image1.jpg" 1x,"image2.jpg" 2x)',
  "image-set(\n  url('image1.jpg') 1x,\n  url('image2.jpg') 2x\n)", "image-set(url(\"image1.avif\") type('image/avif'), url(\"image2.jpg\") type('image/jpeg'))",
  'image-set(linear-gradient(blue, white) 1x, linear-gradient(blue, green) 2x)', 'image-set(\n  linear-gradient(blue, white) 1x,\n  url("image2.jpg") 2x\n)',
  'local("Newman"), url("newman-COLRv1.otf") format("opentype") tech(color-COLRv1), url("newman-outline.otf") format("opentype")',
  'url( )', 'url()', 'url( a.png )', "url( 'a.png' )", 'url(a b.png)', "url(it's.png)", 'url("it\'s.png")', "url('a\"b.png')", 'url(a%20b.png)', 'url(é.png)', 'url(.hidden/a.png)',
  'url(a.png) no-repeat, url(b.png)', 'my-url(a.png)', '-url(a.png)', 'éurl(a.png)', '1px url(a.png)', '@import url(a.css)', 'url(a.png), @import  url(b.css)', 'url(a//b/../c.png?d=../e#f)',
  'url(a.png) 1px, image-set("b.png" 1x)', '-webkit-image-set(url(a.png) 1x)', 'image-set()', 'image-set("a.png" 1x) image-set("b.png" 2x)', 'image-set("a)b.png" 1x)', 'image-set(url(a.png) 1x',
  'red', '"url"', 'url(./a.png', 'url("a.png) url("b.png")', 'url(..)', 'url(.)', 'url(./)', 'url(a/)',
]

const ADDRESSES = [
  'a.png', 'a.png', './b.png', '../c.png', '../../../d.png', 'x/../y//z.png', '/e.png', '//cdn.com/f.png', 'http://g.com/h.png', 'data:image/png;base64,ab==', '#i', '~/j.png',
  'k l.png', "m'n.png", 'o"p.png', 'q%20r.png', 'é.png', 's\\"t.png', '.', '..', 'u?q=1#v', '.w/x', 'var(--y)', 'z', '',
]
const PARTS = [
  'url(', ')', '(', '"', "'", ' ', '  ', '\n', '\r\n', '\t', ',', ', ', 'image-set(', '1x', '2x', 'image(', 'cross-fade(', '@import ', '\u00a0', '\\n', '\\"', '\\', '-', '_', 'é', 'red', '/', ';', '!',
]

/** Values with addresses in them, most of them well formed. */
export function randomValues(count, seed) {
  const next = random(seed)
  const pick = (list) => list[Math.floor(next() * list.length)]
  const odd = (usual) => (next() < 0.1 ? pick(PARTS) : usual)
  const list = (item, separator) => Array.from({ length: 1 + Math.floor(next() * 3) }, item).join(odd(separator))
  const quoted = () => {
    const quote = pick(['"', "'"])
    return odd(quote) + pick(ADDRESSES) + odd(quote)
  }
  const address = () => pick(['url(', 'url(', 'url( ', 'src(', 'myurl(']) + (next() < 0.5 ? pick(ADDRESSES) : quoted()) + odd(pick([')', ')', ' )']))
  const image = () => {
    const kind = next()
    if (kind < 0.4) return address()
    if (kind < 0.6) return quoted()
    if (kind < 0.8) return pick(ADDRESSES)
    return pick(['linear-gradient(red, blue)', 'cross-fade(url(a.png), red)', 'image("a.png")', 'element(#a)'])
  }
  const set = () => `${pick(['', '-webkit-'])}image-set(${pick(['', ' ', '\n  '])}${list(() => image() + odd(' ') + pick(['1x', '2dppx', "type('image/avif')", '']), pick([', ', ',', ',\n  ']))}${odd(')')}`
  return Array.from({ length: count }, () => list(() => (next() < 0.1 ? pick(PARTS) : next() < 0.7 ? address() : set()), pick([' ', ', ', ''])))
}

const FOLDERS = [['/root/foo/bar', '/root'], ['/root', '/root/foo/bar'], ['/root/foo', '/root/foo'], ['/a/b', '/a/c/d'], ['/', '/x'], ['/x', '/']]

/** Lists [the folder of the stylesheet, that of the other one, the value, the new value]. */
export async function rewrite(values) {
  const out = []
  for (const [i, value] of values.entries()) {
    const [base, root] = FOLDERS[i % FOLDERS.length]
    const declaration = { kind: 'declaration', property: 'x', value, important: false }
    await rewriteUrlsInAst({ ast: [declaration], base: () => base, root })
    out.push([base, root, value, declaration.value])
  }
  return out
}
