// How a file looks that an agent made: a web page, a picture or Markdown. Nobody has read it before,
// so it counts as hostile. A page and a picture stand in a frame (WsPreview) behind three walls:
//
// 1. The frame has sandbox="". No script runs in it. It has no origin, so it gets neither the storage
//    of this page nor an answer of the API. It sends no form and moves no other page.
// 2. The rule in front of the text (OWN) loads nothing from anywhere. What a page needs from its own
//    folder is put into the text here. This page asks for it; the frame itself never sends a request.
// 3. "frame-src about:" of the daemon (own_page.go): whoever clicks, the frame goes to no address.
//
// Two ways out no rule closes, tried in Chromium: for <link rel="preconnect"> a browser opens a
// connection, and a link that somebody clicks with Ctrl or the middle button opens its address in a
// new tab. So harmless() takes out what connects, and every address of a link, also one that an
// animation puts there later. Scripts would open two more: WebRTC sends to any address past every
// rule, and a loop without an end stops this page too. So they never run here.

import { w } from '../words/index.js';

const PICTURES = new Map(Object.entries({
  avif: 'image/avif', bmp: 'image/bmp', gif: 'image/gif', ico: 'image/x-icon', jpeg: 'image/jpeg', jpg: 'image/jpeg', png: 'image/png', svg: 'image/svg+xml', webp: 'image/webp',
}));
const ending = (path) => path.split('.').at(-1).toLowerCase();

/** What there is to look at in a file: "page", "picture", "words", or "" for nothing. */
export const looksLike = (path) => (PICTURES.has(ending(path)) ? 'picture' : /\.html?$/i.test(path) ? 'page' : /\.(md|markdown)$/i.test(path) ? 'words' : '');

const OWN = '<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">'
  + '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; img-src data:; font-src data:; media-src data:">';
const OUT = 'script, link, meta, base, iframe, frame, object, embed, template, animate, set';
// Such a document runs nothing and loads nothing: it has no window.
const parsed = (html) => new DOMParser().parseFromString(html, 'text/html');

/** A web page as it may stand in the frame. */
export function harmless(html) {
  // What is written out and read again can be something else than before. So it counts only when it
  // is read once more and there is nothing left to take out.
  for (let n = 0; n < 10; n++) {
    const doc = parsed(OWN + html);
    const out = [...doc.querySelectorAll(OUT)].slice(3); // the first three are OWN
    // A link moves the page to another place of the same page, and else it leads to an empty one.
    // What is no link can name only a part of the page, or have it with it (<use>, <image>).
    const links = [...doc.querySelectorAll('[*|href], [ping]')].filter((e) => (/^(a|area)$/.test(e.localName)
      ? e.hasAttribute('xlink:href') || e.hasAttribute('ping') || !/^about:(blank$|srcdoc#)/.test(e.getAttribute('href')) : !/^(#|data:)/.test(e.getAttribute('href') ?? e.getAttribute('xlink:href'))));
    if (!out.length && !links.length) return OWN + html;
    for (const e of out) e.remove();
    for (const e of links) {
      const to = (e.getAttribute('href') ?? e.getAttribute('xlink:href') ?? '').trim();
      for (const name of ['href', 'xlink:href', 'ping', 'target']) e.removeAttribute(name);
      if (!/^(a|area)$/.test(e.localName)) continue;
      e.setAttribute('href', to.startsWith('#') ? `about:srcdoc${to}` : 'about:blank');
      if (!to.startsWith('#')) e.setAttribute('target', '_blank'); // so the frame stays, and no window opens for it
    }
    for (const own of doc.querySelectorAll('meta')) own.remove();
    html = doc.documentElement.outerHTML;
  }
  throw new Error(w.changes.pageNotShown);
}

/** The path of what a file names beside itself, "" for something elsewhere. */
export function beside(path, to) {
  try {
    const at = new URL(to, `http://folder.invalid/${path.split('/').map(encodeURIComponent).join('/')}`);
    return at.host === 'folder.invalid' ? decodeURIComponent(at.pathname.slice(1)) : '';
  } catch { return ''; }
}

const asData = (blob, path) => new Promise((done, failed) => {
  const reader = new FileReader();
  reader.onload = () => done(reader.result);
  reader.onerror = () => failed(reader.error);
  reader.readAsDataURL(blob.slice(0, blob.size, PICTURES.get(ending(path))));
});

/** A picture as it may stand in the frame. */
export const pictureInFrame = async (blob, path) => `${OWN}<style>html,body{height:100%;margin:0}body{display:grid;place-items:center}img{max-width:100%;max-height:100%}</style><img src="${await asData(blob, path)}" alt="${w.changes.pictureNotShown}">`;

/** A web page with its styles and pictures as it may stand in the frame. take(path) gets a file of the folder, or nothing. */
export async function pageInFrame(html, path, take) {
  const doc = parsed(html);
  for (const e of doc.querySelectorAll('link[rel~="stylesheet" i][href], img[src]')) {
    const picture = e.localName === 'img', at = beside(path, e.getAttribute(picture ? 'src' : 'href'));
    const blob = at && (!picture || PICTURES.has(ending(at))) && await take(at);
    if (!blob) continue;
    if (picture) {
      e.setAttribute('src', await asData(blob, at));
      e.removeAttribute('srcset');
      if (e.parentNode.localName === 'picture') for (const other of e.parentNode.querySelectorAll('source')) other.remove();
      continue;
    }
    const style = doc.createElement('style');
    if (e.getAttribute('media')) style.setAttribute('media', e.getAttribute('media'));
    style.textContent = await blob.text();
    e.replaceWith(style);
  }
  return harmless(doc.documentElement.outerHTML);
}
