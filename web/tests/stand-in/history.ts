// What the stand-in for the daemon says about the history of what agents did, the log, and what comes by itself (docs/adr/0069, 0060). Asked before
// everything else: see call.ts.
import { readFileSync } from 'node:fs';
import type { ServerResponse } from 'node:http';
import type { Call, Says } from './call';

const AUTOMATIONS = readFileSync(new URL('../automations.json', import.meta.url), 'utf8');
export const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

/** One step, as the daemon says it. */
export const step = (n: number, kind: string, extra: object = {}) => ({ n, at: ago(60 - n), kind, ...extra });
/** What an agent does with a ticket, from what it was told to the pull request. */
export const work = (ticket = 7) => [
  step(0, 'told', { of: 'agent', by: 'lead', title: `Take ticket ${ticket} and see that the order page shows all cakes` }),
  step(1, 'thought', { of: 'plan', title: 'Find why the list is short', more: '0 of 3' }),
  step(2, 'thought', { title: 'The page asks for ten cakes at once', more: 'and never for the next ten. That is why the list ends.' }),
  step(3, 'read', { of: 'ticket', ticket, title: 'The order page' }),
  step(4, 'read', { of: 'file', title: 'web/src/Cakes.svelte', count: 4 }),
  step(5, 'made', { of: 'file', title: 'web/src/Cakes.svelte', added: 12, removed: 3 }),
  step(6, 'called', { of: 'command', title: 'Runs the tests of the page', more: 'npm test', ok: false, why: '1 failed: the last cake has no picture' }),
  step(7, 'made', { of: 'file', title: 'web/src/Card.svelte', added: 2 }),
  step(8, 'called', { of: 'command', title: 'Runs the tests of the page', more: 'npm test', count: 2 }),
  step(9, 'said', { title: 'The order page shows all cakes now, also those without a picture.' }),
];
/** A finished agent, as GET /history says it. */
export const gone = (id: string, extra: object = {}) => ({
  id, name: id, team: 'shop', kind: 'agent', program: 'claude-code', program_name: 'Claude Code', model: 'Sonnet 5.2', by: '', began: ago(190), ended: ago(70), how: 'removed', first: 'Take ticket 7', says: 'The order page shows all cakes now.',
  tickets: [{ number: 7, title: 'The order page' }], tokens: 1_840_000, steps: 10, made: 2, called: 2, raw: true, ...extra,
});
/** Who did what, as GET /records says it. */
export const act = (n: number, extra: object = {}) => ({ id: `act-${n}`, at: ago(n * 7), who: 'Ada', side: 'person', does: 'has started the agent ben', team: 'shop', kind: 'agents', ...extra });

/** Its state: `api.of.history` in a test. */
export const history = () => ({
  past: [] as any[], // the finished ones, the newest first
  steps: {} as Record<string, any[]>, // by the ID of an agent
  parts: {} as Record<string, any>, // what else GET /history/{id} says of it: { made, called, left, agent }
  raw: {} as Record<string, string>,
  records: [] as any[],
  people: null as any[] | null, // several persons: [{ id, name, me }]
  lies: { agents: 0, steps_bytes: 0, records: 0, raw: 0, raw_bytes: 0 } as any, // null: this person does not see it
  automations: [] as any[],
  choices: JSON.parse(AUTOMATIONS).choices as any,
  interrupted: [] as string[],
  told: [] as any[], // bodies of the calls that make or change an automation
  takes: 0, // milliseconds until something of this answers
  no: '', // why nothing of this can be read
  streams: new Set<{ res: ServerResponse; agent: string }>(),
  /** An agent does something: whoever looks sees it. */
  does(id: string, one: any) {
    const all = (this.steps[id] ??= []);
    const at = all.findIndex((s) => s.n === one.n);
    if (at < 0) all.push(one); else all[at] = one;
    for (const to of this.streams) if (!to.agent || to.agent === id) says(to.res, id, to.agent ? [one] : all.slice(-6), this.parts[id]?.agent);
  },
  /** The three samples: by the clock with a run that goes on, with an event, and one of others. */
  comes() { this.automations = JSON.parse(AUTOMATIONS).automations.filter((a: any) => ['auto-1', 'auto-2', 'auto-3', 'auto-5'].includes(a.id)); },
});
const says = (res: ServerResponse, id: string, steps: any[], { by = '', account_of = by, program_name = 'Claude Code', theirs }: any = {}) => res.write(`event: steps\ndata: ${JSON.stringify({ id, name: id, team: 'shop', program_name, by, account_of, rev: Date.now(), steps: theirs ? [] : steps, theirs })}\n\n`);

