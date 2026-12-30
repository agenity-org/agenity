import { defineConfig, devices } from '@playwright/test';

// The tests of the built page (web/dist). Each one starts its own stand-in for the
// daemon (tests/stand-in.ts), or the program itself (tests/program.ts).
export default defineConfig({
  testDir: './tests',
  testMatch: ['add-agent.spec.ts', 'setup.spec.ts', 'first-start.spec.ts', 'wizard.spec.ts', 'lead.spec.ts', 'repo.spec.ts', 'sign-in.spec.ts', 'foreign-page*.spec.ts', 'open-terminal.spec.ts', 'claude-login.spec.ts', 'two-screens.spec.ts', 'paste.spec.ts', 'talk.spec.ts', 'frame.spec.ts', 'phones.spec.ts', 'aloud.spec.ts', 'live.spec.ts', 'first-sound.spec.ts', 'thought.spec.ts', 'voice.spec.ts', 'ear.spec.ts', 'devices.spec.ts', 'who-listens.spec.ts', 'team-settings.spec.ts', 'teams.spec.ts', 'phone.spec.ts', 'state.spec.ts', 'changes.spec.ts', 'preview.spec.ts', 'links.spec.ts', 'lifecycle.spec.ts', 'projects.spec.ts', 'project.spec.ts', 'skills.spec.ts', 'shift.spec.ts', 'continue.spec.ts', 'chat.spec.ts', 'itself-seen.spec.ts', 'echo.spec.ts', 'containers.spec.ts'],
  fullyParallel: true,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], viewport: { width: 1400, height: 900 } },
});
