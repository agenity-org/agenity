<!--
  Code: where the code of a project lies (docs/adr/0068): the folders with the number of files in each, one level at a time. The folder is in the
  address. A file leads to what belongs to it.

    team     the project
    folder   the one that is open, '' for all of it
-->
<script>
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Tile from '../../parts/Tile.svelte';
  import Tiles from '../../parts/Tiles.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { about } from '../../lib/library.js';
  import { cameAt, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { say, w } from '../../words/index.js';
  let { team, folder = '' } = $props();
  const t = w.artifacts.code, path = $derived(about(team, 'code', { in: folder }));

  let has = $state.raw(null), trouble = $state(null), turn = 0;
  async function read() {
    const mine = ++turn;
    try { const answer = await ask(path); if (mine === turn) { has = answer; trouble = null; } } catch (e) { if (mine === turn) trouble = e; }
  }
  $effect(() => { has = known(path)?.value ?? null; trouble = null; read(); });
  $effect(() => onBack(read));
  const at = (one) => to('library', 'code', one);
  // The folders above it, each a step back.
  const above = $derived(folder.split('/').slice(0, -1).join('/'));
  const below = (one) => (folder ? one.slice(folder.length + 1) : one);
</script>

<div class="code" data-testid="library-code">
  {#if !has && trouble?.status === 404 && folder}<Empty title={t.gone}>{folder}{#snippet action()}<Button href={at('')}>{t.whole}</Button>{/snippet}</Empty>
  {:else if !has && trouble?.status === 404}<Empty title={w.library.noRepository}>{w.library.noRepositoryWhy}</Empty>
  {:else if !has && trouble}<Trouble title={t.failed} why={trouble.message} onagain={read} />
  {:else if !has}<Waiting what={t.looking} rows={5} />
  {:else if !has.total}<Empty title={t.none}>{t.noneWhy}</Empty>
  {:else}
    <AsOf of={path} at={cameAt(path)} />
    <div class="head">
      <h2>{folder ? `${folder}: ` : ''}{t.head(has.total, has.parts.length, say(has.total))}</h2>
      <p class="soft">{t.why}</p>
      {#if folder}<p class="row">{#if above}<Button sign="back" href={at(above)}>{above}</Button>{/if}<Button quiet={!!above} sign={above ? '' : 'back'} href={at('')}>{t.whole}</Button></p>{/if}
    </div>
    {#if has.parts.length}<Tiles label={folder || t.whole}>{#each has.parts as p (p.folder)}<Tile title={below(p.folder)} more={t.files(p.files, say(p.files))} href={at(p.folder)} />{/each}</Tiles>{/if}
    {#if has.files.length}
      <section>
        <h3>{t.here}</h3>
        <p class="soft">{t.belongs}</p>
        <Rows label={t.here}>{#each has.files as f (f.id)}<Row title={below(f.title)} href={to('map', '', f.id)} />{/each}</Rows>
        {#if has.more}<p class="soft">{t.more(say(has.more))}</p>{/if}
      </section>
    {/if}
  {/if}
</div>

<style>
  .code { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  .head { display: grid; gap: var(--s1); overflow-wrap: anywhere; }
  .row { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s2); }
  .soft { color: var(--soft); }
</style>
