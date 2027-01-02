// What agents made for a person, as the Library shows it (docs/adr/0068): GET /api/v1/artifacts and what lies below it. What the answers
// mean is worked out as on the page (web/src/lib/artifacts.js). Here it is read: what one does with it is done on the page.
import * as page from '../../../web/src/lib/artifacts.js';

export type Level = 'mine' | 'project' | 'organization';
/** The parts that the app has. What the page has besides stands in docs/adr/0089. */
const HERE = ['artifacts', 'files', 'memory', 'sources'] as const;
export type Part = (typeof HERE)[number];
export type Glance = { is?: string; picture?: boolean; words?: string; rows?: string[][] };
export type Artifact = {
  id: string; title: string; kind: string; level: string; team?: string; ticket?: number; from?: string; program?: string; program_name?: string; how?: string;
  asked?: boolean; closed?: boolean; stays?: string; version: number; last?: number; changed: string; where?: string; link?: string; wants?: { by?: string; version?: number }; look?: Glance;
};
export type Version = { n: number; at: string; from?: string; program?: string; how?: string; path?: string; says?: string; kind?: string; files?: { name: string; size: number }[]; look?: Glance };
export type Use = { kind: 'ticket' | 'message' | 'repository'; team?: string; number?: number; id?: string; with?: string; at?: string; where?: string; link?: string };
export type Whole = { artifact: Artifact; versions: Version[]; used?: Use[]; may: { raise?: string }; programs?: Record<string, string> };
export type List = { artifacts: Artifact[]; next?: string; kinds: string[]; programs: { id: string; name: string }[]; total: number };
export type File = { id: string; path: string; size: number };

export const LEVELS = page.LEVELS as Record<Level, string>;
export const levelOf = page.levelOf as (a: Artifact) => Level;
export const usual = page.usual as (part: string) => Level;
export const partsOf = (level: Level) => HERE.filter((part) => (page.PARTS as Record<Level, string[]>)[level].includes(part));
export const list = page.list as (asked: Record<string, string | number>) => string;
export const one = page.one as (id: string) => string;
export const maker = page.maker as (a: Artifact) => string;
export const programName = page.programName as (p: { id: string; name: string }) => string;
export const signOf = page.signOf as (kind: string) => 'view' | 'look' | 'costs' | 'text';
export const unmarked = page.unmarked as (text: string) => string;
export const lying = page.lying as (files: { name: string; size: number }[]) => File[];
export const canLook = page.canLook as (name: string) => boolean;
export const isTable = page.isTable as (name: string) => boolean;
export const rowsOf = page.rowsOf as (content: string, most?: number) => { rows: string[][]; more: boolean };
export { MOST } from '../../../web/src/lib/artifacts.js';
/** Below /api/v1, as the app asks for everything (store.ts). */
const below = (address: string) => address.replace(/^\/api\/v1/, '');
export const fileAt = (id: string, n: number, file: string) => below(page.fileAt(id, n, file));
export const pictureAt = (id: string, n: number) => below(page.pictureAt(id, n));