const PAGE = /^\/history\/([^/]+)(\/raw)?$/, ONE = /^\/automations\/([^/]+)(?:\/(on|off|run|secret))?$/, RUN = /^\/automations\/([^/]+)\/runs\/([^/]+)\/stop$/, STOPS = /^\/sessions\/([^/]+)\/interrupt$/;
export function historySays(s: any, call: Call): Says {
  const is = s.of.history, { path, method, query, res } = call;
  if (!/^\/(history|records|automations)(\/|$)|^\/steps\/stream$/.test(path) && !STOPS.test(path)) return undefined;
  if (path === '/steps/stream') {
    if (is.no) return [{ error: is.no }, 503];
    const to = { res, agent: query.get('agent') ?? '' };
    res.writeHead(200, { 'content-type': 'text/event-stream' });
    is.streams.add(to);
    res.on('close', () => is.streams.delete(to));
    res.write(': hello\n\n');
    for (const [id, steps] of Object.entries<any[]>(is.steps)) if ((steps.length || is.parts[id]?.agent?.theirs) && (to.agent ? to.agent === id : s.sessions.some((a: any) => (a.agent_id || a.id) === id && !a.exited))) says(res, id, to.agent ? steps : steps.slice(-6), is.parts[id]?.agent);
    return true;
  }
  const answer = () => { try { return asked(s, is, call); } catch (why) { return [{ error: String(why) }, 500] as [unknown, number]; } };
  if (!is.takes) return answer();
  setTimeout(() => { const [what, status = 200] = answer() as [unknown, number?]; res.writeHead(status, { 'content-type': 'application/json' }); res.end(JSON.stringify(what)); }, is.takes);
  return true;

  function asked(s: any, is: any, { path, method, query, body }: Call): Says {
    const stops = STOPS.exec(path);
    if (stops) { is.interrupted.push(decodeURIComponent(stops[1])); return [{ ok: true }]; }
    if (is.no) return [{ error: is.no }, 503];
    const pages = (all: any[]) => {
      const before = query.get('before'), from = before ? all.findIndex((one) => one.id === before) + 1 : 0, most = Number(query.get('limit') ?? 50);
      const some = all.slice(from, from + most);
      return { some, next: from + most < all.length ? some.at(-1).id : '' }; // as the daemon: what comes in above moves nothing
    };
    const words = (query.get('q') ?? '').toLowerCase().split(/\s+/).filter(Boolean), has = (one: any) => words.every((w) => JSON.stringify(one).toLowerCase().includes(w));
    const since = query.get('since') ?? '', team = query.get('team') ?? '';
    if (path === '/history') {
      const kinds = query.get('kind')?.split(',') ?? [], person = query.get('person');
      const { some, next } = pages(is.past.filter((p: any) => has(p) && (!team || p.team === team) && (!kinds.length || kinds.includes(p.kind)) && (!since || p.ended >= since) && (!person || (p.by_id ?? '') === person)));
      return [{ agents: some, next, ...(is.people && !query.has('before') && { people: is.people }) }];
    }
    const one = PAGE.exec(path);
    if (one) {
      const id = decodeURIComponent(one[1]), live = s.sessions.find((a: any) => (a.agent_id || a.id) === id), past = is.past.find((p: any) => p.id === id);
      if (!live && !past) return [{ error: 'There is no such agent.' }, 404];
      if (one[2]) return is.raw[id] === undefined ? [{ error: 'Its program has written no record that Agenity can read.' }, 404] : (res.writeHead(200, { 'content-type': 'text/plain; charset=utf-8' }), res.end(is.raw[id]), true);
      const steps = is.steps[id] ?? [], { agent, ...more } = is.parts[id] ?? {};
      return [{
        agent: past ?? { id, name: live.name, team: live.team, kind: 'agent', program: live.agent_slug, program_name: 'Claude Code', model: 'Sonnet 5.2', account_of: '', began: ago(64), by: '', tickets: live.crew?.ticket ? [live.crew.ticket] : [], tokens: 640_000, steps: steps.length, made: 2, called: 2, raw: true, ...agent },
        steps, left: 0, rev: 1,
        made: [{ of: 'file', title: 'web/src/Cakes.svelte', added: 12, removed: 3, at: ago(55) }, { of: 'file', title: 'web/src/Card.svelte', added: 2, at: ago(53) }], called: [{ of: 'command', title: 'npm test', count: 3, failed: 1, at: ago(52) }, { of: 'agenity', title: 'Moves a ticket', count: 1, at: ago(51) }], ...more,
      }];
    }
    if (path === '/records/storage') return is.lies ? [is.lies] : [{ error: 'Not found' }, 404];
    if (path === '/records' || path === '/records/export') {
      const who = query.get('who') ?? '', kind = query.get('kind') ?? '';
      const all = is.records.filter((r: any) => has(r) && (!team || r.team === team) && (!kind || r.kind === kind) && (!since || r.at >= since) && (!who || (who === 'people' ? r.side === 'person' : who === 'agents' ? r.side === 'agent' : r.of === who)));
      if (path.endsWith('export')) { res.writeHead(200, { 'content-type': 'text/csv; charset=utf-8' }); res.end(['when,who,what', ...all.map((r: any) => `${r.at},${r.who},${r.does}`)].join('\n')); return true; }
      const { some, next } = pages(all);
      return [{ records: some, next, ...(is.people && !query.has('before') && { people: is.people }) }];
    }
    // ---- what comes by itself ----
    if (path === '/automations' && method === 'GET') return [{ automations: is.automations.filter((a: any) => !team || a.project.endsWith('/' + team)), choices: is.choices }];
    const made = (a: any, id: string) => ({ id, project: `https://git.example.org/crew/${a.team ?? 'shop'}`, owner: '', owner_name: 'Ada', mine: true, works: true, starts: a.when.clock ? `every day at ${a.when.clock.at}` : a.when.event ? 'something happens' : 'a call', today: { tokens: 0 }, runs: [], fails: 0, ...a });
    if (path === '/automations' && method === 'POST') { is.told.push(body); const a = made(body, `auto-${is.automations.length + 10}`); is.automations.push(a); return [a, 201]; }
    const run = RUN.exec(path);
    if (run) {
      const a = is.automations.find((x: any) => x.id === run[1]);
      for (const r of a.runs) if (r.id === run[2]) Object.assign(r, { state: 'stopped', ended: ago(0) });
      a.last = a.runs[0];
      return [a];
    }
    const [, id, does] = ONE.exec(path) ?? [], a = is.automations.find((x: any) => x.id === id);
    if (!a) return [{ error: 'There is no such automation.' }, 404];
    if (method === 'DELETE') { is.automations = is.automations.filter((x: any) => x !== a); return [{ ok: true }]; }
    if (method === 'PUT') { is.told.push(body); Object.assign(a, body, { starts: made(body, id).starts }); return [a]; }
    if (does === 'on' && a.proposed && (body as any)?.seen !== a.version) return [{ error: 'This one is only proposed, and everybody here can change it. Look at it as it is now, and say yes to that.' }, 400];
    if (does === 'on' || does === 'off') Object.assign(a, { active: does === 'on', works: does === 'on', proposed: undefined, off: undefined });
    if (does === 'run') { a.runs.unshift({ id: `run-${a.runs.length}`, why: 'somebody asked for it', state: 'runs', at: ago(0), began: ago(0), on: 'Claude Code with Sonnet', steps: [] }); a.last = a.runs[0]; }
    return does === 'secret' ? [{ secret: 'a-new-secret', automation: a }] : [a];
  }
}
