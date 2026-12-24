import { defineConfig, devices } from '@playwright/test';

// The tests that need only the built page (web/dist). Each one starts its own
// stand-in for the daemon (tests/stand-in.ts), so nothing else has to run.
export default defineConfig({
  testDir: './tests',
  testMatch: ['wizard.spec.ts', 'sign-in.spec.ts'],
  fullyParallel: true,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], viewport: { width: 1400, height: 900 } },
});
