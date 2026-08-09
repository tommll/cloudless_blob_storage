import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// The gateway serves the S3 API at the root path (GET /{bucket}/{key}), which
// would collide with the dev server's own routes. Everything is therefore
// proxied under /gw and the prefix is stripped on the way out.
const GATEWAY = process.env.GATEWAY_URL || 'http://localhost:8083';

export default defineConfig({
  plugins: [react()],
  server: {
    port: 3001,
    proxy: {
      '/gw': {
        target: GATEWAY,
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/gw/, ''),
      },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
});
