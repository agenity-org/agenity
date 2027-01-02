// What the stand-in for the daemon says about the Inbox (docs/adr/0065). Asked before everything else: see call.ts.
import type { Call, Says } from './call';

const KINDS = ['question', 'approval', 'task', 'answer', 'look', 'news'], PLACES = ['home', 'bell', 'phone'];
/** Its state: `api.of.inbox` in a test. */
export const inbox = () => ({
  list: [] as any[], // each as GET /inbox/<id> says it, with `state` where the person has asked it themselves
  tells: Object.fromEntries(KINDS.map((k) => [k, { home: true, bell: true, phone: !['look', 'news'].includes(k) }])) as Record<string, Record<string, boolean>>,
  no: '', // why the daemon does not take an answer
  tellsNo: '',
  sent: [] as any[], // each answer and each word under an item, with its item
  here: [] as any[], // what the pages say of where the person is
  lists: [] as string[], // each question for a list
});

const minutes = (n: number) => new Date(Date.now() - n * 60_000).toISOString();
let made = 0;
/** One thing of the Inbox, whole. What it is not said to be is as it mostly is. */
export function thing(kind: string, title: string, more: any = {}) {
  const at = more.at ?? minutes(more.ago ?? 10), form = more.form ?? { question: 'text', approval: 'yes', task: 'text', answer: 'read', look: 'keep', news: 'read' }[kind], acts = !['answer', 'news'].includes(kind);
  const from = more.from ?? 'lead';
  return { id: `in-${++made}`, kind, form, title, project: 'shop', from, over: 'tool', at, unread: true, acts, text: more.text ?? title, back: true, chat: from, thread: [],
    path: [{ what: 'asked', who: from, at }, { what: 'came', at }], ...more, ago: undefined };
}

/** An item of the stand-in's older list (api.tells), as the Inbox says it. */
function ofOld(i: any) {
  const kind = i.proof ? 'approval' : i.kind, one = String(i.text).replace(/\s+/g, ' ');
  return { ...thing(kind, one.length > 160 ? `${one.slice(0, 160)} …` : one, { at: i.at, from: i.from, form: i.proof ? 'proof' : i.kind === 'look' ? 'keep' : i.choices?.length ? 'one' : 'text' }), ...i, kind, project: i.team, kept: i.how === 'kept' ? i.where : undefined, chose: i.choices?.filter((c: string) => i.said?.startsWith(c)), old: true };
}
export const allOf = (s: any): any[] => [...s.of.inbox.list, ...s.items.filter((i: any) => ['question', 'look'].includes(i.kind)).map(ofOld)];

const over = (i: any) => !!i.ended;
const group = (i: any) => (over(i) || i.state ? '' : i.later && Date.parse(i.later) > Date.now() ? 'later' : ['answer', 'news'].includes(i.kind) ? 'read' : i.holds || i.over === 'acp' ? 'waits' : 'time');
const ORDER = ['waits', 'time', 'read', 'later', ''];
const waits = (i: any) => !over(i) && !i.state;
const asked = (i: any) => !!i.state;
const row = (i: any) => ({ id: i.id, kind: i.kind, form: i.form, title: i.title, says: ['answered', 'in the chat'].includes(i.how) && i.acts ? String(i.said ?? '').split('\n')[0] : '', project: i.project, from: i.from, over: i.over, at: i.at, due: i.due, later: i.later, ticket: i.ticket, unread: i.answer ? i.answer.unread : !over(i) && i.unread, acts: i.acts && !over(i), group: group(i), holds: i.holds, how: i.how, ended: i.ended,
  ...(asked(i) ? { to: i.to ?? i.from, state: i.state, about: i.about, got: i.got, step: i.step, on: i.on, answer: i.answer } : {}) });
const told = (s: any, i: any, at: string) => s.of.inbox.tells[i.kind]?.[at] && group(i) !== 'later';

/** How much stands there, as /chats says it for the whole page. */
export function countsOf(s: any, project = '') {
  const those = allOf(s).filter((i) => !project || i.project === project), open = those.filter((i) => waits(i) && group(i) !== 'later'), sum = (by: (i: any) => string) => open.reduce((n, i) => ({ ...n, [by(i)]: (n[by(i)] ?? 0) + 1 }), {} as Record<string, number>);
  const newest = open.filter((i) => i.unread && told(s, i, 'bell')).sort((a, b) => b.at.localeCompare(a.at))[0];
  return { open: open.length, asked: those.filter((i) => asked(i) && (i.state === 'works' || i.answer?.unread)).length, home: open.filter((i) => told(s, i, 'home')).length, bell: open.filter((i) => told(s, i, 'bell')).length, kinds: sum((i) => i.kind), projects: sum((i) => i.project), newest: newest && row(newest) };
}

