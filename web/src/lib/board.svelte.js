// The board of a project and the sheets of its tickets, as the daemon says them (GET /api/v1/kanban,
// GET /api/v1/teams/{name}/tickets/{number}). Where a ticket lies and what a column counts is decided
// there (internal/ledger); here a card is only shown at its new place while the daemon still works on it.
import { ask } from './setup.js';
import { followed, newsForAll } from './followed.svelte.js';

const boards = followed(), sheets = followed();
export const boardAt = (repo, every = false) => (repo ? `/api/v1/kanban?repo=${encodeURIComponent(repo)}${every ? '&all=1' : ''}` : '');
export const boardOf = boards.of, followBoard = boards.follow, askBoard = boards.again;

/** The address of a sheet. `agent` says of whom, where agents without a project have several repositories. */
export const sheetAt = ({ project, number, agent = '' }) => `/api/v1/teams/${encodeURIComponent(project)}/tickets/${number}${agent ? `?agent=${encodeURIComponent(agent)}` : ''}`;
export const sheetOf = sheets.of, followSheet = sheets.follow, askSheet = sheets.again;

/** Whether whoever reads it is to look at it. With several people it can wait for one of the others, see internal/runtimehttp/board.go. */
export const waitsForMe = (card) => card?.asked === 'person' && !card.waits_for;

let moving = $state.raw({}); // by repository and number: { column } in which the person has just put a card
const key = (repo, number) => `${repo} ${number}`;

/** The cards and the sums of the columns, with what the person has just moved at its new place. */
export function shown(repo, table) {
  if (!table) return { cards: [], sums: {} };
  const sums = Object.fromEntries(table.columns.map((c) => [c.id, { tickets: c.tickets, points: c.points, unsized: c.unsized ?? 0 }]));
  const cards = table.cards.map((c) => {
    const to = moving[key(repo, c.number)]?.column;
    if (!to || to === c.column) return c;
    for (const [sum, by] of [[sums[c.column], -1], [sums[to], 1]]) {
      sum.tickets += by;
      if (c.own) continue; // it counts apart
      if (c.guessed) sum.unsized += by; else sum.points += by * c.points;
    }
    return { ...c, column: to, moves: true };
  });
  return { cards, sums };
}

/**
 * Puts a ticket into a column, with what the person saw, and shows it there at once. Gives what the
 * daemon says: { column, told }. When it refuses, the card is where it was, and the error has its words.
 */
export async function put(repo, number, to, said = '') {
  const k = key(repo, number), paths = [boardAt(repo), boardAt(repo, true)], was = moving[k];
  const set = (at) => { const { [k]: _, ...others } = moving; moving = at ? { ...others, [k]: at } : others; return at; };
  let is = set({ column: to }), answer;
  try {
    answer = await ask('/kanban/move', 'POST', { repo, number, to, said });
  } catch (e) {
    if (moving[k] === is) set(was);
    throw e;
  }
  if (moving[k] === is) is = set({ column: answer.column });
  newsForAll();
  await Promise.all(paths.map(boards.again));
  // It is there, also when no board comes that shows it: the one that the page has is of before. So it stays until one comes.
  Promise.all(paths.map(boards.good)).then(() => { if (moving[k] === is) set(); });
  return answer;
}

/** The size that the person says for a ticket. It counts, whatever others have said. */
export async function size(repo, number, points) {
  await ask('/kanban/size', 'POST', { repo, number, points });
  newsForAll();
  await Promise.all([boards.again(boardAt(repo)), boards.again(boardAt(repo, true))]);
}

/** The name of the project whose board it is. Agents without one have only that of their repository. */
export const nameOf = (repo, project) => (project && project !== 'default' ? project : repo.replace(/\/+$/, '').split('/').pop().replace(/\.git$/, ''));

/** The picture of a proof of the ticket with this sheet, as an address inside of this page: so the sign-in stands in no address. */
export async function pictureOf(sheet, proof) {
  const [path, of] = sheet.split('?');
  const r = await fetch(`${path}/pictures/${encodeURIComponent(proof)}${of ? `?${of}` : ''}`);
  if (!r.ok) throw new Error(String(r.status));
  return URL.createObjectURL(await r.blob());
}

/**
 * The way of a ticket for the eye: [{ step, seen, now }]. `seen` is what somebody has seen happen since it
 * came back the last time, and `now` is where it is; nothing is filled in that nobody saw.
 */
export function wayOf(sheet) {
  const marks = sheet.way, since = marks.findLastIndex((m) => m.step === 'returned');
  const seen = new Set([...marks.slice(0, Math.max(0, since)).map((m) => m.step).filter((s) => ['wishes', 'ready', 'work'].includes(s)), ...marks.slice(since + 1).map((m) => m.step)]);
  if (marks.findLastIndex((m) => m.step === 'checks_failed') > marks.findLastIndex((m) => m.step === 'checked')) seen.delete('checked');
  const { column, handed } = sheet.card;
  const after = ['read', 'merged', 'proven'].find((s) => sheet.steps.includes(s)); // who has handed it in waits for that
  const now = { wishes: 'wishes', ready: 'ready', work: handed ? after : 'work', built: 'proven' }[column] ?? '';
  return sheet.steps.map((step) => ({ step, seen: column === 'proven' && step === 'proven' || (seen.has(step) && step !== now), now: step === now }));
}
