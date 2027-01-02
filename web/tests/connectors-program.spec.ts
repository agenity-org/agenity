// Three made-up providers with the real program (docs/adr/0077): one for the voice, one for a place, one for the sign-in. Agenity has never heard of
// them. Each is a folder with one file, that a person brings on the page; then it is tried, added, and does its work.
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, type IncomingMessage } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { bar } from './page';
import { endAll, listening, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
test.describe.configure({ timeout: 180_000 });
let folder: string;
test.beforeEach(() => { folder = mkdtempSync(join(tmpdir(), 'agenity-connector-')); });
test.afterEach(async () => { await endAll(); rmSync(folder, { recursive: true, force: true }); });

const body = async (req: IncomingMessage) => { const all: Buffer[] = []; for await (const one of req) all.push(one as Buffer); return Buffer.concat(all).toString('latin1'); };
/** A service at an address of its own, which takes only the key "good". `says` is its answer by the way, and gets the body. */
async function service(says: Record<string, (sent: string, at: string) => unknown>) {
  const heard: { way: string; sent: string }[] = [];
  let at = '';
  const port = await listening(createServer(async (req, res) => {
    const way = `${req.method} ${req.url!.split('?')[0]}`, sent = await body(req), answer = says[way];
    if (!way.includes('/.well-known/') && req.headers.authorization !== 'Bearer good') { res.writeHead(401).end(); return; }
    heard.push({ way, sent });
    if (!answer) { res.writeHead(404).end(); return; }
    res.writeHead(200, { 'content-type': 'application/json' }).end(JSON.stringify(answer(sent, at)));
  }));
  at = `http://127.0.0.1:${port}`;
  return { at, heard };
}
/** What its author has written: nothing but this. */
function file(name: string, gives: string) {
  const at = join(folder, name.toLowerCase());
  mkdirSync(at);
  writeFileSync(join(at, 'connector.yaml'), `version: agenity.org/v1
kind: connector
id: ${name.toLowerCase()}
name: ${name}
about: ${name} is made up for a test.
gives:
  - ${gives}
asks:
  - {id: account, name: ${name} account, fields: [{id: key, name: Key, secret: true}]}
faults:
  - {status: 401, says: ${name} does not know this key.}
`);
  return at;
}
const side = (page: Page, name: string) => page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name }));
/** The person brings it on the page, and sees each thing that they shall see before they say yes. */
async function brings(page: Page, name: string, at: string, talks: string, kind: string, works: string | RegExp) {
  await page.getByRole('link', { name: 'Add a connector' }).click();
  await side(page, 'Add a connector').getByRole('link', { name: /^Your own/ }).click();
  const own = side(page, 'Your own connector');
  await own.getByRole('radio', { name: 'Folder' }).check();
  await own.getByLabel('Folder on this computer').setInputFiles(at);
  await own.getByRole('button', { name: 'Read it' }).click();
  await expect(own.getByTestId('own-gives')).toContainText(kind);
  await expect(own.getByTestId('own-talks'), 'an address that nothing encrypts stands there as one').toHaveText(talks);
  await own.getByLabel('Key').fill('wrong');
  await own.getByRole('button', { name: 'Try it' }).click();
  await expect(own.getByTestId('own-gives')).toContainText(`${name} does not know this key.`, soon);
  await own.getByLabel('Key').fill('good');
  await own.getByRole('button', { name: 'Try it' }).click();
  await expect(own.getByTestId('own-gives')).toContainText(works, soon);
  await own.getByRole('button', { name: 'Add it', exact: true }).click();
  await expect(side(page, name).getByTestId('connector-state')).toHaveText('connected', soon);
  await side(page, name).getByRole('button', { name: 'Close' }).click();
}

