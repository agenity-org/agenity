// The numbers of the work (GET /api/v1/progress, docs/adr/0066, 0089): how much is left of all of it, what moved, the sprint, the plan
// and how it ends. The daemon counts them, as for the page. They go with the app to an earlier moment.
import { useEffect, useRef, useState } from 'react';
import { numbersAt } from '../../../web/src/lib/numbers.js';
import { memory } from './memory';
import { useMoment } from './moment';
import { useReads } from './reads';

export type Span = 'visit' | 'today' | 'week';
export type Moved = { done: number; came: number; out?: number; sized?: number; dropped?: number; left: number; tickets?: number; kinds?: Kinds[]; hours?: number };
type Kinds = { kind: string; points: number; tickets: number };
export type End = { is: string; likely: string; plan?: number; days?: number; leaves?: boolean; pace?: Moved & { hours: number } };
export type Plan = { nr: number; state: string; at: string; of: number; left: number; tickets: number; ends?: string };
export type Sprint = { from: string; until: string; goal?: number | string; proven: number; of: number; even: number; steps: { at: string; left: number }[] };
export type Velocity = { hours: number; days?: boolean; last?: number[]; mean: number; trend?: string; needs?: number };
export type Stretch = { from: string; until: string; over?: boolean; first: number; checks: number; again: number; tickets: number };
export type Repeat = { number: number; title: string; times: number; tokens: number; price?: number; repairs?: number[] };
export type Once = Stretch & { few: number; tell: number; stop: number; since?: string; read: number; reread: number; last?: Stretch[]; list?: Repeat[]; many?: number; shut?: { place: string; share: number; by: number[]; anew: number }[] };
export type Line = { from: string; to: string; left: number[] };
export type Its = {
  name: string; unit: string; trouble?: string; as_of?: string; of: number; done: number; left: number; tickets?: [number, number]; line?: Line; moved?: Record<Span, Moved>;
  sprint?: Sprint; velocity?: Velocity; end?: End; plans?: Plan[]; first_plan?: { is: string; sized?: number; tickets?: number; need?: number }; came?: Moved; scores?: { axis: string; score?: number | null; of?: number }[]; once?: Once; price?: { one?: number };
};
export type Numbers = {
  now: string; past?: boolean; first_visit?: boolean; since: Record<Span, string>; projects: Its[]; together?: Its; without?: number; once?: Once;
  days?: { day: string; done: number; came: number }[]; finished?: { number: number; title: string; kind: string; points: number; by?: string; at: string; in: Span[] }[]; many?: Record<Span, number>;
  waits?: { tickets: number; open: number; since?: string; for: string }; took?: { kind: string; tickets: number; half: number }[]; price?: { tokens: number; points: number; one?: number };
  on?: { id: string; name?: string; whose?: string; tokens: number }[]; on_nobody_knows?: number; looks?: { days: number; by: { who: string; times: number; found: number; each?: number }[] };
};
const REST = 3000;

/**
 * project: '' for all of them. is: what Agenity said last of it. waits: that is of another moment than the app shows.
 * old: this Agenity does not count them, so Home stands as it did before.
 */
export function useNumbers(project: string) {
  const at = useMoment(), got = useReads<Numbers>(numbersAt(project || null, at), REST), last = useRef<{ of: string; at: number; is: Numbers } | null>(null);
  const [kept] = useState(() => memory.read<{ of?: string; is?: Numbers; old?: boolean }>('numbers')); // what the phone knew last stands there before anybody is asked
  if (!last.current && kept?.is && kept.of === project) last.current = { of: project, at: 0, is: kept.is };
  if (got.is) last.current = { of: project, at, is: got.is };
  useEffect(() => { if (got.status === 404) memory.write('numbers', { old: true }); else if (got.is && !at) memory.write('numbers', { of: project, is: got.is }); }, [got.is, got.status, at, project]);
  const was = last.current?.of === project ? last.current : null, other = !!was && was.at !== at; // of another moment: it stays until the next ones come, and not longer
  return { is: other && got.trouble ? null : was?.is ?? null, waits: other, trouble: got.trouble, old: got.status === 404 || (!got.is && !!kept?.old), again: got.again };
}
