// The board and the sheets of tickets as the daemon says them (internal/board/table.go, sheet.go), for the stand-in.
export const COLUMNS = ['wishes', 'ready', 'work', 'built', 'proven', 'parked'];
/** A project in which somebody runs checks, reads what others built, and merges it. */
const STEPS = ['wishes', 'ready', 'work', 'checked', 'read', 'merged', 'proven'];
export const RULES: Record<string, string> = {
  bug: 'The case that failed works now where people use it, and a check holds it.', chore: 'Everything still works one day after it is in.',
  spike: 'The question is answered in writing, and somebody else has accepted the answer.',
};

/** A card. What a test does not name is as the daemon says it of a plain ticket. */
export function ticket(number: number, title: string, column: string, extra: any = {}) {
  const at = extra.updated ?? new Date(Date.UTC(2026, 11, 28, 6, number % 60)).toISOString();
  return { number, title, column, type: '', points: 3, named: column !== 'wishes', labels: [], comments: 0, created: at, updated: at, ...extra };
}

/** GET /api/v1/kanban: the columns with their sums are counted there, and the page looks them up. */
export function tableOf(repo: string, board: any, all: boolean) {
  const { cards, server = 'GitHub', left_out = 0, ...rest } = board;
  const columns = COLUMNS.map((id) => { const its = cards.filter((c: any) => c.column === id); const unsized = its.filter((c: any) => c.guessed && !c.own).length; return { id, tickets: its.length, points: its.reduce((n: number, c: any) => n + (c.guessed || c.own ? 0 : c.points), 0), ...(unsized ? { unsized } : {}) }; });
  let seen = 0;
  const most = 100, shown = all ? cards : cards.filter((c: any) => c.column !== 'proven' || seen++ < most);
  return { repo: repo.replace(/\.git$/, ''), server, columns, cards: shown.map((c: any) => ({ ...c, url: c.url ?? `${repo.replace(/\.git$/, '')}/issues/${c.number}` })), left_out: left_out + cards.length - shown.length, ...rest };
}

/** GET /api/v1/teams/{name}/tickets/{number}. */
export function sheetOf(repo: string, card: any, extra: any = {}, server = 'GitHub') {
  const way = [{ step: 'wishes', at: card.created, by: {} }, ...(card.column === 'wishes' ? [] : [{ step: 'ready', at: card.created, by: {} }])];
  const url = card.url ?? `${repo.replace(/\.git$/, '')}/issues/${card.number}`;
  return { repo: repo.replace(/\.git$/, ''), server, card: { ...card, url }, text: '', proven_when: card.named ? 'Somebody sees it' : '', rule: RULES[card.type] ?? 'Somebody has used it as the one it is made for, and it worked.', way, steps: STEPS, hands: [], proofs: [], pulls: [], talk: [], models: {}, ...(card.asked ? { asked: { to: card.asked, by: {}, at: card.updated } } : {}), ...extra };
}

export const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
