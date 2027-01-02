// What there is to say about one ticket besides its way: GET /api/v1/teams/{name}/tickets/{number}. It goes by the name of a
// project that is here (docs/adr/0038). An Agenity from before that does not have it, and the sheet shows the way alone.
import { useEffect, useState } from 'react';
import type { Round } from './parts/Checks';
import type { Again } from './parts/TicketNow';
import { ask, Refusal, useApp } from './store';
import type { Ticket } from './table';

export type By = { agent?: string; person?: boolean; model?: string };
export type Mark = { step: string; at: string; how?: string; by?: By };
/** A card that an agent has laid for the size of a ticket, and a vote about it. */
export type Vote = { card: string; round?: number; question?: string; because?: string; model?: string };
export type Cards = { at: string; points: number; cards: Vote[]; missing?: string[]; like?: number };
export type Hand = { agent?: string; person?: boolean; model?: string; role?: string; built?: boolean; uses?: unknown[] };
export type Told = {
  repo?: string; server?: string; card?: Ticket & { back?: number; held?: { reds?: number; by?: string; test?: string; no_test?: boolean; place?: string }; elsewhere?: { project: string; since: string }[] }; // waits_for: another person was asked to look
  epic?: { number: number; name: string };
  steps?: string[]; way?: Mark[]; // the steps that a ticket of this project goes through, and what happened. An Agenity from before 0082 has no steps
  looked?: { name: string; state: string; value?: number; of?: number; why?: string; parts?: unknown }[]; out?: { how: string; run?: string; step?: string; place?: string; commit?: string; at: string }; round?: Round;
  second_reader?: { now?: { state: string; who?: string; by?: string; at?: string; commit?: string; person?: boolean; why?: string; points?: { what: string; file?: string; line?: number }[] }; word?: { yes: boolean; by?: string }; why?: string };
  hands?: Hand[]; poker?: Cards; yours?: boolean; voices?: number; roles?: Record<string, string>; waited?: number; counts?: string; again?: Again; no_pulls?: string;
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
