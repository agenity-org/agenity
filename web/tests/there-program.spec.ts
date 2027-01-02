// A person signs in at a service that they connect (docs/adr/0090), from end to end: the real program, the page that it serves, and a small service with tools
// that wants a sign-in. What the protocol allows and how Agenity meets a service that lies is proven in internal/connectors/there and internal/runtimehttp.
import { test, expect, type Page } from '@playwright/test';
import { createHash, randomUUID } from 'node:crypto';
import { createServer, type IncomingMessage } from 'node:http';
import { tooSmall } from './page';
import { endAll, listening, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
test.afterEach(endAll);

const text = async (req: IncomingMessage) => { const all: Buffer[] = []; for await (const one of req) all.push(one as Buffer); return Buffer.concat(all).toString(); };
/** A service with one tool, and who signs people in for it. With `known` it takes only a program that somebody has made known there by hand. */
async function lake(known = '') {
  const clients = new Map<string, string[]>(), codes = new Map<string, { client: string; back: string; challenge: string }>(), opens = new Set<string>(), renews = new Map<string, string>(), out: string[] = [], grants: string[] = [];
  const gives = (what: string) => { const one = `${what}-${randomUUID()}`; out.push(one); return one; };
  let at = '', login = '';
  at = `http://127.0.0.1:${await listening(createServer(async (req, res) => {
    const says = (is: unknown) => res.writeHead(200, { 'content-type': 'application/json' }).end(JSON.stringify(is));
    if (req.url === '/.well-known/oauth-protected-resource/mcp') { says({ resource: `${at}/mcp`, authorization_servers: [login], scopes_supported: ['boats:read', 'boats:rent'] }); return; }
    const body = await text(req), q = body ? JSON.parse(body) : {};
    if (!opens.has(req.headers.authorization?.replace('Bearer ', '') ?? '')) { res.writeHead(401, { 'www-authenticate': `Bearer resource_metadata="${at}/.well-known/oauth-protected-resource/mcp"` }).end(); return; }
    if (q.id === undefined) { res.writeHead(202).end(); return; }
    const answers: Record<string, unknown> = {
      initialize: { protocolVersion: '2025-06-18', capabilities: { tools: {} }, serverInfo: { name: 'lake', version: '1' } },
      'tools/list': { tools: [{ name: 'find_boat', description: 'Find a boat on the lake by its name.', annotations: { readOnlyHint: true }, inputSchema: { type: 'object' } }] },
    };
    says({ jsonrpc: '2.0', id: q.id, result: answers[q.method] });
  }))}`;
  login = `http://127.0.0.1:${await listening(createServer(async (req, res) => {
    const says = (is: unknown, status = 200) => res.writeHead(status, { 'content-type': 'application/json' }).end(JSON.stringify(is)), { pathname, searchParams: q } = new URL(req.url!, login);
    if (pathname === '/.well-known/oauth-authorization-server') {
      says({ issuer: login, authorization_endpoint: `${login}/authorize`, token_endpoint: `${login}/token`, ...(!known && { registration_endpoint: `${login}/register` }), revocation_endpoint: `${login}/revoke`, response_types_supported: ['code'], grant_types_supported: ['authorization_code', 'refresh_token'], code_challenge_methods_supported: ['S256'], token_endpoint_auth_methods_supported: ['none'], authorization_response_iss_parameter_supported: true });
      return;
    }
    const body = await text(req);
    if (pathname === '/register') { const is = JSON.parse(body), id = `client-${clients.size + 1}`; clients.set(id, is.redirect_uris); says({ ...is, client_id: id }, 201); return; }
    if (pathname === '/authorize') {
      const back = q.get('redirect_uri')!, client = q.get('client_id')!;
      if (!(known ? client === known : clients.get(client)?.includes(back)) || q.get('code_challenge_method') !== 'S256' || q.get('resource') !== `${at}/mcp`) { res.writeHead(400).end('not taken'); return; }
      const to = (more: Record<string, string>) => `${back}?${new URLSearchParams({ state: q.get('state')!, iss: login, ...more })}`.replaceAll('&', '&amp;'), code = gives('code');
      codes.set(code, { client, back, challenge: q.get('code_challenge')! });
      res.writeHead(200, { 'content-type': 'text/html' }).end(`<!doctype html><title>Lake</title><meta name="viewport" content="width=device-width"><h1>Lake</h1><p>Agenity wants: ${q.get('scope')}</p><a href="${to({ code })}">Yes</a> <a href="${to({ error: 'access_denied' })}">No</a>`);
      return;
    }
    const form = new URLSearchParams(body);
    if (pathname === '/token') {
      grants.push(form.get('grant_type')!);
      const one = codes.get(form.get('code') ?? ''), old = form.get('refresh_token') ?? '', client = form.get('client_id')!;
      codes.delete(form.get('code') ?? '');
      const good = form.get('resource') === `${at}/mcp` && (form.get('grant_type') === 'refresh_token' ? renews.get(old) === client
        : one?.client === client && one.back === form.get('redirect_uri') && one.challenge === createHash('sha256').update(form.get('code_verifier')!).digest('base64url'));
      renews.delete(old);
      if (!good) { says({ error: 'invalid_grant' }, 400); return; }
      const key = gives('opens'), next = gives('renews');
      opens.add(key); renews.set(next, client);
      says({ access_token: key, token_type: 'Bearer', expires_in: 3600, refresh_token: next, scope: 'boats:read boats:rent' });
      return;
    }
    if (pathname === '/revoke') { renews.delete(form.get('token')!); opens.clear(); res.writeHead(200).end(); return; }
    res.writeHead(404).end();
  }))}`;
  return { at, login: login.replace('http://', ''), out, grants, keysEnd: () => opens.clear(), ends: () => { opens.clear(); renews.clear(); }, opens };
}

const named = (page: Page, name: string) => page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name }));
async function types(page: Page, at: string) {
  const own = named(page, 'Your own connector');
  await expect(own.getByRole('radio', { name: 'Service' })).toBeChecked(soon);
  await own.getByLabel('Name', { exact: true }).fill('Lake');
  await own.getByLabel('Its address').fill(`${at}/mcp`);
  await own.getByRole('button', { name: 'Go on' }).click();
  await own.getByRole('button', { name: 'Try it' }).click(soon);
  return own;
}

