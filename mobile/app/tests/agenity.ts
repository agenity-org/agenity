// An Agenity for the tests of the screens: it serves the app as a page, and answers what a phone
// may ask for (internal/runtimehttp/phones.go), with the state that a test gives it.
import { test as base, expect, type Page } from '@playwright/test';
import { readFileSync, existsSync } from 'node:fs';
import { createServer, type ServerResponse } from 'node:http';
import { extname, join } from 'node:path';
import { countsOf, does, itemOf, listOf } from './inbox';
import { numbersOf } from './numbers';
import { boardOf } from './tables';
import { goneOf, pastOf } from './past';
import { shelvesSay, type Shelves } from './shelves';
import { courseOf, homes, type Memory } from './projects';

const DIST = join(__dirname, '../dist');
const KINDS: Record<string, string> = { '.html': 'text/html', '.js': 'text/javascript', '.json': 'application/json', '.png': 'image/png', '.ico': 'image/x-icon', '.ttf': 'font/ttf' };
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

/** Half of a conversation aloud, as Agenity has it: nobody there does it, or its natural voice. */
const NOBODY = { name: '', languages: [] as string[], voices: [] as string[], state: 'ready' };
export const NATURAL = { voice: 'better', place: 'iogrid', name: 'Natural voice', languages: ['en', 'de'], voices: ['savannah', 'wyatt'], state: 'ready' };
/** Of a WAV that the phone has sent: its seconds, those before somebody speaks in it, and those in which somebody does. */
function measured(wav: Buffer) {
  const loud: number[] = [];
  for (let at = 44; at + 640 <= wav.length; at += 640) for (let i = at; i < at + 640; i += 2) if (Math.abs(wav.readInt16LE(i)) > 3000) { loud.push((at - 44) / 32000); break; } // in pieces of 20 ms
  return { seconds: wav.readUInt32LE(40) / 32000, quiet: loud[0] ?? -1, loud: loud.length * 0.02 };
}
/** A quiet WAV of a tenth of a second, whose maker did not know its size when it began. The words stand in it, so that a test can read what is heard. */
function sound(text: string) {
  const words = Buffer.from(text), pad = words.length % 2, head = Buffer.alloc(44 + words.length + pad + 8), samples = Buffer.alloc(4800);
  head.write('RIFF', 0); head.writeUInt32LE(0xffffffff, 4); head.write('WAVEfmt ', 8); head.writeUInt32LE(16, 16);
  head.writeUInt16LE(1, 20); head.writeUInt16LE(1, 22); head.writeUInt32LE(24000, 24); head.writeUInt32LE(48000, 28); head.writeUInt16LE(2, 32); head.writeUInt16LE(16, 34);
  head.write('LIST', 36); head.writeUInt32LE(words.length, 40); words.copy(head, 44); head.write('data', head.length - 8); head.writeUInt32LE(0xffffffff, head.length - 4);
  for (let i = 0; i < 2400; i++) samples.writeInt16LE(Math.round(Math.sin(i / 10) * 900), i * 2);
  return Buffer.concat([head, samples]);
}

/** What a list says of something that waits for a yes. */
const short = (a: any) => ({ id: a.id, title: a.title, from: a.from, team: a.project, at: a.at });

