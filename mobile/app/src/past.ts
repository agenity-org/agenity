// What agents did (docs/adr/0069, 0078): one with all its steps, at work or after its end, and the list of those that are gone. It
// is asked as the page asks for it. Its news comes with the news of the conversations, and is read now and then only.
import { useMemo, useState } from 'react';
import { sinceOf } from '../../../web/src/lib/times.js';
import { useReads, wordsOf } from './reads';
import { ask } from './store';

const REST = 5000, PAGE = 50;
export type Ticket = { number: number; title?: string };
export type Step = { n: number; at: string; kind: string; of?: string; title?: string; by?: string; took?: number; ok?: boolean };
/** by: '' is the person who looks. account_of: whose subscription, not there when it used none. theirs: why this person does not read what it did. */
export type Past = {
  id: string; name: string; team: string; kind: string; program?: string; program_name?: string; model?: string; by?: string; by_agent?: string; account_of?: string;
  began: string; ended?: string; how?: string; first?: string; says?: string; tickets: Ticket[]; tokens: number; steps: number; from?: string; next?: string; silent?: boolean; raw?: boolean; where?: string; theirs?: string;
};
export type Did = {
  agent: Past; steps: Step[]; left: number;
  made: { of: string; title: string; ticket?: number; at: string; count?: number }[]; called: { of: string; title: string; count: number; failed?: number }[];
};
type Who = { id: string; name: string; me?: boolean };
type List = { agents: Past[]; next?: string; people?: Who[] };

/** One of them by its ID, '' for none. */
export const useDid = (id: string) => useReads<Did>(id ? `/history/${encodeURIComponent(id)}` : '', REST);

/** Those that are gone, the newest first. asks: what the filter says. on: they are in front. */
export function useFinished(on: boolean, project: string, { since = '', kind = '', who = '', q = '' }: Record<string, string>) {
  const path = useMemo(() => {
    if (!on) return '';
    const is = new URLSearchParams({ limit: String(PAGE) }), from = sinceOf(since) as Date | null;
    if (project) is.set('team', project);
    if (q) is.set('q', q);
    if (who) is.set('person', who);
    if (kind) is.set('kind', kind === 'agents' ? 'agent' : 'scheduled,event,call');
    if (from) is.set('since', from.toISOString());
    return `/history?${is}`;
  }, [on, project, since, kind, who, q]);
  const first = useReads<List>(path, REST), [older, keep] = useState({ of: '', all: [] as Past[], next: '' }), [busy, setBusy] = useState(false), [wrong, setWrong] = useState('');
  const went = older.of === path, next = went ? older.next : first.is?.next ?? '';
  // The ones of before stay when somebody else has gone meanwhile.
  const all = useMemo(() => {
    const now = first.is?.agents ?? [], here = new Set(now.map((a) => a.id));
    return went ? [...now, ...older.all.filter((a) => !here.has(a.id))].sort((a, b) => String(b.ended ?? '').localeCompare(String(a.ended ?? ''))) : now;
  }, [first.is, older, went]);
  async function more() {
    if (busy || !next) return;
    setBusy(true); setWrong('');
    try { const got = await ask<List>('GET', `${path}&before=${encodeURIComponent(next)}`); keep({ of: path, all: [...all, ...got.agents], next: got.next ?? '' }); } catch (e) { setWrong(wordsOf(e)); }
    setBusy(false);
  }
  return { ...first, all: first.is ? all : null, people: first.is?.people ?? [], next, busy, wrong, more };
}
