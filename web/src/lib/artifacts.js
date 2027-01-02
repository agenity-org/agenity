// What the Library makes of the answers about artifacts (docs/adr/0068). The page and the phone app read this file.
import { looksLike } from './looks.js';
import words from '../words/artifacts.js';

/** The three levels, by the name in the address and in the API. Teams of people come between them once there are any. */
export const LEVELS = { mine: 'me', project: 'project', organization: 'org' };
export const levelOf = (a) => Object.keys(LEVELS).find((l) => LEVELS[l] === a.level) || 'project';
/** What each level has today. The first one is where another level leads that has no such part. */
export const PARTS = { mine: ['artifacts', 'memory', 'loose'], project: ['artifacts', 'files', 'memory', 'relations', 'sources', 'code'], organization: ['artifacts'] };
/** Whose it is without a word in the address: memory, and what has no project, is the person's own. All else is of the project. */
export const usual = (part) => (['memory', 'loose'].includes(part) ? 'mine' : 'project');

const text = (asked) => new URLSearchParams(Object.entries(asked).filter(([, v]) => v)).toString();
export const list = (asked) => `/artifacts?${text(asked)}`;
export const one = (id) => `/artifacts/${encodeURIComponent(id)}`;
export const fileAt = (id, n, k) => `/api/v1${one(id)}/versions/${n}/files/${k}`;
export const pictureAt = (id, n) => `/api/v1${one(id)}/versions/${n}/picture`;

/** Who made it, as a person says it: the program, and for one that is not Agenity's own agent its name. */
export const maker = (a, program = a.program_name || a.program) => (a.how === 'a2a' ? a.from : program || a.from);
export const programName = ({ id, name }) => (id === 'a2a' ? words.others : name);

/** Of one version: its files as ws/WsPreview.svelte takes them, and which one is looked at first. */
export const lying = (files) => files.map((f, k) => ({ id: String(k), path: f.name, size: f.size }));
/** So large may a file be that is shown here. */
export const MOST = 10 << 20;
/** The sign of a kind, where there is nothing to see of it. */
export const signOf = (kind) => ({ page: 'view', picture: 'look', table: 'costs', drawing: 'look' })[kind] || 'text';
export const isTable = (name) => /\.(csv|tsv)$/i.test(name);
export const canLook = (name) => !!looksLike(name) || isTable(name) || /\.txt$/i.test(name);

/** The rows of a table that is written with commas, semicolons or tabs, at most so many, and whether there are more. */
export function rowsOf(content, most = 200) {
  const head = content.slice(0, content.search(/\r?\n|$/)), by = ['\t', ';', ','].map((c) => [c, head.split(c).length]).sort((a, b) => b[1] - a[1])[0][0];
  const rows = [];
  let row = [], cell = '', quoted = false;
  const ends = () => { row.push(cell); cell = ''; };
  const line = () => { ends(); if (row.some((c) => c.trim())) rows.push(row); row = []; };
  for (let i = 0; i < content.length && rows.length <= most; i++) {
    const c = content[i];
    if (quoted) { if (c !== '"') cell += c; else if (content[i + 1] === '"') { cell += c; i++; } else quoted = false; }
    else if (c === '"' && !cell) quoted = true;
    else if (c === by) ends();
    else if (c === '\n') line();
    else if (c !== '\r') cell += c;
  }
  if (cell || row.length) line();
  return { rows: rows.slice(0, most), more: rows.length > most };
}

/** The beginning of a text, without the signs of Markdown. */
export const unmarked = (text) => text.replace(/^#{1,6} +/gm, '').replace(/^(\s*)[-*+] +/gm, '$1• ').replace(/\*\*|__|`/g, '');
