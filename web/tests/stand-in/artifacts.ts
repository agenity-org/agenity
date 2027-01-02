// What the stand-in for the daemon says about the artifacts and the memory (docs/adr/0068). Asked before everything else: see call.ts.
import type { Call, Says } from './call';

type File = { name: string; content: string | Buffer };
type Made = { id: string; title: string; kind: string; level: string; team: string; versions: any[]; [more: string]: any };

const PROGRAMS: Record<string, string> = { 'claude-code': 'Claude Code', codex: 'Codex', opencode: 'OpenCode', a2a: 'a2a' };
const SKY = 'iVBORw0KGgoAAAANSUhEUgAAADAAAAAkCAIAAABAJy5dAAAA+ElEQVR42u3OOVICURSF4bMsi4jYmAWwCgOWQOhqGlBAZZ40AEWcmOdRFMSIgKqurn7NhSagTvCqvvCeuj/+x09UsBk9UsHfsEQF60GRClb9AhX89vJU8NPNUcGyk6WC73aGChatNBXMmykqmDWSVDCtJ6hg8vVABePPeyoYfdxRwfA9TgWDtxgV9GtRQen6ch9hZVx5ZMIWvddbR0KKlW11MMXK8S+61RvVkTU75spVzY76Gp2XiMpVkLk6IUh9jfZzWOUqyFydEKS+RqsScnRkjW3lqsbxL5plQyCkCKuDKcIWQb/XJuC7sDnnjQ7SQTpIB+kg9qAtkfKaVgf6B2wAAAAASUVORK5CYII=';
export const PAGE = (words: string, colour = '#0b6b73') => `<!doctype html><html lang="en"><head><title>x</title><style>body{margin:0;font:16px sans-serif;color:#12303a;background:#fff}header{background:${colour};color:#fff;padding:48px 40px}h1{margin:0 0 8px;font-size:40px}main{padding:32px 40px;display:grid;gap:16px}article{border:1px solid #cddde0;border-radius:12px;padding:20px}</style></head><body><header><h1>${words}</h1><p>Bread of today, from the oven at six</p></header><main><article><h2>Sourdough</h2><p>With a crust that cracks.</p></article><article><h2>Rye</h2><p>Keeps for a week.</p></article></main><script>document.body.innerHTML='it ran'</script></body></html>`;
const DRAWING = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 480 270"><rect width="480" height="270" fill="#eef6f7"/><g fill="#fff" stroke="#0b6b73" stroke-width="2"><rect x="30" y="100" width="110" height="60" rx="8"/><rect x="185" y="100" width="110" height="60" rx="8"/><rect x="340" y="100" width="110" height="60" rx="8"/></g><g stroke="#0b6b73" stroke-width="2"><path d="M140 130h45M295 130h45"/></g><g font-family="sans-serif" font-size="16" text-anchor="middle" fill="#12303a"><text x="85" y="135">Order</text><text x="240" y="135">Oven</text><text x="395" y="135">Counter</text></g></svg>';
const FLOUR = 'Mill,Kind,Price for 25 kg,Days\nStone mill,Rye,"18,40",2\nRiver mill,Wheat,"16,90",1\nHill mill,Spelt,"24,10",4\nValley mill,Wheat,"17,20",3\n';
const HOURS = '# Opening hours in winter\n\nFrom November to February the shop opens at seven, because the first bread is ready at half past six.\n\n- Monday to Friday: 7 to 18\n- Saturday: 7 to 14\n- Sunday: closed\n';

