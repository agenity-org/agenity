// The tickets of a project as the daemon lays them on the table: GET /api/v1/teams/{name}/board (docs/adr/0089). It is what the
// Board of the page shows, asked for by the name of the project. An Agenity from before that gives 404, and then the Board shows
// the course alone (parts/OldBoard.tsx). What of it stands where, the page says (web/src/lib/backlog.js).
import { chosen as chosenOf, standsAt as standsOf, under as underOf, wayOf as wayAs } from '../../../web/src/lib/backlog.js';
import { useReads } from './reads';

export type Some = { id: string; tickets: number; points: number; unsized?: number };
export type Whole = { tickets: number; points: number; parts: Some[]; kinds: Record<string, { open: number; all: number }> };
export type Epic = Whole & { number: number; name: string; text?: string; url?: string; closed?: boolean; done?: boolean };
/** One ticket. when: in which part of the backlog it comes. asked: who is to look at it, 'person' for a person. passed and now: what stands-at reads. */
export type Ticket = {
  number: number; title: string; url?: string; column: string; type: string; kind: string; epic?: number; when: string; points: number; updated: string;
  guessed?: boolean; dealt?: boolean; named?: boolean; own?: boolean; handed?: boolean; asked?: string; waits_for?: string; agent?: string; sprint?: boolean;
  labels?: { name: string }[]; assignees?: string[]; passed?: string[]; now?: Record<string, string>;
};
/** sprint_columns and next are there while a sprint runs; left_out: so many older proven ones stand only in the answer with all of them. */
export type Table = {
  repo: string; server?: string; as_of?: string; error?: string; columns: Some[]; cards: Ticket[]; left_out?: number;
  epics: Epic[]; no_epic: Whole; backlog: Whole; sprint?: { until: string } & Record<string, unknown>; sprint_columns?: Some[]; next?: string; steps: string[];
};
export type Stand = { step: string; is: string };

export const chosen = chosenOf as unknown as (cards: Ticket[], by: Partial<Record<'q' | 'show' | 'kind' | 'epic' | 'label' | 'who', string>>, epicOf?: (n?: number) => string) => Ticket[];
export const under = underOf as unknown as (cards: Ticket[], by: string) => Map<string | number, Ticket[]>;
export const standsAt = standsOf as unknown as (card: unknown, steps: string[]) => Stand[];
export const wayOf = wayAs as unknown as (whole: Whole) => { unit: 'ticket' | 'point'; done: number; all: number; parts: [string, number][] };

const pathOf = (team: string) => `/teams/${encodeURIComponent(team)}/board`;
/** every: also the older ones that are proven. What was there without them stands until they are there. */
export const useTable = (team: string, every: boolean) => useReads<Table>(team ? pathOf(team) + (every ? '?all=1' : '') : '', undefined, team ? pathOf(team) : '');
