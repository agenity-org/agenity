// What the person likes, on this phone only. tells is whether the phone says what is new while the
// app is closed; until they have said yes or no the app asks.
import { useSyncExternalStore } from 'react';
import { safe } from './safe';

/** voice is the one of this phone, natural that of Agenity: "" for the usual one. look: light, dark, or "" as the phone. */
export type Liked = { language: string; voice: string; natural: string; rate: number; lock: boolean; look: '' | 'light' | 'dark'; tells?: boolean };
const KEY = 'liked', USUAL: Liked = { language: '', voice: '', natural: '', rate: 1, lock: false, look: '' };
let now: Liked | null = null;
const ears = new Set<() => void>();
export const liked = {
  get(): Liked { if (!now) { try { now = { ...USUAL, ...JSON.parse(safe.get(KEY) ?? '{}') }; } catch { now = USUAL; } } return now!; },
  set(part: Partial<Liked>) { now = { ...liked.get(), ...part }; safe.set(KEY, JSON.stringify(now)); for (const ear of ears) ear(); },
};
export const useLiked = () => useSyncExternalStore((ear) => { ears.add(ear); return () => { ears.delete(ear); }; }, liked.get, liked.get);
