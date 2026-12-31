// node looks.mjs <the module marked>: reads a JSON list of texts, and says for each what in it does something by itself
// when it is read as the page reads it (web/src/components/chat/Words.svelte), "" for nothing.
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const { marked } = await import(pathToFileURL(process.argv[2]));
const as = { gfm: true, breaks: true };

function* all(it) {
  if (Array.isArray(it)) for (const one of it) yield* all(one);
  else if (it && typeof it === 'object') {
    if (it.type) yield it;
    for (const key of ['tokens', 'items', 'header', 'rows']) yield* all(it[key]);
  }
}

const signs = { lt: '<', gt: '>', quot: '"', amp: '&', '#39': "'" };

function found(text) {
  for (const t of all(marked.lexer(text, as))) {
    if (t.type === 'image') return `a picture: ${t.raw}`;
    if (t.type === 'html' || t.type === 'def') return `${t.type}: ${t.raw}`;
    if (t.type === 'link' && ![t.text, `mailto:${t.text}`, `http://${t.text}`].includes(t.href)) return `a link to ${t.href} that says ${t.text}`;
    if (t.type === 'code' && /^(mermaid|geojson|topojson|stl|math)\b/.test((t.lang || '').trim())) return `a drawing: ${t.lang}`;
  }
  // What a server looks for in the text that is shown: a name that is called.
  const html = marked.parse(text, as).replace(/<[^>]*>/g, '\n').replace(/&(lt|gt|quot|amp|#39);/g, (_, name) => signs[name]);
  const name = /(^|[^A-Za-z0-9])@[A-Za-z0-9][\w-]*/.exec(html);
  if (name) return `it calls ${name[0]}`;
  // And in the text as it was written: a command, whatever the server leaves out before.
  const command = /^[^\p{L}\p{N}\n]*\/[A-Za-z]\w*/mu.exec(text.replace(/[\0\r]/g, ''));
  return command ? `a command: ${command[0]}` : '';
}

console.log(JSON.stringify(JSON.parse(readFileSync(0, 'utf8')).map(found)));
