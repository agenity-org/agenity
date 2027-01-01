<!--
  Scans: how far the pages that are pictures are read, and what it takes when they are not (docs/adr/0044, 8).

    scans     what the daemon says of them: of the whole project, or of one file
    file      it is one file
    onfetch   brings what it takes to read them, and answers when it is on its way
-->
<script>
  import Bar from '../../parts/Bar.svelte';
  import Button from '../../parts/Button.svelte';
  import { say, w } from '../../words/index.js';
  let { scans, file = false, onfetch = async () => {} } = $props();
  const t = w.library.scans;
  const read = $derived(scans.pages - scans.waiting);
  const mega = (bytes) => say(Math.round(bytes / 1e6));
  const why = $derived(!scans.here && !scans.size ? t.never : !scans.here ? t.needs(mega(scans.size)) : scans.tight ? t.tight : t.reads);
  let asks = $state(false), trouble = $state('');
  async function fetches() {
    asks = true; trouble = '';
    try { await onfetch(); } catch (e) { trouble = e.message; } finally { asks = false; }
  }
</script>

<div class="scans" data-testid="library-scans">
  <Bar label={file ? t.ofFile : t.ofProject} part={read / scans.pages} says={t.says(say(read), say(scans.pages))} more={scans.fetches ? '' : why} />
  {#if scans.fetches}
    <Bar label={t.fetches} part={(scans.came || 0) / scans.size} says={t.megabytes(mega(scans.came || 0), mega(scans.size))} more={t.goesOn} />
  {:else if !scans.here && scans.size}
    <Button busy={asks} onclick={fetches}>{scans.said ? w.parts.tryAgain : t.fetch(mega(scans.size))}</Button>
  {/if}
  {#if !scans.fetches && (trouble || scans.said)}<p role="alert">{trouble || scans.said}</p>{/if}
</div>

<style>
  .scans { margin-bottom: var(--s3); }
  p { margin-top: var(--s2); color: var(--red); font-weight: var(--w-strong); overflow-wrap: anywhere; }
</style>
