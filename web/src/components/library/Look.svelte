<!--
  Look: one version of what an agent made, large: a page or a picture in the frame that runs nothing (lib/preview.js), a table with its rows, a text.
  What cannot be shown says so, with how its text begins. With several files one chooses which.

    id   the artifact
    v    one of its versions
-->
<script>
  import Pick from '../../parts/Pick.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import WsPreview from '../ws/WsPreview.svelte';
  import { canLook, fetched, fileAt, isTable, lying, rowsOf } from '../../lib/artifacts.svelte.js';
  import { looksLike } from '../../lib/preview.js';
  import { w } from '../../words/index.js';
  let { id, v } = $props();
  const t = w.artifacts, MOST = 10 << 20;

  // Read once: the artifact is asked again whenever something is new, and the page would be loaded again.
  const n = $derived(v.n), names = $derived(JSON.stringify(v.files || [])), files = $derived(lying(JSON.parse(names))), shown = $derived(files.filter((f) => canLook(f.path)));
  let chosen = $state('');
  const file = $derived(shown.find((f) => f.id === chosen) ?? shown[0]);
  const drawn = $derived(!!file && file.size <= MOST && !!looksLike(file.path));

  let has = $state.raw(null), trouble = $state(''), turn = 0;
  async function read(f) {
    const mine = ++turn;
    has = null; trouble = '';
    try {
      const content = await (await fetched(fileAt(id, n, f.id))).text();
      if (mine === turn) has = isTable(f.path) ? rowsOf(content) : { text: content };
    } catch (e) { if (mine === turn) trouble = e.message; }
  }
  $effect(() => { if (file && !drawn && file.size <= MOST) read(file); });
</script>

<div class="version" data-testid="artifact-look">
  {#if shown.length > 1}<div><Pick label={t.file} value={file.id} onchange={(k) => (chosen = k)}>{#each shown as f (f.id)}<option value={f.id}>{f.path}</option>{/each}</Pick></div>{/if}
  {#if !file || file.size > MOST}
    <div class="none">
      <p>{file ? t.tooBig : t.noLook}</p>
      {#if v.look?.words}<h3>{t.begins}</h3><p class="begins">{v.look.words}</p>{/if}
    </div>
  {:else if drawn}
    <div class={looksLike(file.path)}>{#key n}<WsPreview address={(k) => fileAt(id, n, k)} {file} lying={files} />{/key}</div>
  {:else if trouble}<Trouble title={t.oneFailed} why={trouble} onagain={() => read(file)} />
  {:else if !has}<Waiting what={file.path} rows={5} />
  {:else if has.rows}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="frame wide" role="region" aria-label={file.path} tabindex="0">
      <table><thead><tr>{#each has.rows[0] || [] as c, i (i)}<th scope="col">{c}</th>{/each}</tr></thead><tbody>{#each has.rows.slice(1) as row, y (y)}<tr>{#each row as c, i (i)}<td>{c}</td>{/each}</tr>{/each}</tbody></table>
    </div>
    {#if has.more}<p class="runs">{t.rowsCut(has.rows.length)}</p>{/if}
  {:else}<pre class="frame text">{has.text}</pre>{/if}
</div>

<style>
  .version { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s2); align-content: start; }
  .frame { box-sizing: border-box; max-width: 100%; border: 1px solid var(--line); border-radius: var(--round); background: var(--ground); overflow: hidden; }
  .page :global(iframe) { height: min(70vh, 46rem); border-radius: var(--round); }
  .picture :global(iframe) { height: min(60vh, 36rem); min-height: 0; border-radius: var(--round); }
  .words { box-sizing: border-box; padding: var(--s4); border: 1px solid var(--line); border-radius: var(--round); }
  .wide { max-height: 70vh; overflow: auto; }
  .text { margin: 0; padding: var(--s4); max-height: 70vh; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; unicode-bidi: plaintext; }
  table { border-collapse: collapse; min-width: 100%; }
  th, td { padding: var(--s2) var(--s3); border-top: 1px solid var(--line); text-align: start; vertical-align: top; max-width: 24rem; overflow-wrap: break-word; }
  th { position: sticky; top: 0; border-top: 0; background: var(--tint); font-weight: var(--w-strong); }
  .runs { color: var(--soft); font-size: var(--small); }
  .none { display: grid; gap: var(--s3); padding: var(--s4); border-radius: var(--round); background: var(--tint); }
  .begins { color: var(--soft); white-space: pre-line; overflow-wrap: anywhere; unicode-bidi: plaintext; }
</style>
