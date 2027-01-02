<!--
  Scans: how far the pages that are pictures are read, and what it takes when they are not (docs/adr/0044, 8). Of the whole project it is a row among its
  sources (in Rows), and the row opens what it says; of one file it stands in the sheet of that file.

    scans     what the daemon says of them: of the whole project, or of one file
    file      it is one file
    onfetch   brings what it takes to read them, and answers when it is on its way
-->
<script>
  import Bar from '../../parts/Bar.svelte';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import { mega as megaOf, scansWait } from '../../lib/elsewhere.js';
  import { size } from '../../lib/size.svelte.js';
  import { say, w } from '../../words/index.js';
  let { scans, file = false, onfetch = async () => {} } = $props();
  const t = w.library.scans;
  const read = $derived(scans.pages - scans.waiting);
  const mega = (bytes) => megaOf(bytes, say);
  const why = $derived(scansWait(scans, { say }));
  const far = $derived(t.says(say(read), say(scans.pages))), comes = $derived(t.megabytes(mega(scans.came || 0), mega(scans.size))), needs = $derived(!scans.fetches && !scans.here && !!scans.size);
  let asks = $state(false), trouble = $state(''), all = $state(false);
  async function fetches() {
    asks = true; trouble = '';
    try { await onfetch(); } catch (e) { trouble = e.message; } finally { asks = false; }
  }
</script>

{#snippet gets()}<Button busy={asks} onclick={fetches}>{scans.said ? w.parts.tryAgain : t.fetch(mega(scans.size))}</Button>{/snippet}
{#snippet wrong()}{#if !scans.fetches && (trouble || scans.said)}<p role="alert">{trouble || scans.said}</p>{/if}{/snippet}

{#if file}
  <div class="scans" data-testid="library-scans">
    <Bar label={t.ofFile} part={read / scans.pages} says={far} more={scans.fetches ? '' : why} />
    {#if scans.fetches}<Bar label={t.fetches} part={(scans.came || 0) / scans.size} says={comes} more={t.goesOn} />
    {:else if needs}{@render gets()}{/if}
    {@render wrong()}
  </div>
{:else}
  {#snippet tail()}
    {#if scans.fetches}<Bar bare label={t.fetches} part={(scans.came || 0) / scans.size} says={comes} />
    {:else}{#if !needs || !size.tight}<Bar bare label={t.ofProject} part={read / scans.pages} says={far} />{/if}{#if needs && !size.tight}{@render gets()}{/if}{/if}
  {/snippet}
  <Row title={t.title} more={scans.fetches ? `${comes}. ${t.fetches}. ${t.goesOn}` : `${far}. ${why}`} clip={!all} onclick={() => (all = !all)} aria-expanded={all} {tail}>
    {#if needs && size.tight}{@render gets()}{/if}
    {@render wrong()}
  </Row>
{/if}

<style>
  .scans { margin-bottom: var(--s3); }
  p { margin-top: var(--s2); color: var(--red); font-weight: var(--w-strong); overflow-wrap: anywhere; }
</style>
