// Another page in the browser uses none of the agents' tools. They have a port of their
// own beside the one of the dashboard (--mcp-listen). The program is the real one
// (program.ts).
import { test, expect } from '@playwright/test';
import { agenity, anotherPage, dashboard, endAll, notBuilt, soon, types } from './program';

test.skip(notBuilt, 'the program is not built');
test.describe.configure({ timeout: 90_000 });
test.afterEach(endAll);

for (const mode of ['none', 'local'] as const) {
  for (const [who, from] of [['another website', 'foreign.localhost'], ['another port of this machine', 'localhost']]) {
    test(`a page on ${who} uses no tool, in the mode ${mode}`, async ({ page }) => {
      const a = await agenity(mode);
      const start = (name: string) => JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.spawn', arguments: { name, agent: 'sovereign-shell', cwd: a.work } } });
      const calls = { port: a.tools, rpc: start('by-rpc'), http: start('by-http'), socket: start('by-socket') };
      await page.goto(`http://${from}:${await anotherPage()}/`);
      const socket = await page.evaluate(async ({ port, rpc, http, socket }) => {
        await fetch(`http://localhost:${port}/mcp/rpc`, { method: 'POST', mode: 'no-cors', body: rpc });
        await fetch(`http://localhost:${port}/mcp`, { method: 'POST', mode: 'no-cors', body: http });
        return new Promise((done) => {
          const ws = new WebSocket(`ws://localhost:${port}/mcp/ws`);
          ws.onopen = () => ws.send(socket);
          ws.onmessage = () => done('answered');
          ws.onclose = () => done('refused');
        });
      }, calls);
      expect({ socket, agents: await a.names() }).toEqual({ socket: 'refused', agents: ['mine'] });

      // It was the caller that was refused, not the calls: an agent can make them.
      await dashboard(page, a, `http://localhost:${a.port}`);
      await types(page, a, 'credential', 'printenv CHEPHERD_TOKEN');
      await expect.poll(() => a.read('credential'), soon).not.toBe('');
      const headers = { Authorization: 'Bearer ' + a.read('credential'), 'content-type': 'application/json', Accept: 'application/json, text/event-stream' };
      for (const [path, body] of [['/mcp/rpc', calls.rpc], ['/mcp', calls.http]]) {
        const r = await fetch(`http://127.0.0.1:${a.tools}${path}`, { method: 'POST', headers, body });
        expect(r.status, await r.text()).toBe(200);
      }
      expect(await a.names()).toEqual(['by-http', 'by-rpc', 'mine']);
    });
  }
}
