// What the project knows (docs/adr/0036): GET /api/v1/teams/{name}/memory and what lies below it. What the answers mean is
// worked out as on the page (web/src/lib/library.js).
import { useEffect } from 'react';
import { about, helps } from '../../../web/src/lib/library.js';
import { useFocused } from './focus';
import { useReads } from './reads';
import { ask, useApp } from './store';

export type Thing = { id: string; title: string; kind: string; url?: string; when?: string; there: boolean };
export type From = { source: string; count: Record<string, number>; read?: string; said?: string };
/** Pages that are pictures, and how far they are read (docs/adr/0044). */
export type Scans = { pages: number; waiting: number; by?: string; nobody?: string; here?: boolean; size?: number; tight?: boolean; fetches?: boolean; came?: number; said?: string };
export type Lesson = { id: string; title: string; text: string; by?: string; when: string; ticket?: number; rests_on?: string[]; given?: number; helped?: number; strange?: boolean; moved?: string[]; doubt?: { why?: string }[]; state: string };
export type Library = { repo: string; starts?: boolean; sources: From[]; newest: Thing[]; scans?: Scans; lessons?: Lesson[] };
/** The files that one reads, by their names. */
export type Shelf = { files: Thing[]; kinds: string[]; total: number };
export type Hit = { id: string; title: string; url?: string; kind: string; head?: string; text: string; parts?: { text: string; hit?: boolean }[]; when: string; state: string; by?: Thing; why?: string };
export type Answer = { results: Hit[]; unknown?: string[]; near?: Hit[]; meant?: Hit[]; read?: string; not_asked?: { source: string; why: string }[] };
export type Opened = Thing & { text: string; place?: string; from?: number; cut?: boolean; part?: boolean; shown?: { message: string; quote: string }; chat?: string; state: string; by?: Thing; moved?: string[]; newer?: Thing; passages?: { place: string; text: string }[] };
type Line = { kind: string; from: Thing; to: Thing; quote: string };
export type Related = { thing: Thing; up: Line[]; down: Line[]; more?: number };

const get = <T>(team: string, part: string, asked: object) => ask<T>('GET', about(team, part, asked));
const RESTS = 20_000, OFTEN = 4000, FAILS = 10_000, SELDOM = 60_000; // so long it waits before news is read; so often it looks while something is still to come, while something could not be read or waits, and else
/** What this project knows and where that comes from. early: something is still to come: its Git server starts, or the repository or the tickets were never read. some: something was read. */
export function useLibrary(team: string) {
  const got = useReads<Library>(team && about(team), RESTS), { is, again } = got, up = useApp((a) => a.line.state === 'up'), seen = useFocused();
  const early = !!is?.repo && (!!is.starts || !['repository', 'tickets'].every((of) => is.sources.some((x) => x.source === of && (x.read || x.said)))), some = !!is?.sources.some((x) => x.read || x.said);
  const every = early || is?.scans?.fetches ? OFTEN : is?.sources.some((x) => x.said && !helps(x)) || is?.scans?.waiting ? FAILS : SELDOM;
  useEffect(() => { if (!up || !seen || !team) return; const looks = setInterval(again, every); return () => clearInterval(looks); }, [team, up, seen, every, again]);
  return { ...got, early, some };
}
export type Known = ReturnType<typeof useLibrary>;
export const search = (team: string, q: string, limit: number) => get<Answer>(team, 'search', { q, limit });
export const open = (team: string, id: string) => get<Opened>(team, 'open', { id });
export const related = (team: string, id: string, limit: number) => get<Related>(team, 'related', { id, limit });
