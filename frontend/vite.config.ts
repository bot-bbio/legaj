import { svelte } from '@sveltejs/vite-plugin-svelte';
import { svelteTesting } from '@testing-library/svelte/vite';
import { defineConfig } from 'vitest/config';

import { bookmarklet } from './vite-plugin-bookmarklet.ts';

export default defineConfig({
  plugins: [bookmarklet(), svelte(), svelteTesting()],
  server: {
    // The popup's tests read its real files. Only that folder is added: the
    // repo root around frontend/ can hold local files that must stay out.
    fs: { allow: ['.', '../internal/clip/static'] },
  },
  build: {
    // dist/ is embedded into the Go binary; public/.gitkeep is copied back in
    // on every build so the committed placeholder survives emptyOutDir.
    outDir: 'dist',
    emptyOutDir: true,
  },
  test: {
    // Two workers. Each builds its own jsdom, and every extra worker slows
    // the others: the slowest tests take 1.5-2 s alone. Measured on the
    // 8-thread dev machine (2026-12-21):
    //   default (7 workers): 7-8 tests, a different set each run, hit 5 s.
    //   4 workers: slowest 4.4 s, R17's 1 s render check at 820 ms; a full
    //     verify on a busy machine still timed out.
    //   2 workers: slowest 3.1 s, R17 at 680 ms; about 100 s more per run.
    // Timeouts are unchanged: a test that's slow alone still fails.
    maxWorkers: 2,
    environment: 'jsdom',
    // brand.test.ts reads the stylesheet's text (R76); other CSS stays
    // unprocessed in tests, as by default.
    css: { include: [/[\\/]src[\\/]style\.css/] },
    include: ['src/**/*.test.ts'],
    setupFiles: ['./vitest-setup.ts'],
  },
});
