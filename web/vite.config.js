import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';
import bisontontosServiceWorker from './pwa-sw-plugin.js';

export default defineConfig({
  plugins: [sveltekit(), bisontontosServiceWorker()],
  server: {
    proxy: { '/api': 'http://localhost:8080' }
  }
});
