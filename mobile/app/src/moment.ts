// The one moment that the app shows: now, or an earlier one (docs/adr/0037). Whoever drags the point of the burn-down
// takes the numbers, the board and Home with it. While the point moves only the picture under the finger follows it; all else
// changes where it comes to rest, so that nothing comes or goes above the finger.
import { useSyncExternalStore } from 'react';
import { Platform } from 'react-native';

let at = 0, rested = 0; // 0 is now
const ears = new Set<() => void>(), rests = new Set<() => void>();
export function goTo(moment: number) {
  if (moment === at) return;
  at = moment;
  if (Platform.OS === 'web') (globalThis as { momentTest?: number }).momentTest = at; // for the tests of the screens
  for (const ear of ears) ear();
}
/** The finger is off the point, or the film is over. */
export function rest() {
  if (rested === at) return;
  rested = at;
  for (const ear of [...ears, ...rests]) ear();
}
export function backToNow() { goTo(0); rest(); }

const live = () => at;
export const seen = () => rested;
const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
export const onRest = (ear: () => void) => { rests.add(ear); return () => { rests.delete(ear); }; };
/** With `moves` it follows the finger. */
export const useMoment = (moves = false) => useSyncExternalStore(subscribe, moves ? live : seen, moves ? live : seen);
