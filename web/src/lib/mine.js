// What the page makes of what a person has here (docs/adr/0042): no element of the page in here.
import { w } from '../words/index.js';

/** The sentences by where they hold: those that hold everywhere first, then each project by its name. The newest is the first. */
export function byPlace(things) {
  const all = new Map([['', { project: '', team: '', of: [] }]]);
  for (const t of things.filter((t) => t.kind === 'said')) {
    const at = t.project || '';
    if (!all.has(at)) all.set(at, { project: at, team: t.team || at, of: [] });
    all.get(at).of.push(t);
  }
  const [everywhere, ...projects] = all.values();
  return [everywhere, ...projects.sort((a, b) => a.team.localeCompare(b.team))].filter((g) => g.of.length);
}

/** To whom it was said or who has shown it, as the page calls them now: a lead to whom nobody gave a name by its project. Somebody who is not here any more keeps their name. */
export const whoOf = (thing, chat) => {
  const name = chat?.name || thing.from || '', is = w.home.agent(name, chat?.lead);
  return is !== name && w.home.called(chat.team) === chat.team ? w.frame.leadOf(chat.team) : is;
};

/** The things that an answer of the search names, each once and in its order, with the passage that says it. */
export function foundOf(hits, things) {
  const seen = new Set();
  return hits.flatMap((h) => {
    const id = h.id.replace(/^own:|[@#].*$/g, ''), thing = things.find((t) => t.id === id);
    if (!thing || seen.has(id)) return [];
    seen.add(id);
    return [{ thing, hit: h }];
  });
}