export function inboxSays(s: any, { method, path, query, body }: Call): Says {
  const its = s.of.inbox;
  if (path === '/here') { its.here.push(body); return [{ ok: true }]; }
  if (path === '/inbox/tells') {
    if (method === 'PUT') { if (its.tellsNo) return [{ error: its.tellsNo }, 500]; for (const [k, v] of Object.entries(body)) its.tells[k] = { ...its.tells[k], ...(v as object) }; s.news(); }
    return [its.tells];
  }
  if (path === '/inbox') {
    const show = query.get('show') || 'open', project = query.get('project') || '', on = query.get('on') || '', before = query.get('before');
    if (!before) its.lists.push(query.toString());
    let those = allOf(s).filter((i) => (!project || i.project === project) && (!query.get('kind') || i.kind === query.get('kind')) && (show === 'open' ? waits(i) : show === 'asked' ? asked(i) : over(i) && !asked(i)) && (!on || told(s, i, on)));
    const when = (i: any) => (show === 'done' ? i.ended : i.at);
    those = those.sort((a, b) => ORDER.indexOf(group(a)) - ORDER.indexOf(group(b)) || when(b).localeCompare(when(a)));
    if (before) those = those.filter((i) => when(i) < before);
    const groups = those.reduce((n, i) => ({ ...n, ...(group(i) ? { [group(i)]: (n[group(i)] ?? 0) + 1 } : {}) }), {} as Record<string, number>), page = on ? those.slice(0, 7) : show === 'open' ? those : those.slice(0, 100);
    return [{ items: page.map(row), more: page.length < those.length, all: those.length, groups, counts: countsOf(s, project) }];
  }
  const [, which, does] = path.match(/^\/inbox\/([^/]+)(?:\/(answer|say|read|later))?$/) ?? [];
  if (!which) return undefined;
  const id = decodeURIComponent(which), whole = () => { const i = allOf(s).find((o) => o.id === id); return i && { ...i, ...row(i), text: i.text, path: i.path }; }, it = s.of.inbox.list.find((i: any) => i.id === id) ?? s.items.find((i: any) => i.id === id);
  if (!it) return [{ error: 'This is not there any more.' }, 404];
  if (!does) return [whole()];
  if (does === 'read') {
    it.unread = false;
    if (['answer', 'news'].includes(it.kind) && !it.state && !it.ended && !it.choices) Object.assign(it, { ended: new Date().toISOString(), how: 'read' });
    if (it.answer) it.answer.unread = false;
    s.news();
    return [{ ok: true }];
  }
  if (does === 'later') { it.later = body.until || undefined; s.news(); return [whole()]; }
  its.sent.push({ of: id, does, ...body });
  const no = its.no || s.forYouNo;
  if (no) return [{ error: no }, 400];
  const says = () => { it.thread = [...(it.thread ?? []), { id: body.id, from: 'you', me: true, text: body.text, at: new Date().toISOString() }]; s.news(); return [{ line: { id: body.id }, item: whole() }, 201] as Says; };
  if (does === 'say') return says();
  if (it.ended) return [{ error: `This is answered already: “${it.said}”`, item: whole() }, 409];
  if (body.text && !body.choices && body.text.trim().endsWith('?')) return says();
  const said = [(body.choices ?? []).join(', ') || (body.number !== undefined ? `${body.number}${it.number?.unit ? ` ${it.number.unit}` : ''}` : '') || body.date || (body.files ? `Here it is: ${body.files.map((f: any) => f.name).join(', ')}` : ''), body.text].filter(Boolean).join(it.proof ? ': ' : '\n');
  if (s.items.includes(it)) { s.sent.push({ ...body, text: said }); s.answered(id, said, 'answered', body.id); }
  else { Object.assign(it, { ended: new Date().toISOString(), how: 'answered', said, chose: body.choices }); it.path = [...it.path, { what: 'answered', who: 'you', at: it.ended }]; s.news(); }
  return [{ id: body.id, at: it.ended, to: it.from, missed: it.missed, item: whole() }, 201];
}
