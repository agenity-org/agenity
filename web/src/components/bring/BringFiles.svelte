<!--
  BringFiles: what the person gives about a project that runs already: files, a folder, an archive, and what the programs of a terminal
  keep on this computer. Nothing leaves the page before they press the button.

  Props:
    here          [{ program, files }] found on this computer
    onread(files, here)   it goes to the daemon; an error stands under the button
    level         of its heading
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { MOST_MB, ofDrop, ofField, sift } from '../../lib/bring.js';
  import { w } from '../../words/index.js';
  import '../setup/setup.css';

  let { here = [], onread, level = 2 } = $props();
  const b = w.bring;

  let files = $state.raw([]), stays = $state.raw([]), ticked = $state([]);
  let over = $state(false), none = $state(false), busy = $state(false), error = $state('');
  let field = $state(), folder = $state();
  const large = $derived(files.reduce((sum, f) => sum + f.file.size, 0) > MOST_MB * 2 ** 20);
  const SHOWN = 12;
  let all = $state(false);

  function add(found) {
    const now = sift(found);
    files = [...files.filter((f) => !now.files.some((n) => n.name === f.name)), ...now.files];
    stays = [...new Set([...stays, ...now.stays])];
    none = !found.length;
    error = '';
  }
  async function drops(e) {
    e.preventDefault();
    over = false;
    try { add(await ofDrop(e.dataTransfer)); } catch (e) { error = e?.message || String(e); }
  }
  const change = (f, how) => { files = files.map((one) => (one === f ? { ...one, ...how } : one)); };
  async function read() {
    busy = true; error = '';
    try { await onread(files, ticked); } catch (e) { error = e?.message || String(e); } finally { busy = false; }
  }
  const isRules = (f) => /(^|\/)(CLAUDE|AGENTS|GEMINI)\.md$/i.test(f.name);
</script>

<section class="setup" aria-labelledby="bring-give">
  <svelte:element this={`h${level}`} class="give" id="bring-give">{b.give}</svelte:element>
  <p>{b.giveWhy}</p>

  <div class="drop" class:over role="group" aria-labelledby="bring-give" data-testid="bring-drop"
    ondragover={(e) => { e.preventDefault(); e.dataTransfer.dropEffect = 'copy'; over = true; }} ondragleave={() => (over = false)} ondrop={drops}>
    <b class="wide">{b.drop}</b>
    <span class="buttons">
      <Button onclick={() => field.click()} disabled={busy}>{b.files}</Button>
      <Button onclick={() => folder.click()} disabled={busy}>{b.folder}</Button>
    </span>
    <input bind:this={field} type="file" multiple hidden aria-label={b.files} data-testid="bring-files" onchange={(e) => { add(ofField(e.currentTarget.files)); e.currentTarget.value = ''; }} />
    <input bind:this={folder} type="file" webkitdirectory hidden aria-label={b.folder} data-testid="bring-folder" onchange={(e) => { add(ofField(e.currentTarget.files)); e.currentTarget.value = ''; }} />
  </div>
  {#if none}<p role="status">{b.empty}</p>{/if}

  {#if here.length}
    <fieldset>
      <legend>{b.here}</legend>
      <p>{b.hereWhy}</p>
      {#each here as h (h.program)}
        <label class="tick"><input type="checkbox" value={h.program} bind:group={ticked} disabled={busy} /> <span><b>{b.of(h.program, h.files.length)}</b><small>{h.files.slice(0, 6).join(', ')}{h.files.length > 6 ? ' …' : ''}</small></span></label>
      {/each}
    </fieldset>
  {/if}

  {#if files.length}
    <p class="many" role="status">{b.chosen(files.length)}</p>
    <ul class="files">
      {#each all ? files : files.slice(0, SHOWN) as f (f.name)}
        <li>
          <span class="name">{f.name}</span>
          <Button quiet sign="close" label={b.remove(f.name)} onclick={() => { files = files.filter((one) => one !== f); }} disabled={busy} />
          {#if isRules(f)}<label class="tick"><input type="checkbox" checked={f.everywhere} onchange={(e) => change(f, { everywhere: e.currentTarget.checked })} disabled={busy} /> {b.everywhere}</label>{/if}
        </li>
      {/each}
    </ul>
    {#if !all && files.length > SHOWN}<Button quiet onclick={() => (all = true)}>{b.more(files.length - SHOWN)}</Button>{/if}
  {/if}
  {#if stays.length}<p class="stays" role="status">{b.staysHere(stays.length)} <span class="name">{stays.join(', ')}</span></p>{/if}
  <p>{b.secrets}</p>

  <details>
    <summary>{b.where}</summary>
    <p>{b.whereWhy}</p>
    <dl>{#each b.whereRows as [name, ...at] (name)}<div><dt>{name}</dt><dd>{#each at as one (one)}<code>{one}</code> {/each}</dd></div>{/each}</dl>
  </details>

  {#if large}<p class="bad" role="alert">{b.tooLarge(MOST_MB)}</p>{/if}
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  <div class="go"><Button full onclick={read} {busy} disabled={large || !(files.length || ticked.length)}>{busy ? b.sending : b.read}</Button></div>
</section>

<style>
  .drop { display: grid; justify-items: center; gap: var(--s3); margin: var(--s3) 0; padding: var(--s5) var(--s4); border: var(--size-stroke) dashed var(--edge); background: var(--tint); text-align: center; }
  .over { border: var(--size-stroke) solid var(--ink); background: var(--ground); }
  .drop .buttons { justify-content: center; }
  fieldset { min-width: 0; margin: var(--s4) 0; padding: 0; border: 0; }
  .give { font-size: 1.0625rem; }
  legend, .setup .many { padding: 0; color: var(--ink); font-size: 1rem; font-weight: var(--w-strong); }
  .setup .many { margin: var(--s4) 0 var(--s1); }
  small { display: block; color: var(--soft); overflow-wrap: anywhere; }
  .files li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); min-height: var(--size-tap); border-top: 1px solid var(--line); }
  .files .tick { flex: 1 0 100%; color: var(--soft); }
  .name { min-width: 0; flex: 1; overflow-wrap: anywhere; unicode-bidi: plaintext; }
  .stays { margin-top: var(--s3); }
  .stays .name { color: var(--ink); }
  details { margin: var(--s3) 0; }
  summary { min-height: var(--size-tap); display: flex; align-items: center; cursor: pointer; font-weight: var(--w-strong); }
  summary::before { content: '+'; width: 1.25rem; }
  details[open] summary::before { content: '–'; }
  dl > div { display: flex; flex-wrap: wrap; gap: 0 var(--s3); padding: var(--s1) 0; }
  dt { flex: 0 0 7rem; }
  dd { margin: 0; min-width: 0; }
  code { margin-inline-end: var(--s3); overflow-wrap: anywhere; direction: ltr; unicode-bidi: isolate; }
  .go { margin-top: var(--s4); }
  /* A phone has no files to drop. */
  @media (pointer: coarse) { .wide { display: none; } }
  @media (max-width: 759px) { .go > :global(.button) { width: 100%; } }
</style>
