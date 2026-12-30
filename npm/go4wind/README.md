# go4wind

Tailwind CSS 3 and 4, written in Go. It writes the same CSS as `tailwindcss` 3.4.19 and 4.3.5, byte for byte, and has the plugins for Vite, PostCSS and webpack, the command, and functions for your own programs. You don't need Go.

    npm install --save-dev go4wind

- **Vite:** `import go4wind from 'go4wind/vite'`, then `plugins: [go4wind()]`.
- **PostCSS:** `plugins: { 'go4wind/postcss': {} }`.
- **webpack, Rspack and Turbopack:** `go4wind/webpack` as the last loader.
- **The command:** `npx go4wind -i src/app.css -o dist/app.css`.

A project that has Tailwind already can put go4wind [in the place of its packages](https://github.com/gav4you/go4wind/blob/main/docs/node.md#in-place-of-tailwinds-packages). Then only the `package.json` changes:

```diff
-    "@tailwindcss/vite": "^4.3.5",
-    "tailwindcss": "^4.3.5"
+    "@tailwindcss/vite": "npm:@go4wind/vite@^4.3.5",
+    "tailwindcss": "npm:@go4wind/tailwindcss@^4.3.5"
```

[Node projects](https://github.com/gav4you/go4wind/blob/main/docs/node.md) has all of it: configs and plugins, what differs from Tailwind's own packages, the functions, and for which systems there is a program.

go4wind is not made by Tailwind Labs. It is under the Apache License 2.0, and [NOTICE](https://github.com/gav4you/go4wind/blob/main/NOTICE) has the licences of what is ported.
