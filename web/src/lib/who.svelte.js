// Who is signed in here, for whatever shows it: who() is { name, address, letters, signOut }, or null where nobody says it, as on a PC for one person.
// Where Agenity tells people apart it says so itself (people.svelte.js). Where it asks nobody and a sign-in gate stands in front, the gate says it:
// oauth2-proxy answers GET /oauth2/userinfo with whom it let in. That is there to be shown. No right hangs on it, and the daemon does not hear it.
import { live, signOut } from './live.svelte.js';
import { people, tellsApart } from './people.svelte.js';

let letIn = $state.raw(null); // { name, address }, as the gate said last

/** Asks the gate, for an $effect: again when it lets in somebody else. Where no gate stands in front nothing goes out. */
export async function askGate() {
  if (!live.gate || tellsApart()) return;
  const r = await fetch('/oauth2/userinfo').catch(() => null);
  if (!r) return; // the line is cut, and it is still the same person
  const said = r.ok ? await r.json().catch(() => null) : null;
  letIn = said && { name: said.preferredUsername || '', address: said.email || '' };
}

/** `address` is '' where there is none, and `name` is the address where there is no name. `signOut` is null where nobody can; a button calls leave() of
 *  frame/does.svelte.js, which asks first when something would be lost. */
export function who() {
  const me = tellsApart() ? people().me : null;
  const address = (tellsApart() ? me?.mail : letIn?.address) || '', name = (tellsApart() ? me?.name && me.shown : letIn?.name) || address;
  return name ? { name, address, letters: lettersOf(me?.name || name), signOut: live.takesToken || live.gate ? signOut : null } : null;
}

/** One or two letters that stand for somebody: "Ada Lovelace" and "ada.lovelace@example.org" are AL. */
function lettersOf(name) {
  const words = name.split('@')[0].split('+')[0].match(/[\p{L}\p{M}\p{N}]+/gu) ?? [];
  return [words[0], words.length > 1 ? words.at(-1) : ''].map((word) => [...(word ?? '')][0] ?? '').join('').toLocaleUpperCase();
}