for (const [screen, size] of [['phone', { width: 390, height: 844 }], ['computer', { width: 1440, height: 900 }]] as const) test(`a person signs in at a service, and it is connected until the service ends it, ${screen}`, async ({ page }, info) => {
  test.setTimeout(180_000);
  const errors: string[] = [], there = await lake(), a = await program('local'), sheet = named(page, 'Lake');
  const looks = (name: string) => page.screenshot({ path: info.outputPath(`there-${name}-${screen}.png`), animations: 'disabled' });
  const signIn = (of = sheet) => of.getByRole('button', { name: `Sign in at ${there.login}` });
  page.on('pageerror', (e) => errors.push(e.message));
  await page.setViewportSize(size);
  await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), a.token);
  await page.goto(`http://localhost:${a.port}/app/#/connectors/own`);

  await test.step('the try says that it wants a sign-in, and where', async () => {
    const own = await types(page, there.at), form = own.getByTestId('signs-in-there');
    await expect(own.getByTestId('own-gives')).toContainText('It wants you to sign in.', soon);
    await expect(form).toContainText('boats:read, boats:rent');
    await expect(form).toContainText('Agents use it in your name then, in each project where it is used, whoever gives them work.');
    await signIn(own).scrollIntoViewIfNeeded();
    expect(await tooSmall(form, 'button')).toEqual([]);
    expect(there.grants, 'before the click').toEqual([]);
    await expect(own.getByLabel(/^Key/), 'nobody has to type one').toHaveCount(0);
    await looks('1-try');
    await form.getByRole('button', { name: 'I have a key' }).click();
    await expect(own.getByLabel(/^Key/), 'who has one can').toBeVisible();
  });

  await test.step('who says no there finds the way to it again', async () => {
    await signIn(named(page, 'Your own connector')).press('Enter');
    await expect(page.getByText('Agenity wants: boats:read boats:rent')).toBeVisible(soon);
    await looks('2-there');
    await page.getByRole('link', { name: 'No' }).click();
    await expect(sheet.getByTestId('came-back')).toHaveText('You did not say yes there. Nothing is connected.', soon);
    await expect(sheet.getByTestId('connector-state')).toHaveText('not connected');
    await expect(signIn()).toBeVisible(soon);
    await looks('3-no');
  });

  await test.step('who says yes comes back to the sheet, and it is connected', async () => {
    await signIn().click();
    await page.getByRole('link', { name: 'Yes' }).click(soon);
    await expect(page.getByText('You are signed in, and Lake is connected.')).toBeVisible(soon);
    await expect(sheet.getByTestId('connector-state')).toHaveText('connected');
    await expect(sheet.getByTestId('connector-found')).toContainText('Tools works', soon);
    await expect(sheet.getByRole('listitem').filter({ hasText: `signed in at ${there.login}` }), 'and it says whose the agents use').toContainText('agents use it in your name');
    await expect(sheet.getByTestId('signs-in-there'), 'nobody has to sign in twice').toHaveCount(0);
    expect(page.url(), 'nothing of the sign-in stays in the address').toBe(`http://localhost:${a.port}/app/#/connectors/lake`);
    await looks('4-connected');
  });

  await test.step('a key that ends is renewed, and nobody sees anything of it', async () => {
    there.keysEnd();
    await sheet.getByRole('button', { name: 'Try it' }).click();
    await expect.poll(() => there.grants, soon).toEqual(['authorization_code', 'refresh_token']);
    await expect(sheet.getByTestId('connector-found')).toContainText('Tools works', soon);
    await expect(sheet.getByRole('button', { name: /^Sign in again/ })).toHaveCount(0);
  });

  await test.step('what the service has ended says so, and the same person signs in again', async () => {
    there.ends();
    await sheet.getByRole('button', { name: 'Try it' }).click();
    const again = sheet.getByRole('button', { name: 'Sign in to Lake again' });
    await expect(again).toBeVisible(soon);
    await expect(sheet.getByTestId('connector-found')).toContainText('Lake has ended the sign-in.');
    await expect(signIn(), 'the way is at the account').toHaveCount(0);
    await looks('5-ended');
    await again.click();
    await signIn().click(soon);
    await page.getByRole('link', { name: 'Yes' }).click(soon);
    await expect(sheet.getByTestId('connector-found')).toContainText('Tools works', soon);
    await expect(again).toHaveCount(0);
    await expect(sheet.getByRole('listitem').filter({ hasText: `signed in at ${there.login}` }), 'it is the same account').toHaveCount(1);
    await looks('6-again');
  });

  await test.step('what is taken away here ends there too', async () => {
    expect(there.opens.size).toBe(1);
    await sheet.getByRole('button', { name: 'Remove Lake', exact: true }).click();
    await sheet.getByRole('button', { name: 'Yes, remove Lake' }).click();
    await expect.poll(() => there.opens.size, soon).toBe(0);
  });

  expect(there.out.filter((one) => a.said.includes(one)), 'what the program has written').toEqual([]);
  expect(errors, 'errors on the page').toEqual([]);
});

test('a service that knows only programs that somebody has registered there asks for what it gave', async ({ page }, info) => {
  const there = await lake('boats-42'), a = await program('local'), sheet = named(page, 'Lake');
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), a.token);
  await page.goto(`http://localhost:${a.port}/app/#/connectors/own`);
  const own = await types(page, there.at), form = own.getByTestId('signs-in-there'), goes = form.getByRole('button', { name: `Sign in at ${there.login}` });
  await expect(form.getByLabel('Address to come back to', { exact: true })).toHaveValue(`http://localhost:${a.port}/api/v1/connectors/signed-in`, soon);
  await goes.click();
  await expect(form).toContainText('The client ID is missing.');
  await form.getByLabel('Client ID').fill('boats-42');
  await expect(form).not.toContainText('The client ID is missing.');
  await goes.scrollIntoViewIfNeeded();
  await page.screenshot({ path: info.outputPath('there-7-typed-computer.png'), animations: 'disabled' });
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.screenshot({ path: info.outputPath('there-8-dark-computer.png'), animations: 'disabled' });
  await goes.click();
  await page.getByRole('link', { name: 'Yes' }).click(soon);
  await expect(sheet.getByTestId('connector-found')).toContainText('Tools works', soon);
});
