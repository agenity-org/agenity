// What a screen reads from Agenity at one address: at once what was known of it, then what is so now, and again when there is
// news, while the screen is in front (docs/adr/0089). It is kept until the app ends or the phone is connected with another Agenity.
import { useFocusEffect } from 'expo-router';
import { useCallback, useRef, useState } from 'react';
import { ask, onNews, Refusal, state, subscribe as onStore, useApp } from './store';

/** is: what it says, null while nobody knows. at: when it came. status: 404 where this Agenity has no such thing. */
export type Read<T> = { is: T | null; at: number; trouble: string; status: number };
const REST = 1200; // an agent at work is news many times a second
const known = new Map<string, { is: unknown; at: number }>();
onStore(() => { if (state().phase === 'new') known.clear(); });
export const wordsOf = (e: unknown) => (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '');

/** path: '' while there is nothing to read. rest: how long it waits at least before news is read. like: what was known at that address stands until this one has answered. The promise of again() is kept when the answer is there. */
export function useReads<T>(path: string, rest = REST, like = ''): Read<T> & { again(): Promise<void> } {
  const up = useApp((a) => a.line.state === 'up'), [got, set] = useState<Read<T> & { of: string }>({ of: '', is: null, at: 0, trouble: '', status: 0 }), now = useRef<() => Promise<void>>(async () => {});
  useFocusEffect(useCallback(() => {
    if (!path) return;
    let over = false, asks: Promise<void> | null = null, more = false, last = 0, timer: ReturnType<typeof setTimeout> | undefined;
    const read = (): Promise<void> => {
      clearTimeout(timer);
      if (asks) { more = true; return asks; }
      last = Date.now();
      asks = ask<T>('GET', path).then((is) => { known.set(path, { is, at: Date.now() }); if (!over) set({ of: path, is, at: Date.now(), trouble: '', status: 0 }); },
        (e) => { const was = known.get(path); if (!over) set({ of: path, is: (was?.is as T) ?? null, at: was?.at ?? 0, trouble: wordsOf(e), status: e instanceof Refusal ? e.status : 0 }); })
        .then(() => { asks = null; if (more && !over) { more = false; soon(); } });
      return asks;
    };
    const soon = () => { clearTimeout(timer); timer = setTimeout(read, Math.max(0, last + rest - Date.now())); };
    const quiet = onNews(soon);
    now.current = read;
    read();
    return () => { over = true; clearTimeout(timer); quiet(); };
  }, [path, up, rest]));
  const was = known.get(path), is = got.of === path ? got : { is: (was?.is as T) ?? null, at: was?.at ?? 0, trouble: '', status: 0 };
  return { is: is.is ?? (known.get(like)?.is as T) ?? null, at: is.at, trouble: is.trouble, status: is.status, again: useCallback(() => now.current(), []) };
}

/** What this Agenity says of itself and of this phone. address: where a browser opens its page, where there is one that a phone reaches. */
export const useAgenity = () => useReads<{ name: string; version: string; address?: string }>('/phone').is;