test('a provider that nobody has heard of is a file, and does its work', async ({ page }, info) => {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  const voice = await service({ 'POST /v1/audio/transcriptions': () => ({ text: 'The bridge is open.' }), 'POST /v1/audio/speech': () => 'a sound' });
  const place = await service({ 'GET /programs': () => ({ programs: [] }), 'POST /programs': () => ({ id: 'p1', state: 'waiting' }), 'GET /programs/p1': () => ({ id: 'p1', state: 'waiting' }), 'DELETE /programs/p1': () => ({}) });
  const signIn = await service({
    'GET /.well-known/openid-configuration': (_, at) => ({ issuer: at, authorization_endpoint: `${at}/in`, token_endpoint: `${at}/token`, jwks_uri: `${at}/keys` }),
    'GET /Users': () => ({ totalResults: 2, Resources: [{ id: '1', userName: 'anna' }, { id: '2', userName: 'ben' }] }),
  });
  // An agent at a place of others finds its Agenity over a hub. Nobody has to answer there for the order.
  const a = await program('none', { AGENITY_HUB_URL: 'http://127.0.0.1:9' });
  const ask = (path: string, init: RequestInit = {}) => fetch(`http://127.0.0.1:${a.port}/api/v1${path}`, init);

  await page.goto(`http://127.0.0.1:${a.port}/app/#/connectors`);
  await expect(bar(page)).toBeVisible(soon);
  await brings(page, 'Dale', file('Dale', `{kind: voice, address: "${voice.at}/v1", listens: {model: ear}, speaks: {model: mouth, voices: [anna]}}`), voice.at, 'Voice', 'Voice works');
  await brings(page, 'Fell', file('Fell', `{kind: place, form: places, address: "${place.at}", trust: own, for: [agents], internet: true}`), place.at, 'Places for agents', 'Places for agents works');
  await brings(page, 'Gill', file('Gill', `{kind: sign-in, address: "${signIn.at}", people: {form: scim, address: "${signIn.at}"}}`), signIn.at, 'Sign-in', 'It knows 2 people.');
  await page.screenshot({ path: info.outputPath('connectors-real.png') });

  await test.step('the voice writes down what somebody says', async () => {
    const pick = { voice: 'dale', place: 'dale' };
    const chosen = await ask('/voice', { method: 'PUT', body: JSON.stringify({ listen: pick, speak: pick }) });
    expect(chosen.status, await chosen.text()).toBe(200);
    const said = await ask('/speech/listen?language=en', { method: 'POST', body: 'RIFF' });
    expect(await said.json()).toEqual({ text: 'The bridge is open.' });
    expect(voice.heard.at(-1)!.sent, 'with the model of its file').toContain('ear');
  });
  await test.step('an agent is ordered at the place', async () => {
    const begun = await ask('/sessions', { method: 'POST', body: JSON.stringify({ name: 'ann', agent: 'claude-code', place: 'fell' }) });
    expect(begun.status, await begun.text()).toBe(201);
    expect(JSON.parse(place.heard.find((one) => one.way === 'POST /programs')!.sent)).toMatchObject({ arguments: ['agenity', 'elsewhere'], stays: true });
  });
  await test.step('all of it is there after a new start', async () => {
    await a.restart('SIGTERM');
    const { connectors } = await (await ask('/connectors')).json();
    expect(connectors.filter((c: any) => c.origin === 'own').map((c: any) => [c.id, c.accounts.length]).sort()).toEqual([['dale', 1], ['fell', 1], ['gill', 1]]);
    expect(await (await ask('/speech/listen?language=en', { method: 'POST', body: 'RIFF' })).json()).toEqual({ text: 'The bridge is open.' });
  });
  await test.step('one that goes takes its account along', async () => {
    await page.goto(`http://127.0.0.1:${a.port}/app/#/connectors/gill`);
    await side(page, 'Gill').getByRole('button', { name: 'Take the whole connector away' }).click(soon);
    await page.getByRole('dialog', { name: 'Take Gill away?' }).getByRole('button', { name: 'Take it away' }).click();
    await expect(page.getByRole('link', { name: /^Gill/ })).toHaveCount(0, soon);
    const { connectors } = await (await ask('/connectors')).json();
    expect(connectors.map((c: any) => c.id)).not.toContain('gill');
  });
  expect(errors, 'errors on the page').toEqual([]);
});
