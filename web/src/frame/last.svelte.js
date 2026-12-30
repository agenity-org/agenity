// The agent whose work the person looked at last, in this browser: one tap in the bar of a phone leads back to it.
import { untrack } from 'svelte';
import { paneAgents } from '../components/ws/layoutWs.js';
import { isItself, seenItself } from '../lib/itself.svelte.js';
import { live } from '../lib/live.svelte.js';

const KEY = 'ws-agent';
let last = $state((() => { try { return localStorage.getItem(KEY) || ''; } catch { return ''; } })());

export function sees(name) {
  if (!name || name === untrack(() => last)) return; // whoever says it in an effect does not say it again when another one is looked at
  last = name;
  try { localStorage.setItem(KEY, name); } catch {}
}
/** While it is there, else the first one that works, else ''. */
export const lastAgent = () => (isItself(last) ? seenItself() : live.sessions.some((s) => s.name === last)) ? last : paneAgents(live.sessions)[0] || '';