/** One version as the daemon says it, with the content of its files for the stand-in. */
export function version(n: number, files: File[], more: any = {}) {
  const [first] = files, text = String(first.content), look: any = {};
  if (/\.html$/.test(first.name)) Object.assign(look, { is: 'page', words: 'Bread of today, from the oven at six', runs: true });
  else if (/\.svg$/.test(first.name)) look.is = 'drawing';
  else if (/\.csv$/.test(first.name)) look.rows = text.split('\n').slice(0, 5).map((l) => (l.match(/"[^"]*"|[^,]+/g) || []).map((c) => c.replaceAll('"', '')));
  else if (/\.png$/.test(first.name)) look.picture = true;
  else look.words = text.replace(/^#+ .*\n+/, '').slice(0, 280);
  return { n, at: '2026-03-10T09:00:00Z', from: 'Dev-1', by: 'a-1', program: 'claude-code', how: 'tool', path: first.name, says: '', kind: '', look, contents: files, ...more, files: files.map((f) => ({ name: f.name, size: Buffer.byteLength(f.content) })) };
}
/** One artifact. What it says of itself is what its newest version says, as in the daemon. */
export function made(id: string, title: string, kind: string, versions: any[], more: any = {}): Made {
  return { id, title, kind, level: 'project', team: 'shop', ticket: 0, asked: false, stays: '', where: '', link: '', used: [], may: { raise: 'gives', me: false, order: true, remove: true }, current: versions.length, ...more, versions: versions.map((v) => ({ ...v, kind: v.kind || kind })) };
}

/** What the agents of a bakery have made, one of each kind. A test asks for it: a page among them stands in a frame of its own. */
export const MADE = (): Made[] => [
  made('art-front', 'What the front page could look like', 'page', [
    version(1, [{ name: 'front.html', content: PAGE('Bread for today', '#7a4a12') }], { at: '2026-03-09T15:00:00Z' }),
    version(2, [{ name: 'front.html', content: PAGE('Fresh at six') }, { name: 'colours.csv', content: 'Name,Colour\nCrust,#7a4a12\nOven,#0b6b73\n' }], { at: '2026-03-10T11:30:00Z', says: 'The colours of the oven instead of the crust.' }),
  ], { asked: true, ticket: 7, may: { raise: '', me: true, order: true, remove: true }, used: [{ kind: 'ticket', team: 'shop', number: 7 }] }),
  made('art-flour', 'Prices of the flour mills', 'table', [version(1, [{ name: 'flour.csv', content: FLOUR }], { program: 'codex', from: 'Dev-2', how: 'net', path: 'reports/flour.csv', at: '2026-03-10T08:00:00Z' })]),
  made('art-order', 'How an order goes through the shop', 'drawing', [version(1, [{ name: 'order.svg', content: DRAWING }], { program: 'opencode', from: 'Dev-3', at: '2026-03-09T12:00:00Z' })], { level: 'org', where: 'docs/kept/order.svg', link: 'https://git.example.org/shop/order.svg', stays: 'project', used: [{ kind: 'repository', team: 'shop', where: 'docs/kept/order.svg', link: 'https://git.example.org/shop/order.svg' }] }),
  made('art-hours', 'Opening hours in winter', 'document', [version(1, [{ name: 'hours.md', content: HOURS }], { at: '2026-03-08T12:00:00Z' })]),
  made('art-counter', 'The counter in the morning', 'picture', [version(1, [{ name: 'counter.png', content: Buffer.from(SKY, 'base64') }], { program: 'codex', from: 'Dev-2', at: '2026-03-07T12:00:00Z' })]),
  made('art-check', 'What the check of the ovens found', 'document', [version(1, [{ name: 'check.txt', content: 'Both ovens are fine. The door of the second one closes slowly.' }], { program: 'a2a', from: 'Oven watch', by: 'a2a-1', how: 'a2a', at: '2026-03-06T12:00:00Z' })]),
  made('art-mine', 'What I say at the opening', 'document', [version(1, [{ name: 'speech.md', content: 'Good morning, all of you. This shop began with one oven.' }], { at: '2026-03-05T12:00:00Z' })], { level: 'me', asked: true, stays: 'me', may: { raise: '', me: true, order: true, remove: true } }),
];

/** Its state: `api.of.artifacts` in a test. */
export const artifacts = () => ({
  has: [] as Made[],
  takes: 0, // ms until an answer comes
  fails: '', // what it says instead of an answer
  asked: [] as string[], // every question, as it came
  did: [] as any[], // what a person did with one
  files: {} as Record<string, any[]>, // by project: what one can read; without a line the newest decisions
  code: {} as Record<string, string[]>, // by project: the paths of its code
  lessons: {} as Record<string, any[]>,
  streams: [] as Call['res'][],
});

const said = (a: Made): Record<string, any> => {
  const v = a.versions.find((x) => x.n === a.current) ?? a.versions.at(-1), { versions, used, may, current, ...rest } = a;
  return { ...rest, by: v.by, from: v.from, program: v.program, program_name: PROGRAMS[v.program] ?? v.program, how: v.how, version: v.n, versions: versions.length, last: versions.at(-1).n, made: versions[0].at, changed: versions.at(-1).at, look: v.look };
};
const whole = (a: Made) => ({ artifact: said(a), versions: a.versions.map(({ contents, ...v }) => v).reverse(), used: a.used, may: a.may, programs: PROGRAMS });

/** Something in the Library is new: the page hears of it as from the daemon. */
export const news = (api: any) => api.of.artifacts.streams.forEach((res: any) => res.write('event: artifacts\ndata: {}\n\n'));

export function artifactsSays(s: any, { method, path, query, body, res }: Call): Says {
  const is = s.of.artifacts as ReturnType<typeof artifacts>;
  const [, team, part] = path.match(/^\/teams\/([^/]+)\/memory(?:\/(files|code|lesson))?$/) ?? [];
  if (team && (part || is.lessons[decodeURIComponent(team)])) return memory(s, is, decodeURIComponent(team), part, query, body, res);
  if (path === '/events/stream') is.streams.push(res); // the stand-in itself opens it
  if (!/^\/artifacts(\/|$)/.test(path)) return undefined;
  const answer = (to: unknown, status = 200): true => {
    setTimeout(() => { if (res.writableEnded || res.destroyed) return; res.writeHead(status, { 'content-type': 'application/json' }); res.end(JSON.stringify(to)); }, is.takes);
    return true;
  };
  if (method === 'GET') is.asked.push(path + (query.size ? `?${query}` : ''));
  if (is.fails) return answer({ error: is.fails }, 500);
  if (path === '/artifacts') {
    const q = (name: string) => query.get(name) ?? '';
    const base = is.has.map(said).filter((a) => (!q('level') || (q('level') === 'project' ? a.level !== 'me' : a.level === q('level'))) && (!q('team') || a.team === q('team')) && (!q('ticket') || String(a.ticket) === q('ticket'))).sort((a, b) => b.changed.localeCompare(a.changed));
    const some = base.filter((a) => (!q('kind') || a.kind === q('kind')) && (!q('program') || a.program === q('program')) && a.title.toLowerCase().includes(q('q').toLowerCase()));
    const from = q('before') ? some.findIndex((a) => a.id === q('before')) + 1 : 0, most = Number(q('limit') || 60), page = some.slice(from, from + most);
    return answer({ artifacts: page, next: some.length > from + most ? page.at(-1)!.id : '', kinds: [...new Set(base.map((a) => a.kind))].sort(), programs: [...new Set(base.map((a) => a.program))].sort().map((id) => ({ id, name: PROGRAMS[id] ?? id })), total: some.length });
  }
  const [, id, rest = ''] = path.match(/^\/artifacts\/([^/]+)(.*)$/) ?? [], a = is.has.find((x) => x.id === id);
  if (!a) return answer({ error: 'This is not there any more.' }, 404);
  const [, n, what, k] = rest.match(/^\/versions\/(\d+)\/(files|picture)(?:\/(\d+))?$/) ?? [];
  if (n) {
    const file = a.versions.find((v) => v.n === Number(n))?.contents[Number(k ?? 0)];
    if (!file) return answer({ error: 'This is not there any more.' }, 404);
    setTimeout(() => { res.writeHead(200, { 'content-type': what === 'picture' ? 'image/png' : 'application/octet-stream', ...(what === 'files' && { 'content-disposition': `attachment; filename="${file.name}"` }) }); res.end(file.content); }, is.takes);
    return true;
  }
  if (method === 'GET') return answer(whole(a));
  is.did.push({ id, what: method === 'DELETE' ? 'delete' : rest.slice(1), ...body });
  if (method === 'DELETE') { is.has = is.has.filter((x) => x !== a); return answer({ ok: true }); }
  if (rest === '/keep') {
    if (body.for === 'nobody') { is.has = is.has.filter((x) => x !== a); return answer({ gone: true }); }
    a.stays = body.for;
    if (body.for === 'me') Object.assign(a, { id: `${a.id}-own`, level: 'me' });
    else { a.where = `docs/kept/${a.versions.at(-1).files[0].name}`; a.link = `https://git.example.org/shop/${a.where}`; a.used = [...a.used, { kind: 'repository', team: a.team, where: a.where, link: a.link }]; a.may = { ...a.may, raise: 'gives', me: false }; }
  }
  if (rest === '/current') a.current = body.version;
  if (rest === '/raise') {
    if (body.yes === false) delete a.wants;
    else if (a.may.raise === 'gives' && body.version !== (a.wants?.version || a.current)) return answer({ error: 'There is another version now. Look at that one first.' }, 409);
    else if (a.may.raise === 'gives') { a.level = 'org'; a.current = body.version; delete a.wants; a.may = { ...a.may, raise: '', me: false }; }
    else a.wants = { to: 'org', by: 'Ada', at: '2026-03-10T12:00:00Z' };
  }
  return answer({ artifact: said(a) });
}

function memory(s: any, is: ReturnType<typeof artifacts>, team: string, part: string, query: URLSearchParams, body: any, res: any): Says {
  const answer = (to: unknown, status = 200): true => {
    setTimeout(() => { if (res.destroyed) return; res.writeHead(status, { 'content-type': 'application/json' }); res.end(JSON.stringify(to)); }, is.takes);
    return true;
  };
  if (is.fails) return answer({ error: is.fails }, 500);
  if (part === 'files') {
    const all = is.files[team] ?? s.library[team]?.library?.newest ?? [], q = (query.get('q') ?? '').toLowerCase(), kind = query.get('kind') ?? '';
    const some = all.filter((f: any) => (!kind || f.kind === kind) && `${f.title} ${f.id}`.toLowerCase().includes(q));
    return answer({ files: some.slice(0, Number(query.get('limit') || 60)), total: some.length, kinds: [...new Set(all.map((f: any) => f.kind))] });
  }
  if (part === 'code') {
    const all = is.code[team] ?? [], at = query.get('in') ?? '', here = all.filter((p) => !at || p.startsWith(at + '/'));
    if (at && !here.length) return answer({ error: 'This folder is not there.' }, 404);
    const parts = new Map<string, string[]>(), files: any[] = [];
    for (const p of here) {
      const rest = at ? p.slice(at.length + 1) : p, cut = rest.indexOf('/');
      if (cut < 0) files.push({ id: `file:${p}`, title: p, kind: 'code', there: true });
      else { const f = (at ? `${at}/` : '') + rest.slice(0, cut); parts.set(f, [...(parts.get(f) ?? []), p]); }
    }
    return answer({ in: at, total: here.length, parts: [...parts].map(([folder, its]) => ({ folder, files: its.length })), files: files.slice(0, 200), more: Math.max(0, files.length - 200) });
  }
  const whole_ = { ...(s.library[team]?.library ?? { repo: 'https://git.example.org/shop.git', sources: [], newest: [] }), lessons: is.lessons[team] ?? [] };
  if (part === 'lesson') {
    const l = whole_.lessons.find((x: any) => x.id === body.id);
    is.did.push({ lesson: body.id, word: body.word });
    if (!l) return answer({ error: 'Somebody has decided about this meanwhile.' }, 409);
    if (body.word === 'right') l.state = 'confirmed';
    else if (l.state === 'draft') whole_.lessons = is.lessons[team] = is.lessons[team].filter((x) => x !== l);
    else l.state = 'leaves';
  }
  return answer(whole_);
}
