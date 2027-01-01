// What the stand-in for the daemon says about what belongs to no project (docs/adr/0083). By which rules it is sorted, and who may move what where, is
// proven in the daemon (internal/artifacts, internal/runtimehttp).
import type { Call, Says } from './call';

type Pile = { why: string; project?: string; word?: string; person?: string };
type Thing = { id: string; title: string; kind: string; changed: string; of: Pile; lies?: string };
type Said = { id: string; at: string; n: number; project?: string; person?: string; away?: boolean };

/** So many things of one pile. */
export const pile = (of: Pile, titles: string[], days = 2): Thing[] =>
  titles.map((title, i) => ({ id: `${of.why}-${of.project ?? of.word ?? of.person ?? ''}-${i}`, title, kind: 'document', changed: new Date(Date.now() - (days + i) * 86_400_000).toISOString(), of }));

/** Its state: `api.of.loose` in a test. */
export const loose = () => ({
  things: [] as Thing[],
  said: [] as Said[],
  asked: [] as any[],
  changed: [] as string[], // what somebody has changed since: it does not come back
  names: {} as Record<string, string>, // of people, by their ID
  no: '', // why it does not move
});

const SHOWN = 50;
export function looseSays(s: any, { method, path, body }: Call): Says {
  if (!/^\/loose(\/|$)/.test(path)) return undefined;
  const is = s.of.loose as ReturnType<typeof loose>, here = is.things.filter((t) => !t.lies);
  if (method === 'GET') {
    const piles = new Map<string, Thing[]>();
    for (const t of here) piles.set(JSON.stringify(t.of), [...(piles.get(JSON.stringify(t.of)) ?? []), t]);
    return [{
      total: here.length, said: [...is.said].reverse(),
      piles: [...piles].map(([of, its]) => ({ ...JSON.parse(of), things: its.map((t) => t.id), shown: JSON.parse(of).why === 'gone' ? [] : its.slice(0, SHOWN).map(({ id, title, kind, changed }) => ({ id, title, kind, changed })) })),
    }];
  }
  const [, id] = path.match(/^\/loose\/([^/]+)\/back$/) ?? [];
  if (id) {
    const back = is.things.filter((t) => t.lies === id && !is.changed.includes(t.id));
    for (const t of back) delete t.lies;
    is.said = is.said.filter((y) => y.id !== id);
    return [{ n: back.length }];
  }
  is.asked.push(body);
  if (is.no) return [{ error: is.no }, 409];
  const moves = here.filter((t) => body.things.includes(t.id)), said: Said = { id: `yes-${is.asked.length}`, at: new Date().toISOString(), n: moves.length, project: body.project, person: body.person && is.names[body.person], away: body.away };
  for (const t of moves) t.lies = said.id;
  is.said.push(said);
  return [{ said }];
}
