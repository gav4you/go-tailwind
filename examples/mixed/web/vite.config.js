import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// Go serves the page and the stylesheet, so only the script is built here.
export default defineConfig({
  plugins: [react()],
  build: {
    rollupOptions: { input: 'src/main.jsx', output: { entryFileNames: 'app.js' } },
  },
});
