<!--
  WsPreview: how a file looks that an agent made. A web page and a picture stand in a frame that can do
  nothing (lib/preview.js says why); Markdown is drawn like a message of an agent, never as HTML.

  Props:
    agent   its name
    file    one of the list of its files: { id, path }
    lying   that list: a web page gets its styles and pictures from there
    address where a file of the list is, by its ID. Of the agent when it is left out
    bare    only how it looks, without a word around it: for a small picture
-->
<script>
  import { untrack } from 'svelte';
  import Words from '../chat/Words.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { isCut, lineBack } from '../../lib/line.svelte.js';
  import { w } from '../../words/index.js';
  import { looksLike, pageInFrame, pictureInFrame } from '../../lib/preview.js';

  let { agent = '', file, lying = [], address = (id) => `/api/v1/sessions/${encodeURIComponent(agent)}/files?file=${encodeURIComponent(id)}`, bare = false } = $props();

  const MOST = 10 << 20; // bytes of one file
  const MOST_ALL = 30 << 20, MOST_FILES = 60; // of what one page gets with it
  const t = w.changes;

  let words = $state(''), frame = $state(''), trouble = $state(''), ready = $state(false);

  async function take(id, call) {
    const r = await fetch(address(id), { signal: call.signal });
    if (r.ok && !(Number(r.headers.get('content-length')) > MOST)) return r.blob();
    const said = r.ok ? null : (await r.json().catch(() => null))?.error;
    if (r.ok) r.body?.cancel();
    throw new Error(r.ok || r.status === 413 ? t.tooBig : r.status === 404 ? t.fileGone : r.status === 410 ? t.startFiles : t.cannot(said || t.code(r.status)));
  }

  // What a page names beside itself, each file once. One that is not there or too big is left out.
  function around(call) {
    const had = new Map();
    let bytes = 0;
    return (path) => {
      const id = lying.find((f) => f.path === path)?.id;
      if (!id || !had.has(path) && had.size >= MOST_FILES) return null;
      if (!had.has(path)) had.set(path, bytes > MOST_ALL ? null : take(id, call).then((blob) => { bytes += blob.size; return blob; }).catch(() => null));
      return had.get(path);
    };
  }

  async function load(call) {
    try {
      const blob = await take(file.id, call), kind = looksLike(file.path);
      if (blob.size > MOST) throw new Error(t.tooBig);
      const shown = kind === 'words' ? await blob.text() : kind === 'page' ? await pageInFrame(await blob.text(), file.path, around(call)) : await pictureInFrame(blob, file.path);
      if (call.signal.aborted) return;
      if (kind === 'words') words = shown; else frame = shown;
      ready = true;
      trouble = '';
    } catch (e) {
      if (e instanceof TypeError && await isCut()) { await lineBack(); if (!call.signal.aborted) load(call); return; }
      if (!call.signal.aborted) trouble = e instanceof TypeError ? t.noLine : e.message;
    }
  }
  // Again when the list was made again: then file is another object.
  $effect(() => {
    void file; void agent;
    const call = new AbortController();
    untrack(() => load(call));
    return () => call.abort();
  });
</script>

{#if bare && (trouble || !ready)}<!-- the small picture stays empty -->
{:else if trouble}<p role="alert">{trouble}</p>
{:else if !ready}<Waiting what={t.what} rows={4} />
{:else if looksLike(file.path) === 'words'}
  <div class="text"><Words text={words} /></div>
{:else}
  {#if looksLike(file.path) === 'page' && !bare}<p>{t.nothingRuns}</p>{/if}
  <iframe class:bare title={t.looks(file.path)} sandbox="" referrerpolicy="no-referrer" srcdoc={frame}></iframe>
{/if}

<style>
  p { margin-bottom: var(--s2); color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  .text { padding: var(--s1) 0; }
  /* As in a browser that has no other wish: black on white, also where Agenity is dark. */
  iframe { flex: 1 1 24rem; display: block; box-sizing: border-box; width: 100%; min-height: 24rem; border: 1px solid var(--line); background: #fff; color-scheme: light; }
  iframe.bare { height: 100%; min-height: 0; border: 0; border-radius: 0; }
</style>
