// The projects that projects.mjs builds, and how each is built. They are known, large and
// active, and each has another build. The commands are those of the project, without what has
// nothing to do with the CSS, such as downloads of other programs.
const NODE24 = process.env.NODE24 ?? '/opt/node24/bin' // the folder of Node 24, which some of them want
// The folder of Node 26, which Supabase wants. npm has it as the package node-linux-x64.
const NODE26 = process.env.NODE26 ?? NODE24

export const projects = {
  // SvelteKit with Vite 5, and Tailwind as a PostCSS plugin
  'open-webui': {
    folder: 'open-webui/open-webui',
    manager: 'npm',
    apps: [{ name: 'app', dir: '.', build: 'node --max-old-space-size=12288 node_modules/vite/bin/vite.js build', out: 'build', caches: ['.svelte-kit/output'] }],
    css: [{ name: 'app', dir: '.', file: 'src/tailwind.css', edit: 'src/lib/components/AddConnectionModal.svelte' }],
  },
  // React Router with Vite 7 and Tailwind 3, and documentation in Next.js with Tailwind 4
  documenso: {
    folder: 'documenso/documenso',
    manager: 'npm',
    node: NODE24,
    everywhere: false, // because it has both versions
    packages: [{ file: 'apps/remix/package.json', major: 3 }, { file: 'packages/tailwind-config/package.json', major: 3 }, { file: 'apps/docs/package.json', major: 4 }],
    prepare: [['npx patch-package'], ['npm run prisma:generate -w @documenso/prisma'], ['npm run translate:compile'], ['npx fumadocs-mdx', 'apps/docs']],
    apps: [
      { name: 'remix', dir: 'apps/remix', build: 'NODE_ENV=production npx react-router build', out: 'build' },
      { name: 'docs', dir: 'apps/docs', build: 'npx next build', out: '.next/static', caches: ['.next'] },
    ],
    css: [
      { name: 'remix', dir: 'apps/remix', file: '../../packages/ui/styles/theme.css', config: 'tailwind.config.ts', edit: 'app/components/general/admin-details.tsx', major: 3 },
      { name: 'docs', dir: 'apps/docs', file: 'src/app/global.css', edit: 'src/app/layout.tsx', major: 4 },
    ],
  },
  // SvelteKit with Vite and the plugin for it
  immich: {
    folder: 'immich-app/immich',
    manager: 'pnpm',
    node: NODE24,
    packages: ['web/package.json', 'docs/package.json'],
    prepare: [['pnpm --filter @immich/sdk build']],
    apps: [{ name: 'web', dir: 'web', build: 'pnpm run build', out: 'build', caches: ['.svelte-kit/output'] }],
    css: [{ name: 'web', dir: 'web', file: 'src/app.css', edit: 'src/lib/components/AdminCard.svelte' }],
    checks: [
      { name: 'eslint', dir: 'web', command: 'npx eslint . --concurrency 2' }, // with better-tailwindcss
      { name: 'types', dir: 'web', command: 'npx tsc --noEmit' },
    ],
  },
  // Next.js on Vite, with the plugin for Vite and icons from a plugin for Tailwind
  dify: {
    folder: 'langgenius/dify',
    manager: 'pnpm',
    node: NODE24,
    packages: [],
    apps: [{ name: 'web', dir: 'web', build: 'pnpm run build', out: 'dist' }],
    css: [{ name: 'web', dir: 'web', file: 'app/styles/globals.css', edit: 'app/components/app/configuration/index.tsx' }],
    checks: [{ name: 'lint:tailwind', dir: '.', command: 'pnpm run lint:tailwind' }], // class names in their shortest form
  },
  // Vite with Tailwind as a PostCSS plugin and presets of its own, for the pages of a shop's owner
  medusa: {
    folder: 'medusajs/medusa',
    manager: 'yarn',
    node: NODE24,
    packages: ['package.json', 'packages/admin/admin-bundler/package.json', 'packages/design-system/ui-preset/package.json', 'packages/design-system/ui/package.json'],
    prepare: [["yarn turbo run build --filter='@medusajs/dashboard^...'"]],
    apps: [{ name: 'dashboard', dir: 'packages/admin/dashboard', build: 'yarn build:vite', out: 'dist-vite' }],
    css: [{ name: 'dashboard', dir: 'packages/admin/dashboard', file: 'src/index.css', edit: 'src/components/common/action-menu/action-menu.tsx' }],
  },
  // Its documentation: Next.js with webpack and Tailwind 3
  'medusa-docs': {
    folder: 'medusajs/medusa/www',
    manager: 'yarn',
    node: NODE24,
    major: 3,
    packages: ['package.json', ...['book', 'ui', 'user-guide', 'resources', 'cloud', 'api-reference'].map((name) => `apps/${name}/package.json`), 'packages/docs-ui/package.json'],
    prepare: [["yarn turbo run build --filter='book^...' --filter='ui^...'"]],
    apps: [
      { name: 'book', dir: 'apps/book', build: 'yarn build', out: '.next/static', caches: ['.next'] },
      { name: 'ui', dir: 'apps/ui', build: 'yarn build', out: '.next/static', caches: ['.next'] },
    ],
    css: [{ name: 'book', dir: 'apps/book', file: 'app/globals.css', config: 'tailwind.config.js', edit: 'app/layout.tsx' }],
  },
  // Next.js with Turbopack
  'shadcn-ui': {
    folder: 'shadcn-ui/ui',
    manager: 'pnpm',
    node: NODE24,
    packages: ['apps/v4/package.json'],
    prepare: [['npx fumadocs-mdx', 'apps/v4'], ['pnpm registry:build', 'apps/v4']],
    // In parts, because all pages together need more than 13 GB of memory
    apps: [
      { name: 'pages', dir: 'apps/v4', build: "npx next build --debug-build-paths 'app/(app)/**,!app/(app)/docs/**'", out: '.next/static', caches: ['.next'] },
      { name: 'documentation', dir: 'apps/v4', build: "npx next build --debug-build-paths 'app/(app)/docs/**'", out: '.next/static', caches: ['.next'] },
      { name: 'components', dir: 'apps/v4', build: "npx next build --debug-build-paths 'app/(view)/view/**'", out: '.next/static', caches: ['.next'] },
      { name: 'previews', dir: 'apps/v4', build: "npx next build --debug-build-paths 'app/(view)/preview/**'", out: '.next/static', caches: ['.next'] },
    ],
    css: [
      { name: 'v4', dir: 'apps/v4', file: 'app/globals.css', edit: 'app/(app)/(root)/page.tsx' },
      { name: 'all its styles', dir: 'apps/v4', file: 'app/style-registry.css' },
    ],
    checks: [{ name: 'prettier', dir: 'apps/v4', command: 'npx prettier --check "**/*.{ts,tsx,mdx}"' }], // with the plugin that sorts classes
  },
  // TanStack Start with Vite, and Next.js with Turbopack and with webpack
  supabase: {
    folder: 'supabase/supabase',
    manager: 'pnpm',
    node: NODE26,
    packages: ['apps/studio/package.json'],
    prepare: [
      ["npx turbo run build --filter='studio^...' --filter='design-system^...' --filter='library^...' --filter='learn^...' --filter='www^...'"],
      ['npx turbo run build:registry build:content build:markdown build:markdown-index --filter=design-system --filter=library --filter=learn'],
      ['pnpm run content:build:core', 'apps/www'],
    ],
    apps: [
      { name: 'studio', dir: 'apps/studio', build: 'NODE_OPTIONS="$NODE_OPTIONS --max-old-space-size=10240" npx vite build --mode production', out: '.output/public' },
      { name: 'design-system', dir: 'apps/design-system', build: 'npx next build --turbopack', out: '.next/static', caches: ['.next'] },
      { name: 'ui-library', dir: 'apps/ui-library', build: 'npx next build --turbopack', out: '.next/static', caches: ['.next'] },
      { name: 'learn', dir: 'apps/learn', build: 'npx next build --turbopack', out: '.next/static', caches: ['.next'] },
      // Without the last step, in which its pages ask Supabase itself for what they show
      { name: 'www', dir: 'apps/www', build: 'npx next build --webpack --experimental-build-mode compile', out: '.next/static', caches: ['.next'] },
    ],
    css: [{ name: 'studio', dir: 'apps/studio', file: 'styles/globals.css', edit: 'routes/__root.tsx' }, { name: 'www', dir: 'apps/www', file: 'styles/globals.css', edit: 'app/layout.tsx' }],
  },
  // Next.js with Turbopack, and a package of components with its own PostCSS plugins
  // Its install asks turbo to run Prisma, which gets its programs from the network. Where that needs
  // a certificate of one's own, run `prisma version` in packages/prisma first: turbo hides the certificate.
  'cal.com': {
    folder: 'calcom/cal.com',
    manager: 'yarn',
    packages: ['apps/web/package.json', 'packages/config/package.json', 'packages/embeds/embed-core/package.json', 'packages/platform/atoms/package.json'],
    env: {
      DATABASE_URL: 'postgresql://postgres:@localhost:5450/calendso', DATABASE_DIRECT_URL: 'postgresql://postgres:@localhost:5450/calendso', NODE_OPTIONS: '--max-old-space-size=10240',
      NEXT_PUBLIC_WEBAPP_URL: 'http://localhost:3000', NEXTAUTH_URL: 'http://localhost:3000', NEXTAUTH_SECRET: 'secret', CALENDSO_ENCRYPTION_KEY: '0123456789abcdef0123456789abcdef', CALCOM_TELEMETRY_DISABLED: '1',
    },
    prepare: [['yarn workspace @calcom/prisma generate-schemas'], ['yarn workspace @calcom/app-store-cli build'], ['yarn workspace @calcom/web copy-app-store-static'], ['yarn workspace @calcom/embed-core build'], ['yarn workspace @calcom/trpc build']],
    apps: [{ name: 'web', dir: 'apps/web', build: 'npx next build', out: '.next/static', caches: ['.next'] }],
    css: [{ name: 'web', dir: 'apps/web', file: 'styles/globals.css', edit: 'components/apps/AppPage.tsx' }],
  },
}
