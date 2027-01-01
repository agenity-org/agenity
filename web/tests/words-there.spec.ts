// A page names its words by their place in src/words. When a word goes, whoever still names it shows nothing, or "undefined", and no other test
// sees that. So every name is looked up here, also those behind a short one (`const t = w.users`).
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { expect, test } from '@playwright/test';

const SRC = fileURLToPath(new URL('../src', import.meta.url));
// What every text, list and function has, and a word can be one of them.
const COMMON = new Set(Object.getOwnPropertyNames(String.prototype).concat(Object.getOwnPropertyNames(Array.prototype), Object.getOwnPropertyNames(Function.prototype)));
// In these files the short name of some words is the name of something else too, in a function of its own.
const OTHER = new Set(['TeamTranscript.svelte r', 'WidgetTerminal.svelte a', 'AddAgent.svelte b', 'LeadStart.svelte b', 'WsComeIn.svelte p', 'WsLeaf.svelte a', 'WsPlan.svelte p', 'WsProjects.svelte w', 'agent.js w']);

const into = (root: any, path: string[]) => path.reduce((at, k) => at?.[k], root);
/** Is it missing? What stands behind a function or in a text nobody can say here. */
function missing(root: any, path: string[]) {
  let at = root;
  for (const k of path) {
    if (at === undefined || at === null) return true;
    if (typeof at !== 'object' || Array.isArray(at)) return false;
    if (!(k in at)) return !COMMON.has(k);
    at = at[k];
  }
  return at === undefined;
}

test('every word that a page names is there', async () => {
  const gone: string[] = [];
  let named = 0;
  for (const at of readdirSync(SRC, { recursive: true }) as string[]) {
    if (!/\.(svelte|js)$/.test(at) || at.startsWith('words')) continue;
    const text = readFileSync(join(SRC, at), 'utf8'), file = at.split('/').at(-1)!, names: Record<string, any> = {};
    for (const [, what, from] of text.matchAll(/import \{([^}]+)\} from '([^']*words\/[^']+)'/g)) {
      const words = await import(pathToFileURL(join(SRC, dirname(at), from)).href);
      for (const one of what.split(',')) {
        const [is, as = is] = one.trim().split(/\s+as\s+/);
        if (words[is] && typeof words[is] === 'object') names[as] = words[is];
      }
    }
    for (let more = Object.keys(names).length > 0; more;) {
      more = false;
      for (const [, name, root, path] of text.matchAll(/(?:const |, |let )(\w+) = (\w+)((?:\.[a-zA-Z]\w*)+)(?=[,;]|\s*$)/gm)) {
        const is = names[root] && !names[name] && into(names[root], path.slice(1).split('.'));
        if (is && typeof is === 'object') { names[name] = is; more = true; }
      }
    }
    for (const [name, root] of Object.entries(names)) {
      if (OTHER.has(`${file} ${name}`)) continue;
      for (const m of text.matchAll(new RegExp(`(?<![\\w.$'"\`/-])${name}\\.([a-zA-Z]\\w*(?:\\.[a-zA-Z]\\w*)*)`, 'g'))) {
        named++;
        if (missing(root, m[1].split('.'))) gone.push(`${at}:${text.slice(0, m.index).split('\n').length} ${name}.${m[1]}`);
      }
    }
  }
  expect(named, 'they are found').toBeGreaterThan(3000);
  expect(gone).toEqual([]);
});
