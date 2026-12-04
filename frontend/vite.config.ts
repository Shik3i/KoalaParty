import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vitest/config';
export default defineConfig({
  plugins: [
    sveltekit({
      preprocess: vitePreprocess(),
      // kit 3 removed the implicit $lib alias; keep the existing imports working.
      alias: { $lib: 'src/lib' },
      adapter: adapter({ fallback: 'index.html' }),
    }),
  ],
  server: { proxy: { '/api': { target: 'http://localhost:8080', ws: true } } },
  test: { environment: 'jsdom', include: ['src/**/*.test.ts'], setupFiles: ['src/test-setup.ts'] },
});
