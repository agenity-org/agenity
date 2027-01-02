// The one filter of the app (docs/adr/0074, 0089): above every place, with the project as its first kind. What is chosen holds
// until the person changes it, also when the app is started again. The rules are the page's (web/src/lib/filter.js).
import { useCallback, useMemo, useSyncExternalStore } from 'react';
import { useFocusEffect } from 'expo-router';
import { inOrder, PROJECT, stays, whole } from '../../../web/src/lib/filter.js';
import words from '../../../web/src/words/filter.js';
import frame from '../../../web/src/words/frame.js';
import { choose, useHome } from './home';
import { memory } from './memory';
import { useProject } from './project';
import { state, subscribe as onStore } from './store';
import t from './words/home.js';

export type Option = { id: string; label: string; count?: number };
/** What one can filter by. every: the word for no choice. usual: what is chosen then. ofProject: another project has other ones. word: a word that stands in it. */
export type Kind = { id: string; label: string; every?: string; usual?: string; options?: Option[]; value?: string; onchange?(id: string): void; ofProject?: boolean; order?: boolean; word?: boolean; first?: boolean };
/** A kind with what is chosen of it: in words (says), and take() for another one. */
export type Whole = Kind & { usual: string; value: string; options: Option[]; chosen: boolean; says: string; take(id: string): void };
type Asks = Record<string, string>;

const USED = 6; // so many projects are remembered as the last ones
type Known = { asks: Record<string, Asks>; used: string[] };
const NOTHING: Known = { asks: {}, used: [] };
/** What the place in front offers. place: its name. one: it shows one project, so this one cannot be taken out. It stays while the filter lies open above it. */
type Offer = { place: string; kinds: Kind[]; one: boolean };
let now = NOTHING, began = false, given: Offer = { place: '', kinds: [], one: false };
const offered = new Map<string, Kind[]>(), ears = new Set<() => void>(), none: Asks = {};
const tell = () => { for (const ear of ears) ear(); };
const subscribe = (ear: () => void) => { ears.add(ear); return () => { ears.delete(ear); }; };
function known() {
  if (!began && state().phase === 'ready') { began = true; now = { ...NOTHING, ...memory.read<Known>('filter') }; }
  return now;
}
function change(part: Partial<Known>) { now = { ...known(), ...part }; memory.write('filter', now); tell(); }
onStore(() => { if (state().phase === 'new' && began) { began = false; now = NOTHING; tell(); } });

const set = (place: string) => (to: Asks) => change({ asks: { ...known().asks, [place]: { ...known().asks[place], ...to } } });
/** Another project, '' for all of them. What belongs to the one before is no choice any more. */
export function take(project: string) {
  const asks = Object.fromEntries(Object.entries(known().asks).map(([place, is]) => [place, offered.has(place) ? stays(offered.get(place)!, is) as Asks : is]));
  change({ asks, used: project ? [project, ...known().used.filter((one) => one !== project)].slice(0, USED) : known().used });
  choose(project || null);
}

/** What is chosen in this place, by the names of its kinds. */
/** What a page itself puts into its filter: the label somebody taps in a list, or everything when nothing fits. */
export const sift = (place: string, to: Asks) => set(place)(to);
export const useAsked = (place: string): Asks => useSyncExternalStore(subscribe, () => known().asks[place] ?? none, () => none);
/** The place says what one can filter by while it is in front. */
export function useOffer(place: string, kinds: Kind[], one: boolean) {
  const is = JSON.stringify([place, kinds, one]);
  useFocusEffect(useCallback(() => { given = { place, kinds, one }; offered.set(place, kinds); tell(); }, [is]));
}
export const useOffered = () => useSyncExternalStore(subscribe, () => given, () => given);
export const useUsed = () => useSyncExternalStore(subscribe, () => known().used, () => NOTHING.used);

/** Everything that one can choose in this place, the project first, and how the order is chosen. */
export function useKinds({ place, kinds, one }: Offer) {
  const asks = useAsked(place), { names, project, team } = useProject(), { home } = useHome();
  return useMemo(() => {
    const waits = new Map(home?.projects?.map((p) => [p.name, p.for_you]));
    const of = { id: PROJECT, label: frame.project, every: names.length > 1 ? words.every : undefined, value: one ? team : project, onchange: take, options: names.map((name) => ({ id: name, label: t.called(name), count: waits.get(name) || undefined })) };
    const all = [whole(of, {}, () => {}), ...inOrder(kinds).map((kind: Kind) => whole(kind, asks, set(place)))] as Whole[];
    /** A place that shows one project always has one, and where there is only one nobody has chosen it. */
    return { kinds: all.filter((kind) => !kind.order), orders: all.filter((kind) => kind.order), fixed: one || names.length < 2 };
  }, [place, kinds, one, asks, names.join('\n'), project, team, home]);
}
/** Nothing is chosen any more. What the place itself keeps, it takes back itself. */
export function clear({ place, kinds, one }: Offer) { for (const kind of kinds) if (kind.onchange && kind.value !== (kind.usual ?? '')) kind.onchange(kind.usual ?? ''); change({ asks: { ...known().asks, [place]: {} } }); if (!one) take(''); }