export type State = ReturnType<typeof usual>;
export function usual() {
  return {
    up: true, slow: 0, refuses: '', held: null as null | (() => void)[], // the answers to a phone that comes in, while they are held back
    speech: { listen: NOBODY, speak: NOBODY }, made: [] as { text: string; voice?: string }[], fails: null as null | 'busy' | 'silent', // what its voice had to say
    sounds: [] as { language: string | null; before: string; kind?: string; seconds: number; quiet: number; loud: number; at: number }[], understands: [] as (string | Promise<string>)[], // what it hears, and what it finds in that, one after the other
    talks: 0, // when the last conversation aloud began, on whatever device
    numbers: null as null | { now: number; projects: Record<string, any>; top: any; then: null | ((at: number) => any); fails: number }, // null: it does not count them yet (numbers.ts)
    homes: homes(), courses: { bookshop: courseOf('shop').answer, 'garden-sensors': { cards: [], days: [] } } as Record<string, any>, // as Home and State get them
    memory: null as null | Memory, // null: an Agenity in which phones cannot ask for it
    waited: null as null | { open: number; days: { day: string; asked: number; hours: number }[] }, // the same
    boards: null as null | Record<string, any>, // null: an Agenity that does not give its board to a phone (tables.ts)
    library: null as null | Shelves, // null: an Agenity that has no artifacts for a phone, and can neither list the files nor say what one has connected (shelves.ts)
    sheets: {} as Record<string, object>, // none: this Agenity cannot tell more of a ticket than its way
    pictures: true, // whether the ones that somebody has shown are still there
    mine: [] as any[], // what the person has said and kept (docs/adr/0042), the newest first
    mineIs: { place: 'folder', off: false, shared: [] as string[], several: false }, mineFinds: {} as Record<string, any>, mineSent: [] as [string, string, any][],
    sent: [] as { to: string; body: string; place?: object }[], // what the person has written, and where they were (docs/adr/0019)
    asks: [] as any[], steps: {} as Record<string, any>, gave: [] as any[], // what waits for a yes, the runs of steps among it, and the answers that the Inbox got
    inbox: [] as any[], done: [] as any[], did: {} as Record<string, any>, // what else stands in the Inbox, what is over, and what the person did with something that is still there (inbox.ts)
    tells: Object.fromEntries(['question', 'approval', 'task', 'answer', 'look', 'news'].map((kind) => [kind, { home: kind !== 'news', bell: true, phone: kind !== 'news' && kind !== 'look' }])) as Record<string, Record<string, boolean>>,
    answered: [] as { id: string; what: string; text?: string; zone?: number; for?: string }[], // what the person has done on Home
    asked: [] as string[], here: [] as string[], named: '', address: '', rings: undefined as undefined | boolean, old: false, before: false, // old: an Agenity of 0.35.2; before: one that has a Home and no Inbox
    read: {} as Record<string, string>, past: pastOf(), // what agents did (past.ts). One from before keeps nothing of it
    chats: [
      { name: 'Agenity', team: 'Agenity', itself: true, unread: 0, program: 'claude-code', model: 'claude-opus-5-6', account: 'Claude 1', last: { text: 'Bookshop is at 24 of 41 points. The lead asks you about the shipping cost.', at: ago(4) } },
      { id: 'id-ada', name: 'ada', team: 'bookshop', lead: true, unread: 1, last: { text: 'Shall the shipping cost be shown before the sign-in?', at: ago(2) } },
      { id: 'id-kim', name: 'kim', team: 'bookshop', unread: 0, state: 'works', last: { by_person: true, text: 'Please look at the search again', at: ago(50) } },
      { id: 'id-noor', name: 'noor', team: 'garden-sensors', lead: true, unread: 0, state: 'stopped', last: { text: 'The first sensor sends its values.', at: ago(60 * 27) } },
    ] as any[],
    said: {
      Agenity: [
        { id: 'a1', by_person: true, body: 'How far is the bookshop?', at: ago(5) },
        { id: 'a2', body: 'Bookshop is at 24 of 41 points. The lead asks you about the shipping cost.', at: ago(4) },
      ],
      ada: [
        { id: 'm1', by_person: true, body: 'Build a small shop for used books. People should find a book in under ten seconds.', at: ago(60 * 26) },
        { id: 'm2', body: 'I have read the repository. The plan:\n\n1. **Catalog** with a search, 8 points\n2. **Basket** and order, 13 points\n3. Pay by link, 5 points\n\nKim takes the search, and I do the rest. See #12.', at: ago(60 * 25), repo: 'https://git.example/ada/bookshop' },
        { id: 'm3', body: 'Work goes on from the plan “Claude 2”.', at: ago(60 * 3), kind: 'shift' },
        { id: 'm4', by_person: true, body: 'Good. Keep the pages light, please.', at: ago(30) },
        { id: 'm5', body: 'Done: the start page is 40 kB now.\n\n```\nindex.html   12 kB\napp.js       28 kB\n```', at: ago(20) },
        { id: 'm6', body: 'Shall the shipping cost be shown before the sign-in?', at: ago(2), kind: 'question' },
      ],
      kim: [{ id: 'k1', by_person: true, body: 'Please look at the search again', at: ago(50) }],
      noor: [{ id: 'n1', body: 'The first sensor sends its values.', at: ago(60 * 27) }],
    } as Record<string, any[]>,
    raci: {
      bookshop: {
        team: 'bookshop', lead: 'ada', goal: 'A small shop for used books, in which everybody finds a book in under ten seconds.',
        who: [{ name: 'person' }, { name: 'ada', model: 'claude-opus-5-6', leads: true }, { name: 'kim', model: 'moonshotai/kimi-k2.5', model_name: 'Kimi K2.5' }],
        rows: [
          { role: 'tech-lead', name: 'Tech Lead', parts: { person: 'I', ada: 'RA' } },
          { role: 'developer', name: 'Developer', parts: { ada: 'A', kim: 'R' } },
          { role: 'product-owner', name: 'Product Owner', parts: { person: 'A', ada: 'R', kim: 'C' } },
        ],
      },
    } as Record<string, any>,
    progress: {
      bookshop: {
        repo: 'https://git.example/ada/bookshop',
        tickets: Array.from({ length: 14 }, (_, i) => ({
          number: i + 1, title: ['Search finds a book by its title', 'Basket keeps its books', 'Pay by link', 'Start page under 50 kB', 'Pictures load late', 'Order by letter', 'Books by weight'][i % 7], points: [3, 5, 2, 3, 1, 3, 3][i % 7], url: `https://git.example/ada/bookshop/issues/${i + 1}`,
          column: i < 8 ? 'completed' : i < 10 ? 'in-progress' : i < 11 ? 'uat' : 'backlog', created: ago(60 * 24 * 6 - i), ...(i < 8 ? { closed_at: ago(60 * 24 * (5 - i * 0.6)) } : {}),
        })),
        agents: [{ name: 'ada', worth_usd: 11.4, tokens: 9e6 }, { name: 'kim', usd_used: 0.82, tokens: 2e6 }],
      },
      'garden-sensors': { tickets: [], agents: [] },
    } as Record<string, any>,
    rooms: {
      bookshop: [
        { id: 'r3', author: 'kim', recipients: ['ada'], body: 'The search answers in 40 ms. Ready for your eyes: #9', created_at: ago(12), kind: 'message' },
        { id: 'r2', author: 'ada', recipients: ['kim'], body: 'Please take the search. `books.go` has the start of it.', created_at: ago(90), kind: 'message' },
        { id: 'r1', author: 'operator', recipients: ['ada'], body: 'Build a small shop for used books.', created_at: ago(60 * 26), kind: 'message' },
      ],
    } as Record<string, any[]>,
  };
}

