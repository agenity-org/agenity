// What the stand-in for the daemon says about the connectors (docs/adr/0077): those that come with Agenity as the daemon gives them (web/tests/connectors.json),
// with the accounts of the test. What a file may hold, what a try does and who may change what is proven there (internal/connectors, internal/runtimehttp).
// Asked before everything else: see call.ts.
import { existsSync, readFileSync } from 'node:fs';
import type { Call, Says } from './call';

export const COMES = JSON.parse(readFileSync(new URL('../connectors.json', import.meta.url), 'utf8'));
const SIGN = Buffer.from('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" rx="6" fill="#1b7f79"/><path d="M6 17 12 6l6 11z" fill="#fff"/></svg>');

/** What the Git services that come with Agenity say of themselves, as GET /api/v1/setup does. What they say there is in connectors/<name>/connector.yaml. */
export const SERVICES = [
  { kind: 'bitbucket', name: 'Bitbucket', address: 'https://bitbucket.org', page: '/account/settings/app-passwords/', help: 'Tick there: Account read. Then paste your user name, a colon and the password here.' },
  { kind: 'gitea', name: 'Gitea', others: true, page: '/user/settings/applications', help: 'Choose “Read and write” there for issue, repository and user, and “Read” for organization.' },
  { kind: 'github', name: 'GitHub', address: 'https://github.com', others: true, app: true, page: '/settings/personal-access-tokens/new?name=Agenity&expires_in=none&contents=write&issues=write', help: 'Under “Repository access” choose “Only select repositories” and tick your projects.' },
  { kind: 'gitlab', name: 'GitLab', address: 'https://gitlab.com', others: true, page: '/-/user_settings/personal_access_tokens?name=agenity&scopes=api,write_repository', help: 'What your agents use is ticked there already: api and write_repository.' },
];

/** One that a person brings, as the daemon reads it from its file. */
export const brings = (id: string, name: string, kind: string, extra: any = {}) => ({
  id, name, about: `${name} is made up for a test.`, page: `https://${id}.example.com`, release: '1', sign: true, origin: 'own', ready: false, from: 'a folder', by: 'Ada', at: '2026-01-01T09:00:00Z', accounts: [],
  gives: [{ kind, id, name, about: '', form: 'http', ask: `${id}.account`, on: true }], talks: [`api.${id}.example.com`], does: [],
  asks: [{ id: `${id}.account`, name: `${name} account`, with: 'fields', get_key: `https://${id}.example.com/keys`, fields: [{ id: 'key', name: 'Key', secret: true }] }], ...extra,
});

/** Its state: `api.of.connectors` in a test. */
export const connectors = () => ({
  all: structuredClone(COMES.connectors) as any[],
  change: true, // who looks may change this Agenity
  keeps: true, // the store for keys is open
  problems: null as string[] | null,
  proposed: [] as any[], // those that an agent has handed in: { sum, name, by }
  folders: {} as Record<string, any>, // what lies at an address, or in a folder by the ID in its file, or in what an agent has handed in
  uses: {} as Record<string, any[]>, // by "<id>" or "<id>/<kind>/<gift>"
  found: {} as Record<string, any>, // what a try of one shows, by "<id>/<kind>": { came, says, link }
  says: {} as Record<string, any>, // what the line of a job says besides
  does: {} as Record<string, Record<string, string>>, // who does a job that one tool at a time does, by job and project, beside what the file says
  starts: { by: 'podman', chosen: '', can: [{ id: 'podman', name: 'podman' }, { id: 'docker', name: 'Docker', missing: 'this computer does not have Docker. Install it and start Agenity again, which finds it by itself' }], idle: ['kubernetes'] } as any, // what starts agents on this computer
  gitServer: { by: 'gitea', chosen: '', can: [{ id: 'gitea', name: 'Gitea' }], idle: [] } as any, // the one that runs beside Agenity
  more: {} as Record<string, any[]>, // parts of a job that come with a connector of somebody, by job
  waits: '', // who finishes a step first
  told: [] as any[], // the bodies of the calls that change something
  no: '',
});

