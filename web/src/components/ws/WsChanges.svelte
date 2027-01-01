<!--
  WsChanges: what an agent changed in its folder since the last commit, which commits are not
  sent yet, and what is different in one file, line by line. Below stand all files that lie
  there, also those that are committed: a person can read them and download one, or all in a
  zip. It is for a person who does not know git, so a commit is a saved version here, and to push is
  to send. It only shows: the agent does both. An agent that nobody gave a repository has a folder
  of its own without versions (list.own): there it shows what lies in it.

  It asks when it is opened, when another agent is chosen or the agent starts or stops, and
  with the button. The names and the lines are written by an agent: they are shown as text,
  never as HTML. How a web page, a picture or Markdown looks shows WsPreview, which can do nothing here.

  It fills the pane in which it stands. With `plain` it is rows of a page that scrolls itself: as high as what is in it, a long list with its first
  rows, and a file in the place of the list.
-->
<script>
  import { onDestroy, tick, untrack } from 'svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { isCut, onBack } from '../../lib/line.svelte.js';
  import { looksLike } from '../../lib/preview.js';
  import { want, wanted } from '../../lib/work.svelte.js';
  import { w } from '../../words/index.js';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Switch from '../../parts/Switch.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import WsPreview from './WsPreview.svelte';

  let {
    agent = '',      // the name
    running = true,
    sessions = [],   // all agents
    onpick = () => {}, // the person wants to see the changes of this one
    plain = false,   // rows of a page, and no pane
  } = $props();

  const API = '/api/v1', t = w.changes, FIRST = 20; // so many rows of a long list stand on a page at once

  let list = $state.raw(null);
  let trouble = $state('');       // why there is no list
  let looking = $state(false);
  let at = $state('');            // when the list was made

  let chosen = $state.raw(null);  // one of list.files, or with whole: true one of list.lying
  let difference = $state.raw(null);
  let noDifference = $state('');  // why there is none
  let asLines = $state(false);    // the lines of a file that has a preview
  let missing = $state.raw(null); // what a link leads to, and it does not lie here

  let loading = $state(false);    // a download is on its way
  let noDownload = $state('');    // why there was none

  let unfolds = $state(null);     // the person opened or closed the list of all files

  let every = $state(false);      // the person wants all rows of the list of all files
  const shown = $derived(plain && !every ? list?.lying?.slice(0, FIRST) : list?.lying);

  let root = $state(null);
  let back = $state(null);
  let listCall, fileCall, download; // the calls that still count

  // ask answers with { answer } or { trouble }, or with nothing when nobody waits any more. Without a line it is { cut }:
  // that is said above the page, what was known stays, and it asks again when the line is back.
  async function ask(file, call) {
    try {
      const r = await fetch(`${API}/sessions/${encodeURIComponent(agent)}/changes${file ? `?file=${encodeURIComponent(file.id)}${file.whole ? '&whole=1' : ''}` : ''}`, { signal: call.signal });
      const answer = await r.json().catch(() => null);
      if (call.signal.aborted) return;
      if (r.ok && answer) return { answer };
      if (r.status === 410) return { trouble: t.start };
      if (r.status === 404) return { trouble: file ? t.fileGone : t.agentGone };
      if (r.status === 504) return { trouble: t.tooLong };
      return { trouble: t.notShown(answer?.error) };
    } catch {
      const cut = await isCut();
      if (!call.signal.aborted) return cut ? { cut } : { trouble: t.noLine };
    }
  }

  async function refresh() {
    if (!agent) return;
    listCall?.abort();
    const call = (listCall = new AbortController());
    looking = true;
    const got = await ask(null, call);
    if (!got) return;
    looking = false;
    if (got.cut) return;
    trouble = got.trouble || '';
    list = got.answer || null;
    at = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
    if (toWanted()) return;
    const still = chosen && (chosen.whole ? list?.lying : list?.files)?.find((f) => f.id === chosen.id);
    if (still) show(chosen.whole ? { ...still, whole: true } : still); else leave();
  }

  // A link in a message leads to a file of this agent, or to its folder.
  function toWanted() {
    const work = wanted()?.files ? wanted() : missing;
    if (!list || work?.agent !== agent) return false;
    if (work !== missing) { want(null); if (!work.files.length) chosen = null; } // the folder, and no file of it
    const file = work.files.map((path) => list.lying?.find((f) => f.path === path)).find(Boolean);
    missing = file || !work.files.length ? null : work;
    if (file) open({ ...file, whole: true });
    return !!file;
  }

  async function show(file) {
    fileCall?.abort();
    const call = (fileCall = new AbortController());
    if (chosen?.id !== file.id || !chosen.whole !== !file.whole) {
      difference = null;
      noDifference = noDownload = '';
      asLines = !file.whole && file.is === 'changed'; // there the question is what is different
    }
    chosen = file;
    const got = await ask(file, call);
    if (!got || got.cut) return;
    difference = got.answer || null;
    noDifference = got.trouble || '';
  }

  function leave() {
    fileCall?.abort();
    chosen = difference = null;
    noDifference = noDownload = '';
  }

  // save gets one file, or all in a zip, and hands it to the browser to keep. The page asks
  // for it itself: a link would not carry the person's token.
  async function save(file) {
    const call = (download = new AbortController());
    loading = true;
    noDownload = '';
    try {
      const r = await fetch(`${API}/sessions/${encodeURIComponent(agent)}/files${file ? `?file=${encodeURIComponent(file.id)}` : ''}`, { signal: call.signal });
      if (!r.ok) {
        const answer = await r.json().catch(() => null);
        noDownload = r.status === 404 && file ? t.fileGone : r.status === 410 ? t.startDownload : t.notDownloaded(answer?.error || t.code(r.status));
        return;
      }
      const a = document.createElement('a');
      a.href = URL.createObjectURL(await r.blob());
      a.download = file ? file.path.split('/').at(-1) : `${agent}.zip`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
    } catch {
      if (!call.signal.aborted) noDownload = t.brokeOff;
    } finally {
      if (download === call) loading = false;
    }
  }

  // In a narrow pane the file stands in the place of the list. Who works with the keyboard
  // goes on from there, and later from the file in the list.
  async function open(file) {
    missing = null;
    show(file);
    await tick();
    if (back?.offsetParent) back.focus();
  }
  async function showAll() {
    every = true;
    await tick();
    root?.querySelectorAll('.fold .file')[FIRST]?.focus(); // the button is gone: who works with the keyboard goes on with the next row
  }
  async function close() {
    const id = chosen?.id;
    every ||= !!chosen?.whole && !shown?.some((f) => f.id === id); // a link led to it
    leave();
    await tick();
    root?.querySelector(`[data-file="${id}"]`)?.focus();
  }

  // The list of the agents comes anew every few seconds and mostly says the same: only what has changed in it begins here anew, or a file would close while one reads it.
  const whose = $derived(agent), runs = $derived(running);
  $effect(() => {
    void whose; void runs;
    untrack(() => {
      leave();
      missing = unfolds = null;
      every = false;
      download?.abort();
      loading = false;
      list = null; trouble = ''; at = '';
      refresh();
    });
  });
  $effect(() => { if (wanted()?.agent === agent && untrack(() => !looking)) untrack(refresh); });
  $effect(() => onBack(refresh));
  onDestroy(() => { listCall?.abort(); fileCall?.abort(); download?.abort(); });

  let files = $derived((list?.files?.length || 0) + (list?.more_files || 0));
  let lying = $derived((list?.lying?.length || 0) + (list?.more_lying || 0));

  let filesLine = $derived.by(() => {
    if (list?.own) return t.lies(lying);
    if (list?.no_commit) return files ? t.firstNew : t.firstNone;
    return t.changed(files);
  });

  let commitsLine = $derived.by(() => {
    if (!list || list.own || list.no_commit) return '';
    if (!list.remote) return t.noPlace;
    if (list.not_counted) return t.notCounted;
    if (!list.unsent) return t.allSent;
    return list.not_noted ? t.notNoted(list.unsent, list.branch) : t.notSent(list.unsent);
  });

  let filesHint = $derived(list?.own ? t.own(agent, lying) : files ? t.askSave(list.remote) : '');
  let commitsHint = $derived(list && !list.remote && lying ? t.saveThem : !files && list?.unsent && !list.not_noted ? t.askSend : '');

  let who = $derived(list?.agents?.length > 1 ? t.who(list.agents, list.own) : '');

  // The others of this project whose folder is another one: what they made can lie only there.
  let elsewhere = $derived.by(() => {
    const mine = sessions.find((s) => s.name === agent);
    return !mine?.repo_url || !list?.agents ? [] : sessions.filter((s) => s.team === mine.team && s.repo_url === mine.repo_url && !s.exited && s.live !== false && !list.agents.includes(s.name)).map((s) => s.name);
  });
  function lookAt(name) {
    if (missing) want({ ...missing, agent: name });
    onpick(name);
  }

  // What there is to look at in the chosen file. A link leads elsewhere, and what is gone has nothing.
  let looks = $derived(chosen && chosen.is !== 'gone' && difference && !difference.link ? looksLike(chosen.path) : '');
  let hasLines = $derived(!(looks === 'picture' && difference?.binary));

  // What is to say about the chosen file, beside its lines.
  let notes = $derived.by(() => {
    const d = difference;
    if (!d) return [];
    const said = [];
    if (d.link) said.push(t.link);
    if (d.rights) said.push(t.rights);
    if (d.binary) said.push(t.binary);
    if (d.empty) said.push(t.empty);
    if (d.cut) said.push(t.cut);
    if (chosen?.whole) return said;
    if (!said.length && !d.parts?.length) said.push(t.asBefore);
    return said;
  });

  const when = (seconds) => new Date(seconds * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
</script>

{#snippet row(f, whole)}
  <button type="button" class="file" data-file={f.id} aria-current={chosen?.id === f.id && !chosen.whole === !whole ? 'true' : undefined} onclick={() => open(whole ? { ...f, whole } : f)}>
    {#if !whole}<span class="is {f.is}">{t.is[f.is] ?? f.is}</span>{/if}<span class="path">{f.path}</span>
  </button>
{/snippet}

<div class="changes" class:plain class:with-file={chosen} bind:this={root}>
  {#if !agent}<div class="says"><Empty title={sessions.length ? t.choose : t.noAgent} /></div>
  {:else}
    <div class="bar">
      {#if chosen}<span class="back"><Button sign="back" bind:element={back} onclick={close}>{t.allFiles}</Button></span>{/if}
      <span class="as-of" role="status">{looking ? w.parts.loading(t.what) : at && t.asOf(at)}</span>
      {#if lying}<Button onclick={() => save()} busy={loading && !chosen} disabled={loading && !!chosen}>{loading && !chosen ? t.packing : t.downloadAll}</Button>{/if}
      <Button sign="reload" label={t.refresh} onclick={refresh} />
    </div>
    {#if noDownload}<p class="bad" role="alert">{noDownload}</p>{/if}
    {#if missing && !trouble}<p class="bad" role="alert">{t.missing(missing.name, calledOf(agent), elsewhere.length)}</p>{/if}

    {#if trouble}<div class="says" role="alert"><Empty title={trouble} /></div>
    {:else if list && !list.repository && !list.own}<div class="says"><Empty title={t.noVersions} /></div>
    {:else if list}
      <div class="both">
        <div class="list">
          <section aria-label={list.own ? t.files : t.changedFiles}>
            <h3>{filesLine}</h3>
            {#if filesHint}<p>{filesHint}</p>{/if}
            {#if who}<p>{who}</p>{/if}
            {#if elsewhere.length}<p>{t.elsewhere} {#each elsewhere as name, i (name)}{i ? ', ' : ''}<Button quiet onclick={() => lookAt(name)}>{calledOf(name)}</Button>{/each}</p>{/if}
            {#if files}
              <ul>
                {#each list.files as f (f.id)}
                  <li>{#if f.folder}<div class="file"><span class="is new">{t.is.new}</span><span class="path">{f.path}<small>{t.folder}</small></span></div>{:else}{@render row(f, false)}{/if}</li>
                {/each}
              </ul>
              {#if list.more_files}<p>{t.moreFiles(list.more_files)}</p>{/if}
            {/if}
          </section>
          {#if commitsLine}
            <section aria-label={t.unsent}>
              <h3>{commitsLine}</h3>
              {#if commitsHint}<p>{commitsHint}</p>{/if}
              {#if list.commits?.length}
                <ul>{#each list.commits as c (c.id)}<li class="commit"><span class="path">{c.subject || t.noTitle}</span><small>{when(c.at)}</small></li>{/each}</ul>
                {#if list.unsent > list.commits.length}<p>{t.older}</p>{/if}
              {/if}
            </section>
          {/if}
          {#if lying}
            <!-- What an agent has committed is in no list above, and a person still looks for it. -->
            <Fold title={t.allHere(lying)} open={unfolds ?? (!files || !!list.own)} onopen={(open) => (unfolds = open)}>
              <ul>{#each shown as f (f.id)}<li>{@render row(f, true)}</li>{/each}</ul>
              {#if shown.length < list.lying.length}<Button quiet onclick={showAll}>{t.showAll(list.lying.length)}</Button>{/if}
              {#if list.more_lying}<p>{t.moreHere(list.more_lying)}</p>{/if}
            </Fold>
          {/if}
        </div>

        {#if chosen}
          <section class="one" class:whole={chosen.whole} class:seen={looks && !(asLines && hasLines)} aria-label={chosen.whole ? t.whatStands : t.whatChanged}>
            <h3>{#if !chosen.whole}<span class="is {chosen.is}">{t.is[chosen.is] ?? chosen.is}</span>{/if}<span class="path">{chosen.path}</span></h3>
            {#if looks && hasLines || chosen.is !== 'gone' && difference && !difference.link}
              <div class="does">
                {#if looks && hasLines}<Switch label={t.ways} value={asLines ? 'lines' : 'looks'} onchange={(as) => (asLines = as === 'lines')} options={[{ id: 'looks', label: t.preview }, { id: 'lines', label: chosen.whole || chosen.is === 'new' ? t.lines : t.difference }]} />{/if}
                {#if chosen.is !== 'gone' && difference && !difference.link}<Button onclick={() => save(chosen)} busy={loading}>{t.download}</Button>{/if}
              </div>
            {/if}
            {#if noDifference}<p role="alert">{noDifference}</p>
            {:else if !difference}<Waiting what={t.what} rows={4} />
            {:else if looks && !(asLines && hasLines)}
              {#key chosen.id}<WsPreview {agent} file={chosen} lying={list.lying} />{/key}
            {:else}
              {#each notes as note (note)}<p>{note}</p>{/each}
              {#each difference.parts || [] as part, i (i)}
                <div class="part">
                  <div class="from">{t.line(part.from)}</div>
                  {#each part.lines as line, i (i)}
                    <div class="line" class:plus={line[0] === '+'} class:minus={line[0] === '-'}>{#if !chosen.whole}<span class="sign">{line[0]}</span>{/if}<span class="text">{line.slice(1)}</span></div>
                  {/each}
                </div>
              {/each}
            {/if}
          </section>
        {:else if files && !list.own}<p class="one nothing">{t.chooseChanged}</p>
        {:else if lying}<p class="one nothing">{t.chooseFile}</p>{/if}
      </div>
    {/if}
  {/if}
</div>

<style>
  .changes { container-type: inline-size; height: 100%; display: flex; flex-direction: column; min-height: 0; }
  .says { padding: var(--s4); }
  .bar { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s2); padding: var(--s2) var(--s4); border-bottom: 1px solid var(--line); }
  .as-of { flex: 1; min-width: 0; }
  .as-of, small, section p, .list :global(.fold p) { color: var(--soft); font-size: var(--small); }
  .back { display: none; }
  .bad { padding: var(--s2) var(--s4); border-bottom: 1px solid var(--line); color: var(--red); font-weight: var(--w-strong); overflow-wrap: anywhere; }

  .both { flex: 1; min-height: 0; display: flex; }
  .list { flex: 1 1 0; min-width: 0; overflow-y: auto; padding: var(--s4); }
  .one { flex: 1.9 1 0; min-width: 0; overflow-y: auto; padding: var(--s4); border-inline-start: 1px solid var(--line); }
  .nothing { color: var(--soft); text-align: center; padding-top: var(--s6); }
  section + section, .list > :global(.fold) { margin-top: var(--s5); }
  h3 { margin-bottom: var(--s1); overflow-wrap: anywhere; }
  section p { margin-bottom: var(--s2); overflow-wrap: anywhere; }
  ul { list-style: none; margin: var(--s2) 0; }
  small { display: block; }

  .file { display: flex; align-items: baseline; gap: var(--s3); width: 100%; min-height: var(--size-tap); padding: 10px var(--s2); border: 0; border-bottom: 1px solid var(--line); background: none; text-align: start; }
  button.file { cursor: pointer; }
  @media (hover: hover) { button.file:hover { background: var(--tint); } }
  button.file[aria-current] { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  .path { min-width: 0; overflow-wrap: anywhere; white-space: pre-wrap; }
  .is { flex: 0 0 4.4rem; font-size: var(--small); font-weight: var(--w-strong); }
  .is.new { color: var(--sea); }
  .is.gone { color: var(--soft); }
  .commit { padding: var(--s1) var(--s3); border-inline-start: 4px solid var(--line); margin-bottom: var(--s2); }

  .one h3 { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s3); align-items: baseline; }
  .one .is { flex-basis: auto; }
  .one h3 .path { flex: 1 1 8rem; }
  .one.seen { display: flex; flex-direction: column; }
  .does { flex: 0 0 auto; display: flex; flex-wrap: wrap; gap: var(--s2); margin: var(--s2) 0 var(--s3); }
  .does > :global(.switch) { flex: 0 1 18rem; }
  .part { margin-bottom: var(--s3); border: 1px solid var(--line); }
  .from { padding: 2px var(--s3); border-bottom: 1px solid var(--line); background: var(--tint); color: var(--soft); font-size: var(--tiny); }
  .line { display: flex; padding-inline-end: var(--s2); font-family: var(--code); font-size: var(--small); line-height: 1.5; }
  .whole .line { padding-inline-start: var(--s3); }
  .line.plus { background: var(--sea-wash); }
  .line.minus { background: var(--red-wash); }
  .whole .line.plus { background: none; }
  .sign { flex: 0 0 1.5rem; text-align: center; user-select: none; font-weight: var(--w-strong); color: var(--soft); }
  .plus .sign { color: var(--sea); }
  .minus .sign { color: var(--red); }
  .text { flex: 1; min-width: 0; min-height: 1.5em; white-space: pre-wrap; overflow-wrap: anywhere; tab-size: 4; }

  /* A phone, or a narrow pane: the list or the file, not both. */
  @container (max-width: 640px) {
    .one { border-inline-start: 0; }
    .nothing { display: none; }
    .with-file .back { display: inline-flex; }
    .with-file .list { display: none; }
  }

  /* Rows of a page: the same, at each width, and nothing here scrolls but the page. */
  .plain { height: auto; }
  .plain .both { display: block; }
  .plain .list, .plain .one { overflow: visible; padding: 0; border: 0; }
  .plain .bar { padding: 0 0 var(--s2); border: 0; }
  .plain .bad, .plain .says { padding-inline: 0; }
  .plain .nothing, .plain.with-file .list { display: none; }
  .plain.with-file .back { display: inline-flex; }
  .plain .one.seen > :global(iframe) { flex-basis: 70vh; }
</style>
