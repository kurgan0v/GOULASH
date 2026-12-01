import react from '@vitejs/plugin-react';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

/** Matches a module of one of the packages, with Windows or POSIX separators. */
const packages = (names: string) => new RegExp(String.raw`[\\/]node_modules[\\/](${names})[\\/]`);

// In development the API is proxied, so the interface and the API share one origin as in
// production: the visitor cookie and the same-origin checks of the API work unchanged.
export default defineConfig({
  plugins: [react()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
    port: 5173,
    proxy: { '/api': { target: 'http://127.0.0.1:8080', changeOrigin: false } },
  },
  build: {
    // Ant Design is one chunk that changes far less often than the app and stays cached between
    // releases; its size is the price of the component library.
    chunkSizeWarningLimit: 1000,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'react', test: packages('react|react-dom|scheduler'), priority: 3 },
            {
              name: 'antd',
              test: packages(String.raw`antd|@ant-design|@rc-component|rc-[^\\/]+`),
              priority: 2,
            },
          ],
        },
      },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    testTimeout: 15000,
  },
});
