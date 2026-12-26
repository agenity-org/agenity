<!--
  WsChanges: what an agent changed in its folder since the last commit, which commits are not
  sent yet, and what is different in one file, line by line. It is for a person who does not
  know git. It only shows: the agent commits and pushes.

  It asks when it is opened, when another agent is chosen or the agent starts or stops, and
  with the button. The names and the lines are written by an agent: they are shown as text,
  never as HTML.
-->
<script>
  import { onDestroy, tick, untrack } from 'svelte';

  let {
    agent = '',      // the name
    running = true,
    anyone = true,   // there is an agent at all
  } = $props();

  const API = '/api/v1';

  let list = $state.raw(null);
  let trouble = $state('');       // why there is no list
  let looking = $state(false);
  let at = $state('');            // when the list was made

  let chosen = $state.raw(null);  // one of list.files
  let difference = $state.raw(null);
  let noDifference = $state('');  // why there is none

  let root = $state(null);
  let back = $state(null);
  let listCall, fileCall;         // the calls that still count

  const count = (n, one, many) => (n === 1 ? `1 ${one}` : `${n} ${many}`);

  // ask answers with { answer } or { trouble }, or with nothing when nobody waits any more.
  async function ask(file, call) {
    try {
      const r = await fetch(`${API}/sessions/${encodeURIComponent(agent)}/changes${file ? `?file=${encodeURIComponent(file)}` : ''}`, { signal: call.signal });
      const answer = await r.json().catch(() => null);
      if (call.signal.aborted) return;
      if (r.ok && answer) return { answer };
      if (r.status === 410) return { trouble: 'Start the agent to see its changes.' };
      if (r.status === 404) return { trouble: file ? 'This file is not there any more. Refresh the list.' : 'This agent is not there any more.' };
      if (r.status === 504) return { trouble: 'Git took too long and was stopped. Try again.' };
      return { trouble: answer?.error ? `The changes cannot be shown: ${answer.error}` : 'The changes cannot be shown. Try again.' };
    } catch {
      if (!call.signal.aborted) return { trouble: 'Agenity does not answer. Try again.' };
    }
  }

  async function refresh() {
    if (!agent) return;
    listCall?.abort();
    const call = (listCall = new AbortController());
    looking = true;
    const got = await ask('', call);
    if (!got) return;
    looking = false;
    trouble = got.trouble || '';
    list = got.answer || null;
    at = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
    const still = chosen && list?.files?.find((f) => f.id === chosen.id);
    if (still) show(still); else leave();
  }

  async function show(file) {
    fileCall?.abort();
    const call = (fileCall = new AbortController());
    if (chosen?.id !== file.id) { difference = null; noDifference = ''; }
    chosen = file;
    const got = await ask(file.id, call);
    if (!got) return;
    difference = got.answer || null;
    noDifference = got.trouble || '';
  }

  function leave() {
    fileCall?.abort();
    chosen = difference = null;
    noDifference = '';
  }

  // In a narrow pane the file stands in the place of the list. Who works with the keyboard
  // goes on from there, and later from the file in the list.
  async function open(file) {
    show(file);
    await tick();
    if (back?.offsetParent) back.focus();
  }
  async function close() {
    const id = chosen?.id;
    leave();
    await tick();
    root?.querySelector(`[data-file="${id}"]`)?.focus();
  }

  $effect(() => {
    void agent; void running;
    untrack(() => {
      leave();
      list = null; trouble = ''; at = '';
      refresh();
    });
  });
  onDestroy(() => { listCall?.abort(); fileCall?.abort(); });

  let files = $derived((list?.files?.length || 0) + (list?.more_files || 0));

  let filesLine = $derived.by(() => {
    if (list?.no_commit) return files ? 'There is no commit yet. Everything here is new.' : 'There is no commit yet, and nothing to commit.';
    return files ? `${count(files, 'file', 'files')} changed since the last commit.` : 'Nothing changed since the last commit.';
  });

  let commitsLine = $derived.by(() => {
    if (!list || list.no_commit) return '';
    if (!list.remote) return 'The commits are only here. This folder has no place to send them to.';
    if (list.not_counted) return 'Git could not say which commits are not sent yet.';
    if (!list.unsent) return 'Every commit is sent.';
    const n = list.unsent > 1000 ? 'More than 1000 commits' : count(list.unsent, 'commit', 'commits');
    if (list.not_noted) return `${n} may not be sent yet. This folder keeps no note of what was sent${list.branch ? ` for “${list.branch}”` : ''}. Ask the agent whether it pushed.`;
    return `${n} ${list.unsent === 1 ? 'is' : 'are'} not sent yet.`;
  });

  let filesHint = $derived(files ? `Ask the agent to commit${list.remote ? ' and push' : ''}, so that nothing is lost.` : '');
  let commitsHint = $derived(!files && list?.unsent && !list.not_noted ? 'Ask the agent to push, so that nothing is lost. If you connected the account after the agent had started, restart the agent first.' : '');

  let who = $derived.by(() => {
    const names = list?.agents || [];
    return names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names.at(-1)} work in this folder. The list shows what they all changed.` : '';
  });

  // What is to say about the chosen file, beside its lines.
  let notes = $derived.by(() => {
    const d = difference;
    if (!d) return [];
    const said = [];
    if (d.link) said.push('This is a link. The lines say where it leads.');
    if (d.rights) said.push('Whether this file can be run as a program has changed.');
    if (d.binary) said.push('This file is not text, or it is too big to show here.');
    if (d.empty) said.push('This file is empty.');
    if (d.cut) said.push('Only a part is shown. The rest is too long for this page.');
    if (!said.length && !d.parts?.length) said.push('This file is as in the last commit now. Refresh the list.');
    return said;
  });

  const when = (seconds) => new Date(seconds * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
</script>

<div class="changes" class:with-file={chosen} bind:this={root}>
  {#if !agent}
    <p class="hollow">{anyone ? 'Choose an agent above to see its changes.' : 'No agent yet. Start one to see its changes here.'}</p>
  {:else}
    <div class="bar">
      {#if chosen}<button class="btn back" bind:this={back} onclick={close}>‹ All files</button>{/if}
      <span class="as-of" role="status">{looking ? 'Looking…' : at && `As of ${at}`}</span>
      <button class="btn" onclick={refresh}>Refresh</button>
    </div>

    {#if trouble}
      <p class="hollow" role="alert">{trouble}</p>
    {:else if list && !list.repository}
      <p class="hollow">This agent works in a folder without a repository, so there is no list of its changes.</p>
    {:else if list}
      <div class="both">
        <div class="list">
          <section aria-label="Changed files">
            <h3>{filesLine}</h3>
            {#if filesHint}<p>{filesHint}</p>{/if}
            {#if who}<p>{who}</p>{/if}
            {#if files}
              <ul>
                {#each list.files as f (f.id)}
                  <li>
                    {#if f.folder}
                      <div class="file"><span class="is new">new</span><span class="path">{f.path}<small>a folder with a repository of its own</small></span></div>
                    {:else}
                      <button class="file" data-file={f.id} aria-current={chosen?.id === f.id ? 'true' : undefined} onclick={() => open(f)}>
                        <span class="is {f.is}">{f.is}</span><span class="path">{f.path}</span>
                      </button>
                    {/if}
                  </li>
                {/each}
              </ul>
              {#if list.more_files}<p>And {count(list.more_files, 'more file', 'more files')} that this list leaves out.</p>{/if}
            {/if}
          </section>
          {#if commitsLine}
            <section aria-label="Commits that are not sent">
              <h3>{commitsLine}</h3>
              {#if commitsHint}<p>{commitsHint}</p>{/if}
              {#if list.commits?.length}
                <ul>
                  {#each list.commits as c (c.id)}
                    <li class="commit"><span class="path">{c.subject || 'without a title'}</span><small>{when(c.at)}</small></li>
                  {/each}
                </ul>
                {#if list.unsent > list.commits.length}<p>And older ones that this list leaves out.</p>{/if}
              {/if}
            </section>
          {/if}
        </div>

        {#if chosen}
          <section class="one" aria-label="What changed in the file">
            <h3><span class="is {chosen.is}">{chosen.is}</span><span class="path">{chosen.path}</span></h3>
            {#if noDifference}
              <p role="alert">{noDifference}</p>
            {:else if !difference}
              <p>Looking…</p>
            {:else}
              {#each notes as note}<p>{note}</p>{/each}
              {#each difference.parts || [] as part}
                <div class="part">
                  <div class="from">Line {part.from}</div>
                  {#each part.lines as line}
                    <div class="line" class:plus={line[0] === '+'} class:minus={line[0] === '-'}><span class="sign">{line[0]}</span><span class="text">{line.slice(1)}</span></div>
                  {/each}
                </div>
              {/each}
            {/if}
          </section>
        {:else if files}
          <p class="one nothing">Choose a file to see what changed in it.</p>
        {/if}
      </div>
    {/if}
  {/if}
</div>

<style>
  .changes { container-type: inline-size; height: 100%; display: flex; flex-direction: column; min-height: 0; color: var(--calm-fg); font-size: 0.84rem; }
  .hollow { color: var(--calm-fg-muted); padding: 1.4rem; margin: 0.7rem; text-align: center; background: var(--calm-surface-2); border: 1px dashed var(--calm-border); border-radius: 6px; overflow-wrap: anywhere; }

  .bar { flex: 0 0 auto; display: flex; align-items: center; gap: 0.6rem; padding: 0.45rem 0.6rem; border-bottom: 1px solid var(--calm-border); }
  .as-of { flex: 1; min-width: 0; color: var(--calm-fg-muted); font-size: 0.74rem; }
  .btn { background: var(--calm-chip); border: 1px solid var(--calm-border-strong); color: var(--calm-fg); border-radius: 6px; padding: 0.35rem 0.75rem; min-height: 32px; font: inherit; font-size: 0.78rem; cursor: pointer; }
  .btn:hover { background: var(--calm-chip-hover); }
  .back { display: none; }

  .both { flex: 1; min-height: 0; display: flex; }
  .list { flex: 1 1 0; min-width: 0; overflow-y: auto; padding: 0.7rem 0.8rem 1.2rem; }
  .one { flex: 1.9 1 0; min-width: 0; overflow-y: auto; margin: 0; padding: 0.7rem 0.8rem 1.2rem; border-left: 1px solid var(--calm-border); }
  .nothing { color: var(--calm-fg-muted); text-align: center; padding-top: 2rem; }
  section + section { margin-top: 1.4rem; }
  h3 { margin: 0 0 0.35rem; font-size: 0.88rem; font-weight: 600; line-height: 1.4; overflow-wrap: anywhere; }
  section p { margin: 0 0 0.5rem; color: var(--calm-fg-muted); line-height: 1.45; overflow-wrap: anywhere; }
  ul { list-style: none; margin: 0.5rem 0; padding: 0; }
  small { display: block; color: var(--calm-fg-muted); font-size: 0.72rem; }

  .file { display: flex; align-items: baseline; gap: 0.55rem; width: 100%; padding: 0.4rem 0.45rem; background: transparent; border: 0; border-radius: 6px; color: inherit; font: inherit; text-align: left; }
  button.file { cursor: pointer; }
  button.file:hover { background: var(--calm-chip-hover); }
  button.file[aria-current] { background: color-mix(in srgb, var(--calm-accent) 16%, transparent); }
  .path { min-width: 0; overflow-wrap: anywhere; white-space: pre-wrap; }
  .is { flex: 0 0 4.2rem; font-size: 0.72rem; font-weight: 600; color: var(--calm-warn-text); }
  .is.new { color: var(--calm-ok-text); }
  .is.gone { color: var(--calm-danger-text); }
  .commit { padding: 0.35rem 0.45rem; border-left: 2px solid var(--calm-border-strong); margin-bottom: 0.35rem; }

  .one h3 { display: flex; gap: 0.55rem; align-items: baseline; }
  .one .is { flex-basis: auto; }
  .part { border: 1px solid var(--calm-border); border-radius: 6px; overflow: hidden; margin-bottom: 0.7rem; background: var(--calm-surface); }
  .from { padding: 0.2rem 0.6rem; font-size: 0.7rem; color: var(--calm-fg-muted); background: var(--calm-surface-2); border-bottom: 1px solid var(--calm-border); }
  .line { display: flex; font-family: ui-monospace, monospace; font-size: 0.76rem; line-height: 1.5; padding: 0 0.5rem 0 0; }
  .line.plus { background: color-mix(in srgb, var(--calm-ok) 14%, transparent); }
  .line.minus { background: color-mix(in srgb, var(--calm-danger) 14%, transparent); }
  .sign { flex: 0 0 1.5rem; text-align: center; user-select: none; font-weight: 700; color: var(--calm-fg-muted); }
  .plus .sign { color: var(--calm-ok-text); }
  .minus .sign { color: var(--calm-danger-text); }
  .text { flex: 1; min-width: 0; min-height: 1.5em; white-space: pre-wrap; overflow-wrap: anywhere; tab-size: 4; }

  /* A phone, or a narrow pane: the list or the file, not both. */
  @container (max-width: 640px) {
    .one { border-left: 0; }
    .nothing { display: none; }
    .with-file .back { display: inline-block; }
    .with-file .list { display: none; }
    .btn { min-height: 40px; }
    button.file { padding: 0.65rem 0.45rem; }
  }

  button:focus-visible { outline: 2px solid var(--calm-accent); outline-offset: 1px; }
</style>
