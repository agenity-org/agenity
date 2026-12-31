// What the stand-in for the daemon says about the epics and the Board (docs/adr/0067). Asked before everything else: see call.ts.
import type { Call, Says } from './call';
import { ticket } from '../tickets';

/** Its state: `api.of.epics` in a test. */
export const epics = () => ({
  /** What the page asked for, in its order: ['epic' | 'epics' | 'tickets', body]. */
  asked: [] as [string, any][],
  /** Why the Git server takes nothing. */
  refuses: '',
  /** What of a new ticket could not be done. */
  half: '',
});

export function epicsSays(s: any, { path, method, body }: Call): Says {
  const what = path.match(/^\/kanban\/(epic|epics|tickets)$/)?.[1], is = s.of.epics, board = s.board;
  if (!what || method !== 'POST') return undefined;
  is.asked.push([what, body]);
  if (is.refuses) return [{ error: is.refuses }, 422];
  const answer = (more = {}): Says => { s.news(); return [{ ok: true, ...more }]; };
  if (what === 'epic') {
    const card = board.cards.find((c: any) => c.number === body.number);
    if (body.epic) card.epic = body.epic; else delete card.epic;
    return answer();
  }
  if (what === 'epics') {
    board.epics ??= [];
    if (!body.number) { const number = 1 + Math.max(0, ...board.epics.map((e: any) => e.number)); board.epics.push({ number, name: body.name, text: body.text }); return answer({ number }); }
    const { repo: _, ...given } = body;
    Object.assign(board.epics.find((e: any) => e.number === body.number), given);
    return answer({ number: body.number });
  }
  const number = 1 + Math.max(0, ...board.cards.map((c: any) => c.number)), types: Record<string, string> = { bug: 'bug', test: 'test', text: 'document', research: 'spike' };
  board.cards.unshift(ticket(number, body.title, 'wishes', { guessed: true, points: 3, type: types[body.kind] ?? '', ...(body.epic && { epic: body.epic }) }));
  return answer({ number, ...(is.half && { error: is.half }) });
}
