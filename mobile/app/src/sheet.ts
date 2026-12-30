// What there is to say about one ticket besides its way: GET /api/v1/teams/{name}/tickets/{number}. It goes by the name of a
// project that is here (docs/adr/0038). An Agenity from before that does not have it, and the sheet shows the way alone.
import { useEffect, useState } from 'react';
import { ask, Refusal, useApp } from './store';

type By = { agent?: string; person?: boolean; model?: string };
export type Told = {
  server?: string; card?: { type: string; url?: string; waits_for?: string }; // waits_for: another person was asked to look
  text?: string; proven_when?: string; rule?: string; error?: string;
  models?: Record<string, string>; // what a person reads for each
  asked?: { to: string; by: By; words?: string };
  pulls?: { number: number; title: string; url?: string; into: string; open: boolean; merged: boolean; files?: string; added?: number; removed?: number }[];
  older?: number;
  several?: boolean; // people use this Agenity, and its log does not say which one it was
  proofs?: { id: string; at: string; by: By; passed: boolean; words?: string; shown?: string }[];
  talk?: { id: number; at: string; agent?: string; author?: string; text: string }[];
};
/** The picture that somebody has shown with a proof. */
export const pictureAt = (team: string, number: number, proof: string) => `/teams/${encodeURIComponent(team)}/tickets/${number}/pictures/${encodeURIComponent(proof)}`;
export function useSheet(team: string, number: number) {
  const up = useApp((a) => a.line.state === 'up'), [is, set] = useState<{ told?: Told; wrong: string; reads: boolean }>({ wrong: '', reads: true });
  useEffect(() => {
    if (!up) return;
    let here = true;
    ask<Told>('GET', `/teams/${encodeURIComponent(team)}/tickets/${number}`).then(
      (told) => here && set({ told, wrong: '', reads: false }),
      (e) => here && set((was) => ({ ...was, reads: false, wrong: e instanceof Refusal && e.status === 404 ? '' : (e instanceof Error ? e.message : String(e)).replace(/^Error: /, '') })),
    );
    return () => { here = false; };
  }, [team, number, up]);
  return is;
}
