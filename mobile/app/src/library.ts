// What the project knows (docs/adr/0036): GET /api/v1/teams/{name}/memory and what lies below it. An Agenity from before that,
// or one that does not let phones ask for it, says 404, and the app says that it is not there yet.
import { ask, Refusal } from './store';

export type Thing = { id: string; title: string; kind: string; url?: string; when?: string; there: boolean };
export type Library = { repo: string; sources: { source: string; count: Record<string, number>; read?: string; said?: string }[]; newest: Thing[] };
export type Hit = { id: string; title: string; url?: string; kind: string; head?: string; text: string; parts?: { text: string; hit?: boolean }[]; when: string; state: string; by?: Thing; why?: string };
export type Answer = { results: Hit[]; unknown?: string[]; near?: Hit[]; not_asked?: { source: string; why: string }[]; read?: string };
export class NotYet extends Error {}

async function get<T>(team: string, path: string): Promise<T> {
  try { return await ask<T>('GET', `/teams/${encodeURIComponent(team)}/memory${path}`); }
  catch (e) { throw e instanceof Refusal && e.status === 404 ? new NotYet() : e; }
}
export const library = (team: string) => get<Library>(team, '');
export const search = (team: string, words: string) => get<Answer>(team, `/search?limit=12&q=${encodeURIComponent(words)}`);
