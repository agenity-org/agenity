// What the project knows (docs/adr/0036): GET /api/v1/teams/{name}/memory and what lies below it. What the answers mean is
// worked out as on the page (web/src/lib/library.js).
import { about } from '../../../web/src/lib/library.js';
import { ask, Refusal } from './store';

export type Thing = { id: string; title: string; kind: string; url?: string; when?: string; there: boolean };
export type From = { source: string; count: Record<string, number>; read?: string; said?: string };
export type Library = { repo: string; starts?: boolean; sources: From[]; newest: Thing[] };
export type Hit = { id: string; title: string; url?: string; kind: string; head?: string; text: string; parts?: { text: string; hit?: boolean }[]; when: string; state: string; by?: Thing; why?: string };
export type Answer = { results: Hit[]; unknown?: string[]; near?: Hit[]; read?: string; not_asked?: { source: string; why: string }[] };
export type Opened = Thing & { text: string; place?: string; from?: number; cut?: boolean; part?: boolean; shown?: { message: string; quote: string }; chat?: string; state: string; by?: Thing; moved?: string[]; newer?: Thing; passages?: { place: string; text: string }[] };
type Line = { kind: string; from: Thing; to: Thing; quote: string };
export type Related = { thing: Thing; up: Line[]; down: Line[]; more?: number };

/** An Agenity from before that, or one that does not let phones ask for it: the app says that it is not there yet. */
export class NotYet extends Error {}

const get = <T>(team: string, part: string, asked: object) => ask<T>('GET', about(team, part, asked));
export const library = (team: string) => get<Library>(team, '', {}).catch((e) => { throw e instanceof Refusal && e.status === 404 ? new NotYet() : e; });
export const search = (team: string, q: string, limit: number) => get<Answer>(team, 'search', { q, limit });
export const open = (team: string, id: string) => get<Opened>(team, 'open', { id });
export const related = (team: string, id: string, limit: number) => get<Related>(team, 'related', { id, limit });
