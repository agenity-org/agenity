// How this phone comes in: the try that runs, and how the last one ended. The page only shows it. A
// tap on a link can open that page anew, and nothing of it may be lost then.
import * as Device from 'expo-device';
import { addEventListener, clearInitialURL, getLinkingURL } from 'expo-linking';
import { router } from 'expo-router';
import { useSyncExternalStore } from 'react';
import { feel } from './feel';
import { line } from './line/line';
import { connect } from './store';

type Coming = { goes: boolean; again: boolean; wrong: string };
const NOTHING: Coming = { goes: false, again: false, wrong: '' };
export const NO_CODE = 'This is not a code of Agenity.';
const SEEN = 700; // so long one sees that it is tried, also when the no is there at once

let now = NOTHING;
const ears = new Set<() => void>();
const set = (to: Coming) => { now = to; for (const ear of ears) ear(); };
const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
export const useComing = () => useSyncExternalStore(subscribe, () => now, () => now);

let turn = 0; // the number of the try whose answer counts
let runs = ''; // its link
let failed = ''; // the link of the last one, when it came to nothing
let came = ''; // the link with which this phone has come in

/** Says on the page what is in the way, before anything was tried. */
export const say = (wrong: string) => set({ ...now, wrong });

/** Uses a code: scanned, pasted or tapped. */
export async function come(text: string) {
  const link = text.trim();
  if (runs && (runs === link || !line.isCode(link))) return; // the camera sees the same code many times
  if (!line.isCode(link)) return say(NO_CODE);
  const mine = ++turn, again = failed === link, began = Date.now(), wanted = () => mine === turn;
  runs = link;
  set({ goes: true, again, wrong: '' });
  feel.tap();
  try {
    if (!(await connect(link, Device.deviceName || Device.modelName || 'My phone', wanted))) return;
    runs = failed = ''; came = link;
    feel.good();
    router.replace('/chats');
  } catch (e) {
    await new Promise((go) => setTimeout(go, began + SEEN - Date.now()));
    if (!wanted()) return;
    runs = ''; failed = link;
    feel.wrong();
    set({ ...NOTHING, wrong: (again ? 'Tried again. ' : '') + (e instanceof Error ? e.message : String(e)) });
  }
}

/** The person does not want to wait any more. An answer that comes after it changes nothing. */
export function giveUp() {
  turn++;
  runs = '';
  line.giveUp();
  set(NOTHING);
}

/** The page is left. What it has said is over, unless a try runs. */
export const leaves = () => { if (!runs) set(NOTHING); };

/** Hears the links that somebody taps on this phone. Each tap counts, also one on the same link. */
export function listen() {
  const hear = (url: string | null) => { if (url?.includes('phone#')) come(url); };
  const end = addEventListener('url', (e) => hear(e.url));
  const first = getLinkingURL(); // the one that has started the app
  clearInitialURL();
  if (first !== came) hear(first); // Android tells it again when the app comes back from its list
  return () => end.remove();
}
