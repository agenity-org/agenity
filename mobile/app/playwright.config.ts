// The screens in a browser: `npm run web`, then `npm test`. What only a phone has (the line, the
// keychain, the ear) stands in for itself there; mobile/core has its own tests.
import { defineConfig, devices } from '@playwright/test';

process.env.TZ = 'Asia/Dubai'; // a test asks the page's own words for a time, and gets them as the browser does

export default defineConfig({
  testDir: './tests', fullyParallel: true, forbidOnly: !!process.env.CI, retries: 0, reporter: 'line', timeout: 30_000,
  use: { ...devices['Pixel 7'], locale: 'en-GB', timezoneId: process.env.TZ },
});
