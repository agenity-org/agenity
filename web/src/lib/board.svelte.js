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

let moving = $state.raw({}); // by repository and number: the column in which the person has just put a card
const key = (repo, number) => `${repo} ${number}`;

/** The cards and the sums of the columns, with what the person has just moved at its new place. */
export function shown(repo, table) {
  if (!table) return { cards: [], sums: {} };
  const sums = Object.fromEntries(table.columns.map((c) => [c.id, { tickets: c.tickets, points: c.points }]));
  const cards = table.cards.map((c) => {
    const to = moving[key(repo, c.number)];
    if (!to || to === c.column) return c;
    sums[c.column].tickets--; sums[c.column].points -= c.points;
    sums[to].tickets++; sums[to].points += c.points;
    return { ...c, column: to, moves: true };
  });
  return { cards, sums };
}

/**
 * Puts a ticket into a column, with what the person saw, and shows it there at once. Gives what the
 * daemon says: { column, told }. When it refuses, the card is where it was, and the error has its words.
 */
export async function put(repo, number, to, said = '') {
  const k = key(repo, number), set = (column) => { moving = { ...moving, [k]: column }; };
  set(to);
  try {
    const answer = await ask('/kanban/move', 'POST', { repo, number, to, said });
    set(answer.column);
    newsForAll();
    await Promise.all([boards.again(boardAt(repo)), boards.again(boardAt(repo, true))]);
    return answer;
  } finally {
    const { [k]: _, ...others } = moving;
    moving = others;
  }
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

// The parts of the way of a ticket, in their order. A new version is one only where the log knows of it.
const STEPS = ['wishes', 'ready', 'work', 'checked', 'read', 'merged', 'rolled_out', 'proven'];

/**
 * The way of a ticket for the eye: [{ step, seen, now }]. `seen` is what somebody has seen happen since it
 * came back the last time, and `now` is where it is; nothing is filled in that nobody saw.
 */
export function wayOf(sheet) {
  const marks = sheet.way, since = marks.findLastIndex((m) => m.step === 'returned');
  const seen = new Set([...marks.slice(0, Math.max(0, since)).map((m) => m.step).filter((s) => ['wishes', 'ready', 'work'].includes(s)), ...marks.slice(since + 1).map((m) => m.step)]);
  if (marks.findLastIndex((m) => m.step === 'checks_failed') > marks.findLastIndex((m) => m.step === 'checked')) seen.delete('checked');
  const { column, handed } = sheet.card;
  const now = { wishes: 'wishes', ready: 'ready', work: handed ? 'read' : 'work', built: 'proven' }[column] ?? '';
  return STEPS.filter((s) => s !== 'rolled_out' || seen.has(s)).map((step) => ({ step, seen: column === 'proven' && step === 'proven' || (seen.has(step) && step !== now), now: step === now }));
}
