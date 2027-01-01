// What the stand-in for the daemon says about the texts (docs/adr/0080): some of them, one of each form. Which there are, who reads each one and when, is
// proven in the daemon (internal/texts, internal/rules, internal/runtimehttp).
import type { Call, Says } from './call';

type Text = { id: string; name: string; who: string; shipped: string; most: number; marks?: { name: string; is: string; must?: boolean }[]; limits?: string[]; adds?: string; all?: boolean; only?: boolean };
const LIMITS: Record<string, [string, string]> = { 'red-checks': ['Red checks in a row, then a ticket stands still', '3'] };
const TEXTS: Text[] = [
  { id: 'everybody', name: 'For everybody', who: 'Every agent, first of all', most: 8000, shipped: 'You are one of several agents.\n\n- After {red-checks} red checks in a row your ticket stands still.', limits: ['red-checks'] },
  { id: 'project', name: 'For one project', who: 'Every agent of this project, after the text for everybody', most: 8000, shipped: '', only: true, adds: 'As long as nothing stands here, Agenity writes there who is in the project and how they reach each other.' },
  { id: 'lead', name: 'For a lead', who: 'A lead that begins at once, when it starts', most: 12000, shipped: '## You lead this work\n\n> {goal}', marks: [{ name: 'goal', is: 'what the person wants, in their words', must: true }] },
  { id: 'builder', name: 'For a builder', who: 'Whoever builds a ticket, with its first page', most: 3000, shipped: 'Begin with it now.\n\nWhen it is done, hand it in with number {number}.', marks: [{ name: 'number', is: 'the number of the ticket', must: true }, { name: 'proven', is: 'what has to be seen before the ticket counts as done' }], adds: 'Above it stands the title of the ticket.' },
  { id: 'place', name: 'About the place', who: 'Every agent, with what it can reach from here', most: 6000, shipped: '', all: true },
  { id: 'itself', name: 'For Agenity itself', who: 'The one you speak with above all projects', most: 12000, shipped: 'You are Agenity itself.', all: true },
];

/** Its state: `api.of.texts` in a test. */
export const texts = () => ({
  set: {} as Record<string, Record<string, { is: string; was: string; by: string; at: string }>>, // what was written, by project ('' for all) and text
  told: [] as any[],
  may: true,
  refuses: '', // why the next change is not taken
  beside: undefined as undefined | { installation?: string; tools?: string[] },
});

export function textsSays(s: any, { method, path, query, body }: Call): Says {
  if (!path.startsWith('/rules/texts')) return undefined;
  const is = s.of.texts as ReturnType<typeof texts>, project: string = (method === 'GET' ? query.get('project') : body.project) ?? '';
  const mine = (is.set[project] ??= {}), base = (t: Text) => (project && is.set['']?.[t.id]?.is) || t.shipped;
  const answer = (): Says => [{
    project, changed: Object.keys(mine).length, may: is.may, ...(project && { file: { path: '.agenity/rules/texts.md', waits: !!Object.keys(mine).length } }),
    texts: TEXTS.filter((t) => project || !t.only).map((t) => {
      const set = mine[t.id], above = project && is.set['']?.[t.id], text = set?.is ?? base(t);
      return {
        id: t.id, name: t.name, who: t.who, most: t.most, marks: t.marks, adds: t.adds, all: t.all, is: text, limits: (t.limits ?? []).filter((l) => text.includes(`{${l}}`)).map((id) => ({ id, name: LIMITS[id][0], is: LIMITS[id][1] })),
        ...(set ? { set: { base: base(t), was: set.was, by: set.by, at: set.at } } : above && { above: { by: above.by, at: above.at } }),
        ...(t.only && !text && { now: 'You work with ann and ben.' }), ...(t.id === 'place' && { beside: is.beside }),
      };
    }),
  }];
  if (method === 'GET') return answer();
  if (is.refuses) { const why = is.refuses; is.refuses = ''; return [{ error: why }, 409]; }
  is.told.push(body);
  const one = TEXTS.find((t) => t.id === body.text);
  if (path.endsWith('/back')) { for (const t of body.text ? [one!] : TEXTS) delete mine[t.id]; return answer(); }
  if (!one) return [{ error: 'There is no such text.' }, 409];
  if (body.body === base(one)) delete mine[one.id];
  else mine[one.id] = { is: body.body, was: mine[one.id]?.is ?? base(one), by: 'Ada', at: new Date().toISOString() };
  return answer();
}
