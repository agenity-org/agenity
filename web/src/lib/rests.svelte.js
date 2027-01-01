// What a person can do for agents that rest (docs/adr/0048). Why they do is in agentHalt.js.
import { askOnto, canContinue } from './continue.svelte.js';
import { to } from './here.svelte.js';
import { live } from './live.svelte.js';
import { toMoney } from './plan.svelte.js';
import { w } from '../words/index.js';

/** The one way on for those who rest for one reason: { says, does } or { says, href }, null where there is none. */
export function wayOn(all) {
  if (all[0].halt === 'money') return { says: w.frame.giveMore, does: () => toMoney(all[0].of) };
  if (all.length > 1) return { says: w.frame.otherModels, href: to('team', 'agents') };
  return canContinue(live.sessions.find((s) => s.name === all[0].who)) ? { says: w.frame.continueWith, does: () => askOnto(all[0].who) } : null;
}