export function connectorsSays(s: any, { method, path, query, body, res }: Call): Says {
  if (path !== '/connectors' && !path.startsWith('/connectors/')) return undefined;
  const is = s.of.connectors as ReturnType<typeof connectors>, parts = path.split('/').slice(2).map(decodeURIComponent), [id, what] = parts;
  if (is.no) return [{ error: is.no }, 500];
  const others = (one: any) => { const owner = s.owners[one.id] ?? one.owner; return owner ? { owner, left: s.left.includes(one.id) || one.left || undefined } : { mine: true }; };
  const besides = [...s.installed, ...s.ownModels].map((p: any) => ({ kind: 'models', id: p.id, name: p.name, about: p.about ?? '' })); // models that no connector gives
  const accounts = (c: any) => [
    ...(c.asks ?? []).flatMap((a: any) => [
      ...s.claude.filter((one: any) => (one.maker || 'claude-oauth') === a.id).map((one: any) => ({
        id: one.id, ask: a.id, name: one.name || one.label || one.email, kept: 'program', more: one.plan, used: [one.five_hours, one.week].filter(Boolean).map((f: any) => f.used).sort((x, y) => y - x)[0], works: one.agents?.length || undefined, ended: one.ended || undefined, ...others(one),
      })),
      ...s.vault.filter((one: any) => one.provider === a.id).map((one: any) => ({ id: one.id, ask: a.id, name: one.label, kept: 'key', rests: one.rests, ...(one.there && { kept: 'there', at: one.there, for_all: one.for_all, ended: one.ended }), ...others(one) })),
    ]),
    ...(c.gives.some((g: any) => g.each) ? s.sources.connections.filter((o: any) => o.kind === c.id).map((o: any) => ({ id: o.id, name: o.account, kept: 'documents', mine: true, ended: ['signed_out', 'admin', 'refused', 'registration'].includes(o.state) || undefined })) : []),
    ...s.providers.filter((p: any) => c.gives.some((g: any) => g.kind === 'code' && g.form === p.kind)).map((p: any) => ({ id: p.id, name: p.display_name, kept: 'git', mine: true, more: p.repo_url, ended: p.ended })),
  ];
  const shown = (c: any) => ({ ...c, accounts: accounts(c) }), one = is.all.find((c) => c.id === id);
  const tried = (c: any, keys: any) => c.gives.map((g: any) => ({ kind: g.kind, id: g.id, name: g.name, came: 'works', ...(keys && Object.values(keys).some((of: any) => of.key === 'wrong') && { came: 'fails', says: `${c.name} does not know this key.`, link: `https://${c.id}.example.com/keys` }), ...is.found[`${c.id}/${g.kind}`] }));
  const read = () => { const { more, gone, same, ...c } = is.folders[body.sum]; return { c, more, gone, same }; };
  const picture = (of: any) => { const file = new URL(`../../../connectors/${of.id}/sign.svg`, import.meta.url); return of.origin !== 'own' && existsSync(file) ? readFileSync(file) : SIGN; };

  if (!id && method === 'GET') return [{ ...COMES, included: [...COMES.included, ...besides], connectors: is.all.map(shown), jobs: COMES.jobs.map((one: any) => ({ ...one, ...is.says[one.id], ...(one.now && { now: { ...one.now, ...is.does[one.id] } }), ...(one.parts && { parts: [...one.parts, ...(is.more[one.id] ?? [])].map((part: any) => ({ ...part, now: { ...part.now, ...is.does[`${one.id}/${part.id}`] } })) }) })), problems: is.change ? is.problems : null, proposed: is.proposed, may_change: is.change, may_account: is.keeps }];
  if (!id) { // the yes
    is.told.push(body);
    const { c } = read();
    is.all = [...is.all.filter((o) => o.id !== c.id), c];
    is.proposed = is.proposed.filter((p) => p.sum !== body.sum);
    for (const g of c.gives.filter((g: any) => g.kind === 'code')) { // a Git service, and its account is one of a Git server
      s.services = [...s.services.filter((one: any) => one.kind !== g.form), c.service];
      s.providers.push({ id: `${g.form}-ada`, kind: g.form, repo_url: c.service.address, login: 'ada', display_name: `ada at ${new URL(c.service.address).host}`, registered_at: '2026-01-01T00:00:00Z' });
    }
    for (const a of c.asks ?? []) if (body.accounts?.[a.id]?.key && !c.service) s.vault.push({ id: `key-${a.id}`, label: a.name, provider: a.id });
    return [{ id: c.id }];
  }
  if (id === 'read') {
    const sum = body.proposal ?? body.address ?? Buffer.from(Object.entries(body.files as Record<string, string>).find(([p]) => p.endsWith('connector.yaml'))?.[1] ?? '', 'base64').toString().match(/^id: (.+)$/m)?.[1];
    if (!is.folders[sum]) return [{ error: 'There is no file connector.yaml in it.' }, 422];
    body.sum = sum;
    const { c, more, gone, same } = read(), before = is.all.find((o) => o.id === c.id);
    return [{ sum, connector: c, picture: { type: 'image/svg+xml', data: SIGN.toString('base64') }, ...(before && { before: { release: before.release, same }, more: more ?? [], gone: gone ?? [] }) }];
  }
  if (id === 'trial') { const { c } = read(); return [{ found: tried(c, body.accounts), connector: c }]; }
  if (method === 'DELETE' && is.proposed.some((p) => p.sum === id)) { is.proposed = is.proposed.filter((p) => p.sum !== id); return [{ ok: true }]; }
  if (id === 'jobs') {
    const settled = ({ place: 'starts', 'git-server': 'gitServer' } as const)[what as 'place']; // when Agenity begins
    if (method === 'GET') return [is[settled]];
    is.told.push({ job: what, ...body });
    if (settled) {
      const { next: _, ...now } = is[settled], able = now.can.filter((c: any) => !c.missing && !c.off).map((c: any) => c.id), by = able.find((one: string) => !body.by || one === body.by) ?? '';
      is[settled] = { ...now, chosen: body.by, ...(by !== now.by && { next: by }) };
      return [{ ok: true }];
    }
    const job = [what, body.part].filter(Boolean).join('/'), { [body.project]: _, ...others } = is.does[job] ?? {};
    is.does[job] = { ...others, ...(body.by && { [body.project]: body.by }) };
    return [{ ok: true }];
  }
  if (!one) return [{ error: 'There is no such connector any more.' }, 404];
  if (what === 'picture') { res.writeHead(200, { 'content-type': 'image/svg+xml' }); res.end(picture(one)); return true; }
  if (what === 'uses') return [{ uses: is.uses[[id, query.get('kind'), query.get('gift')].filter(Boolean).join('/')] ?? [] }];
  if (what === 'try') return [{ found: tried(one, null) }];
  if (what === 'there') return [{ there: { ask: body.ask, host: `login.${id}.example.com`, scopes: [`${id}:read`], door: 'door' }, stands: one.stands }];
  is.told.push(what ? { [what]: id, ...body } : method === 'DELETE' ? { removed: id } : { id, ...body });
  if (what === 'account') {
    const ask = one.asks.find((a: any) => a.id === body.ask);
    if (!body.account && body.stands !== one.stands) return [{ error: `${one.name} has changed since this page was opened. Look at it once more, then connect the account.` }, 409];
    if (ask.with === 'browser') { ask.waiting = { url: `https://${id}.example.com/yes`, code: 'ABCD-1234' }; return [ask.waiting]; }
    if (body.account) { delete s.vault.find((v: any) => v.id === body.account).rests; return [{ ok: true }]; }
    if (body.values.key === 'wrong') return [{ error: 'the key was refused' }, 400];
    for (const f of ask.fields) if (!f.secret && body.values[f.id]) one.values = { ...one.values, [f.id]: body.values[f.id] };
    if (body.values.key) s.vault.push({ id: `key-${body.ask}-${s.vault.length}`, label: body.name || ask.name, provider: body.ask });
    return [{ ok: true }];
  }
  if (what === 'ask-again') { one.used.yeses = one.used.yeses.filter((y: any) => y.project !== body.project || y.tool !== body.tool); return [{ ok: true }]; }
  if (what === 'tell-again') { for (const h of one.used.hears) { delete h.fault; delete h.aside; } return [{ ok: true }]; }
  if (body && 'everywhere' in body) { one.used.every = body.on; return [{ ok: true }]; }
  if (body?.project) { one.used.in = [...one.used.in.filter((p: string) => p !== body.project), ...(body.on ? [body.project] : [])].sort(); return [{ ok: true }]; }
  if (is.waits) return [{ waits: [is.waits], error: `They finish their step first and go on with the next one: ${is.waits}.` }, 409];
  if (method === 'DELETE') {
    is.all = is.all.filter((c) => c !== one);
    s.vault = s.vault.filter((v: any) => !(one.asks ?? []).some((a: any) => a.id === v.provider));
  } else if (method === 'PUT') for (const g of one.gives) if (g.kind === body.kind && g.id === body.gift) g.on = body.on;
  return [{ ok: true }];
}
