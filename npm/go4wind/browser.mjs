// A bundler takes this file for a web page, in place of outside.cjs, and stops with an error.
// go4wind is a program, which a page can't run. If the page only needs the theme of Tailwind 3,
// let it take that from Tailwind's own package, under a name of its own in package.json:
//   "tailwindcss-in-page": "npm:tailwindcss@^3.4.19"
//   import resolveConfig from 'tailwindcss-in-page/resolveConfig'
import 'go4wind runs in Node and not in a web page'

export default undefined
