// The window in which a person signs in to Claude, with a stand-in for Claude Code in it: it
// shows its link and asks for the code. "good" is the right one; any other ends the command.
import { expect, type Page } from '@playwright/test';
import type { StandIn } from './stand-in';

export const LINK = 'https://claude.ai/oauth/authorize?code=true&state=made-up';

/** Puts it into every window that the page opens from now on. */
export async function claudeCode(page: Page, api: StandIn) {
  await page.routeWebSocket(/\/claude-logins\/[^/]+\/attach/, (ws) => {
    const at = new URL(ws.url()), id = at.pathname.split('/').at(-2)!;
    const says = (text: string) => ws.send(Buffer.from(text));
    let typed = '';
    ws.send(JSON.stringify({ type: 'from', run: at.searchParams.get('run'), at: 0, open: 3600_000 }));
    says(`Opening browser to sign in…\r\nIf the browser didn't open, visit:\r\n\x1b]8;;${LINK}\x07${LINK}\x1b]8;;\x07\r\n\r\nPaste code here if prompted > `);
    ws.onMessage((m) => {
      if (String(m).startsWith('{')) return; // its size
      typed += m;
      if (!typed.includes('\r')) return;
      const good = typed.trim() === 'good';
      says(good ? '\r\nLogin successful.\r\n' : "\r\nCouldn't log in: the code is not right\r\n");
      api.ends(id, good);
    });
  });
}

/** The same for Codex: it shows a link and a code for that page, and ends once somebody typed it there. */
export async function codex(page: Page, api: StandIn) {
  await page.routeWebSocket(/\/claude-logins\/[^/]+\/attach/, (ws) => {
    const at = new URL(ws.url());
    ws.send(JSON.stringify({ type: 'from', run: at.searchParams.get('run'), at: 0, open: 3600_000 }));
    ws.send(Buffer.from('1. Open this link in your browser and sign in to your account\r\n   https://auth.openai.com/codex/device\r\n\r\n2. Enter this one-time code (expires in 15 minutes)\r\n   ABCD-EFGHI\r\n'));
  });
}

export const signInWindow = (page: Page) => page.getByRole('dialog', { name: /^Sign in to / });

/** Types a code into the window, as a person does who has just opened it. */
export async function typesCode(page: Page, code: string) {
  await expect(signInWindow(page).locator('.xterm-rows')).toContainText('Paste code here if prompted >');
  await page.keyboard.type(code);
  await page.keyboard.press('Enter');
}

/** Signs in, and the window closes. */
export async function signsIn(page: Page) {
  await typesCode(page, 'good');
  await expect(signInWindow(page)).toHaveCount(0);
}
