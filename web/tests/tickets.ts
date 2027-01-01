// The board and the sheets of tickets as the daemon says them (internal/board/table.go, sheet.go), for the stand-in.
export const COLUMNS = ['wishes', 'ready', 'work', 'built', 'proven', 'parked'];
/** A project in which somebody runs checks, reads what others built, and merges it. */
const STEPS = ['wishes', 'ready', 'work', 'checked', 'read', 'merged', 'proven'];
export const RULES: Record<string, string> = {
  bug: 'The case that failed works now where people use it, and a check holds it.', chore: 'Everything still works one day after it is in.',
  spike: 'The question is answered in writing, and somebody else has accepted the answer.',
};

// As internal/ledger/backlog.go counts it: which kind a type is of, when a ticket comes, and the sums of a backlog or an epic.
const KINDS: Record<string, string> = { bug: 'bug', incident: 'bug', security: 'bug', debt: 'bug', test: 'test', document: 'text', spike: 'research', review: 'research' };
const COMES = ['now', 'next', 'later', 'unsized', 'done', 'parked'];
const comes = (c: any) => ({ work: 'now', built: 'now', proven: 'done', parked: 'parked' } as Record<string, string>)[c.column] ?? c.when ?? (c.sprint ? 'now' : c.guessed ? 'unsized' : c.column === 'ready' ? 'next' : 'later');
function wholeOf(cards: any[]) {
  const points = (its: any[]) => its.reduce((n, c) => n + (c.own ? 0 : c.points), 0), all = cards.filter((c) => c.when !== 'parked');
  const kinds: Record<string, { open: number; all: number }> = {};
  for (const c of all) { const k = (kinds[c.kind] ??= { open: 0, all: 0 }); k.all++; if (c.when !== 'done') k.open++; }
  return { tickets: all.length, points: points(all), parts: COMES.map((id) => { const its = cards.filter((c) => c.when === id); return { id, tickets: its.length, points: points(its) }; }), kinds };
}
/** What the board adds to its cards: kind, when, rank. The order is that in which the test names them, within the parts of the backlog. */
function ranked(cards: any[]) {
  const its = cards.map((c) => ({ ...c, kind: KINDS[c.type] ?? 'story', when: comes(c) }));
  let rank = 0;
  for (const when of COMES.slice(0, 4)) for (const c of its) if (c.when === when) c.rank = ++rank;
  return its;
}

/** A card. What a test does not name is as the daemon says it of a plain ticket. */
export function ticket(number: number, title: string, column: string, extra: any = {}) {
  const at = extra.updated ?? new Date(Date.UTC(2026, 11, 28, 6, number % 60)).toISOString();
  return { number, title, column, type: '', points: 3, named: column !== 'wishes', labels: [], comments: 0, created: at, updated: at, ...extra };
}

/** GET /api/v1/kanban: the columns with their sums are counted there, and the page looks them up. */
export function tableOf(repo: string, board: any, all: boolean) {
  const { cards: plain, server = 'GitHub', left_out = 0, epics: named = [], ...rest } = board, cards = ranked(plain);
  const sums = (of: any[]) => COLUMNS.map((id) => { const its = of.filter((c: any) => c.column === id); const unsized = its.filter((c: any) => c.guessed && !c.own).length; return { id, tickets: its.length, points: its.reduce((n: number, c: any) => n + (c.guessed || c.own ? 0 : c.points), 0), ...(unsized ? { unsized } : {}) }; });
  const first = (e: any) => Math.min(e.closed ? 2e9 : 1e9, ...cards.filter((c) => c.epic === e.number && c.rank).map((c) => (e.closed ? 2e9 : c.rank)));
  const epics = [...named].sort((a: any, b: any) => first(a) - first(b)).map((e: any) => { const whole = wholeOf(cards.filter((c) => c.epic === e.number)); return { ...e, ...whole, done: whole.tickets > 0 && whole.parts[4].tickets === whole.tickets }; });
  const extra = { epics, no_epic: wholeOf(cards.filter((c) => !c.epic)), backlog: wholeOf(cards), steps: STEPS, ...(rest.sprint ? { sprint_columns: sums(cards.filter((c) => c.sprint)), next: rest.sprint.until } : {}) };
  let seen = 0;
  const most = 100, shown = all ? cards : cards.filter((c: any) => c.column !== 'proven' || seen++ < most);
  return { repo: repo.replace(/\.git$/, ''), server, ...extra, columns: sums(cards), cards: shown.map((c: any) => ({ ...c, url: c.url ?? `${repo.replace(/\.git$/, '')}/issues/${c.number}` })), left_out: left_out + cards.length - shown.length, ...rest };
}

/** As ledger.Behind: what a way says of its steps since the ticket came back the last time. */
const PASSED = ['checked', 'checks_failed', 'safe', 'unsafe', 'unseen', 'read', 'merged', 'tried', 'try_failed', 'proven', 'rolled_out'];
const behind = (way: any[]) => way.slice(way.findLastIndex((m) => m.step === 'returned') + 1).map((m) => m.step).filter((s, i, all) => PASSED.includes(s) && all.indexOf(s) === i);

/** GET /api/v1/teams/{name}/tickets/{number}. */
export function sheetOf(repo: string, plain: any, extra: any = {}, server = 'GitHub', named: any[] = []) {
  const [card] = ranked([plain]), epics = named.filter((e) => !e.closed).map(({ number, name }) => ({ number, name })), epic = named.find((e) => e.number === card.epic);
  const way = [{ step: 'wishes', at: card.created, by: {} }, ...(card.column === 'wishes' ? [] : [{ step: 'ready', at: card.created, by: {} }])];
  const url = card.url ?? `${repo.replace(/\.git$/, '')}/issues/${card.number}`;
  return { repo: repo.replace(/\.git$/, ''), server, card: { ...card, url, ...(extra.way ? { passed: behind(extra.way) } : {}) }, text: '', proven_when: card.named ? 'Somebody sees it' : '', rule: RULES[card.type] ?? 'Somebody has used it as the one it is made for, and it worked.', way, steps: STEPS, hands: [], proofs: [], pulls: [], talk: [], models: {}, epics, ...(epic ? { epic } : {}), ...(card.asked ? { asked: { to: card.asked, by: {}, at: card.updated } } : {}), ...extra };
}

export const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