export type Agenity = { at: string; state: State; news(kind?: string, data?: object): void; answers(to: string, body: string, more?: object): void; away(is: boolean): void };
let count = 0;

export const test = base.extend<{ agenity: Agenity; app: (path?: string) => Promise<Page> }>({
  agenity: async ({}, use) => {
    const state = usual(), ears = new Set<ServerResponse>();
    const json = (r: ServerResponse, status: number, body: object) => { r.writeHead(status, { 'content-type': 'application/json' }); r.end(JSON.stringify(body)); };
    const server = createServer((q, r) => {
      const url = new URL(q.url!, 'http://x'), path = decodeURIComponent(url.pathname);
      if (!path.startsWith('/api/')) {
        const file = join(DIST, path), is = existsSync(file) && extname(file) ? file : join(DIST, 'index.html');
        r.writeHead(200, { 'content-type': KINDS[extname(is)] ?? 'application/octet-stream' });
        return r.end(readFileSync(is));
      }
      if (!state.up) return q.socket.destroy();
      state.asked.push(`${q.method} ${path}${url.search}`);
      const got: Buffer[] = [];
      q.on('data', (d) => got.push(d)).on('end', async () => {
        if (state.slow) await new Promise((go) => setTimeout(go, state.slow));
        const body = Buffer.concat(got), [, , , what, name, part] = path.split('/');
        if (path === '/api/v1/speech/listen') {
          state.sounds.push({ language: url.searchParams.get('language'), before: decodeURIComponent(String(q.headers['x-said-before'] ?? '')), kind: q.headers['content-type'], ...measured(body), at: Date.now() });
          if (state.fails === 'silent') return;
          if (state.fails) return json(r, 502, { error: `${state.speech.listen.name} does not answer.` });
          return void Promise.resolve(state.understands.shift() ?? '').then((text) => json(r, 200, { text }));
        }
        const given = body.length ? JSON.parse(body.toString()) : {};
        if (path === '/api/v1/events/stream') { r.writeHead(200, { 'content-type': 'text/event-stream' }); r.write(': hello\n\n'); ears.add(r); r.on('close', () => ears.delete(r)); return; }
        if (what === 'phone' && q.method === 'PUT' && state.held) { const answer = () => { state.named = given.name; json(r, 200, { ok: true }); }; state.held.push(answer); return; }
        if (what === 'here' && !state.old) { state.here.push(given.with); return json(r, 200, { ok: true }); }
        if (what === 'phone') { if (q.method === 'PUT') { if (state.refuses) return json(r, 409, { error: state.refuses }); if (given.name) state.named = given.name; if ('rings' in given) state.rings = given.rings; return json(r, 200, { ok: true, ...(state.old ? {} : { rings: given.rings }) }); } return json(r, 200, { name: state.named || 'Ada’s phone', version: '0.33.0', ...(state.address && { address: state.address }) }); }
        if (path === '/api/v1/speech') return json(r, 200, state.speech);
        if (path === '/api/v1/speech/say') {
          state.made.push(given);
          if (state.fails === 'silent') return;
          if (state.fails) return json(r, 502, { error: `${state.speech.speak.name} does not answer.` });
          r.writeHead(200, { 'content-type': 'audio/wav' });
          return r.end(sound(given.text));
        }
        if (path === '/api/v1/speech/begin' && !state.old) { state.talks++; news(); return json(r, 200, { since: state.talks }); }
        if (what === 'chats' && !name) return json(r, 200, { chats: state.old || state.before ? state.chats.map(({ id, ...c }) => c) : state.chats, ...(state.old ? {} : { talks: state.talks, for_you: state.homes.all.questions.length, approvals: state.asks.map(short), ...(state.before ? {} : { inbox: countsOf(state) }) }) });
        if (what === 'chats' && part === 'read') { state.read[name] = given.at; const c = state.chats.find((x) => x.name === name); if (c) c.unread = 0; return json(r, 200, { ok: true }); }
        if (what === 'chats' && q.method === 'POST') {
          if (state.refuses) return json(r, 409, { error: state.refuses });
          const m = { id: `p${++count}`, by_person: true, body: given.body, at: new Date().toISOString() };
          state.sent.push({ to: name, body: given.body, place: given.place });
          (state.said[name] ??= []).push(m); news();
          return json(r, 201, m);
        }
        if (what === 'chats') return json(r, 200, { messages: state.said[name] ?? [], ...(state.old ? {} : { off: !!state.mineIs.off }) });
        if (what === 'home' && !state.old) {
          if (q.method === 'POST') return json(r, 200, { ok: true });
          const home = state.homes[url.searchParams.get('project') ?? 'all'];
          if (!home) return json(r, 404, { error: 'There is no such project any more.' });
          home.approvals = url.searchParams.has('at') ? [] : state.asks.filter((a) => home.all || a.project === home.name).map(short);
          return json(r, 200, url.searchParams.has('at') ? { ...home, past: true, now: url.searchParams.get('at'), questions: home.questions.slice(0, 1), look: [], news: [], decided: [] } : home);
        }
        if (path === '/api/v1/progress' && state.numbers) return json(r, ...numbersOf(state, url.searchParams));
        if (what === 'inbox' && !state.old && !(state.before && !state.asks.some((a) => a.id === name))) {
          if (!name) return json(r, 200, listOf(state, url.searchParams));
          if (name === 'tells') { for (const [kind, at] of Object.entries(given)) Object.assign(state.tells[kind], at); return json(r, 200, state.tells); }
          const is = itemOf(state, name);
          if (q.method === 'GET') return is ? json(r, 200, is) : json(r, 404, { error: 'This is not there any more.' });
          const [status, answer] = does(state, name, part, given);
          news();
          return json(r, status, answer);
        }
        if (what === 'history' && !part && !state.old && !state.before) return !name ? json(r, 200, goneOf(state.past, url.searchParams)) : state.past[name] ? json(r, 200, state.past[name]) : json(r, 404, { error: 'There is no such agent.' });
        if (what === 'crew' && !state.old) return json(r, 200, { agents: state.chats.filter((c) => !c.itself).map((c) => ({ name: c.name, team: c.team, roles: (state.raci[c.team]?.rows ?? []).filter((row: any) => /R/.test(row.parts[c.name] ?? '')).map((row: any) => row.name), ticket: state.homes.all.work.find((w: any) => w.name === c.name)?.ticket })) });
        const [, run] = url.pathname.match(/^\/api\/v1\/steps\/runs\/([^/]+)$/) ?? [];
        if (run) return state.steps[run] ? json(r, 200, state.steps[run]) : json(r, 404, { error: 'There is no such run.' });
        if (what === 'for-you' && !state.old && q.method === 'POST') {
          if (state.refuses) return json(r, 409, { error: state.refuses });
          state.answered.push({ id: name, what: part, ...given });
          for (const h of Object.values(state.homes)) for (const list of ['questions', 'look']) h[list] = h[list].filter((x: any) => x.id !== name);
          news();
          return json(r, 201, part === 'keep' ? { ok: true, item: { id: name, kind: 'look', how: 'kept for me' } } : { id: `p${++count}` });
        }
        if (what === 'mine' && !state.old) {
          const it = state.mine.find((x) => x.id === name), away = { error: 'There is nothing at this place that you can read.' };
          if (q.method !== 'GET') state.mineSent.push([q.method!, name ?? '', given]);
          if (state.refuses) return json(r, 422, { error: state.refuses });
          if (name === 'along' || (!name && q.method === 'DELETE')) return json(r, 404, { error: 'A phone cannot ask for this.' });
          if (name === 'search') return json(r, 200, state.mineFinds[url.searchParams.get('q')!] ?? { results: [], near: [] });
          if (name === 'off-the-record') { state.mineIs.off = given.off; news(); return json(r, 200, { off: given.off }); }
          const holds = given.team ? { project: `https://git.example/ada/${given.team}`, team: given.team } : { project: undefined, team: undefined };
          if (!name && q.method === 'GET') return json(r, 200, { things: state.mine, ...state.mineIs });
          if (!name) { const one = { id: `own-${++count}`, kind: 'said', text: given.text, ...holds, at: new Date().toISOString() }; state.mine.unshift(one); return json(r, 201, one); }
          if (!it) return json(r, 404, away);
          for (const m of Object.values(state.said).flat()) if (m.noted) m.noted = m.noted.filter((n: any) => n.id !== name || q.method !== 'DELETE').map((n: any) => (n.id === name && 'team' in given ? { ...n, ...holds } : n));
          if (q.method === 'DELETE') { state.mine = state.mine.filter((x) => x !== it); news(); return json(r, 200, { things: 1, files: it.files?.length ?? 0, stays: [...(it.message ? ['conversation'] : []), 'maker', 'copies'] }); }
          Object.assign(it, 'team' in given ? holds : {}, given.text ? { text: given.text } : {}, { changed: new Date().toISOString() });
          return json(r, 200, it);
        }
        if (what === 'teams' && part === 'course' && !state.old) { const is = state.courses[name] ?? { cards: [], days: [] }; return json(r, 200, typeof is === 'function' ? is(url.searchParams.get('since') ?? '') : is); }
        if (what === 'teams' && part === 'waited' && state.waited) return json(r, 200, state.waited);
        if (what === 'teams' && path.includes('/pictures/')) { const is = state.pictures; r.writeHead(is ? 200 : 404, { 'content-type': is ? 'image/png' : 'text/plain' }); return r.end(is ? readFileSync(join(__dirname, '../assets/icon.png')) : '404 page not found'); }
        if (what === 'teams' && part === 'tickets' && state.sheets[path.split('/').at(-1)!]) return json(r, 200, state.sheets[path.split('/').at(-1)!]);
        const shelf = shelvesSay(state, q.method!, path, url.searchParams, r);
        if (shelf) return shelf === true ? undefined : json(r, shelf[1] ?? 200, shelf[0] as object);
        if (what === 'teams' && part === 'memory' && state.memory) {
          const of = path.split('/')[6], { library, search, open, related } = state.memory, q = url.searchParams.get('q') ?? '', id = url.searchParams.get('id') ?? '';
          const is = !of ? library : of === 'search' ? search[q] ?? { results: [], unknown: [q] } : (of === 'open' ? open : related)[id];
          return is ? json(r, 200, is) : json(r, 404, { error: 'There is nothing at this place that you can read.' });
        }
        if (what === 'teams' && part === 'board') return json(r, ...boardOf(state, name, url.searchParams.get('all') === '1'));
        if (what === 'teams' && !name) return json(r, 200, { teams: Object.keys(state.progress) });
        if (what === 'teams' && part === 'messages') return json(r, 200, { messages: state.rooms[name] ?? [] });
        if (what === 'teams' && part === 'progress') return json(r, 200, state.progress[name] ?? { tickets: [], agents: [] });
        if (what === 'teams' && part === 'raci') return json(r, 200, state.raci[name] ?? { team: name, who: [], rows: [] });
        json(r, 404, { error: 'A phone cannot ask for this.' });
      });
    });
    const news = (kind = 'chats', data: object = {}) => { for (const ear of ears) ear.write(`event: ${kind}\ndata: ${JSON.stringify(data)}\n\n`); };
    await new Promise<void>((go) => server.listen(0, '127.0.0.1', go));
    const at = `http://127.0.0.1:${(server.address() as any).port}`;
    await use({
      at, state, news,
      answers(to, body, more = {}) { (state.said[to] ??= []).push({ id: `b${++count}`, body, at: new Date().toISOString(), ...more }); const c = state.chats.find((x) => x.name === to); if (c) { c.last = { text: body, at: new Date().toISOString() }; c.unread++; } news(); },
      away(is) { state.up = !is; if (is) { for (const ear of ears) ear.destroy(); server.closeAllConnections(); } },
    });
    server.closeAllConnections();
    await new Promise((go) => server.close(go));
  },
  /** The app on a phone that is connected already. */
  app: async ({ page, agenity }, use) => {
    const wrong: string[] = [];
    page.on('pageerror', (e) => wrong.push(e.message));
    await use(async (path = '/agents') => {
      await page.addInitScript(() => { if (!localStorage.getItem('left')) { localStorage.setItem('connection', '{"connected":"test"}'); if (!localStorage.getItem('liked')) localStorage.setItem('liked', '{"tells":false}'); } });
      await page.goto(agenity.at + path);
      return page;
    });
    expect(wrong, 'errors in the app').toEqual([]);
  },
});
export { expect };
