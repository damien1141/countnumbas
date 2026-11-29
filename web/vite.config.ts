import { defineConfig } from 'vite';
import preact from '@preact/preset-vite';

export default defineConfig({
  plugins: [preact()],
  resolve: {
    alias: {
      react: 'preact/compat',
      'react-dom': 'preact/compat',
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      // The Go server's default port. `bun run dev` + `countnumbas` side by
      // side gives hot reload without touching the binary.
      '/api': 'http://127.0.0.1:9002',
    },
  },
});
