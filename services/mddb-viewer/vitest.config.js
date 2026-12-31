// Tests of what is this app's own: signing in and out, the session clock and
// the page around the studies. The shared imaging interface is tested where
// it lives, in services/mddb-panel.
//
// Component suites (`*.test.jsx`) opt into a DOM with a
// `// @vitest-environment jsdom` docblock. Every file keeps at least 98% of
// its lines, statements, functions and branches covered.
import { fileURLToPath } from 'node:url';
import { defineConfig, mergeConfig } from 'vitest/config';
import viteConfig from './vite.config.js';

export default mergeConfig(
  viteConfig,
  defineConfig({
    resolve: {
      alias: { '@panel-test': fileURLToPath(new URL('../mddb-panel/test', import.meta.url)) },
    },
    test: {
      include: ['*.test.js', 'src/**/*.test.{js,jsx}'],
      environment: 'node',
      restoreMocks: true,
      unstubGlobals: true,
      coverage: {
        provider: 'v8',
        include: ['src/**/*.{js,jsx}'],
        // main.jsx only mounts the app.
        exclude: ['src/main.jsx', 'src/**/*.test.*'],
        reporter: ['text', 'html', 'json-summary', 'lcov'],
        thresholds: { perFile: true, lines: 98, statements: 98, functions: 98, branches: 98 },
      },
    },
  }),
);
