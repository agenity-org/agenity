<!--
  Later: a part of the page that is a file of its own (pieces.svelte.js). `is` says which; all else goes to it.
-->
<script>
  import Trouble from '../parts/Trouble.svelte';
  import Waiting from '../parts/Waiting.svelte';
  import { w } from '../words/index.js';
  import { fetchPiece, piece } from './pieces.svelte.js';

  let { is, asks = $bindable(false), ...rest } = $props(); // asks: Agenity is not set up; Begin says it, and Watch where it holds Begin
  const Piece = $derived(piece(is));
  let failed = $state(false);
  const load = () => fetchPiece(is).then(() => { failed = false; }, () => { failed = true; });
  $effect(() => { if (!Piece) load(); });
</script>

{#if Piece}{#if is === 'begin' || is === 'watch'}<Piece {...rest} bind:asks />{:else}<Piece {...rest} />{/if}
{:else if failed}<div class="pad"><Trouble title={w.frame.notLoaded} why={w.frame.notLoadedWhy} onagain={async () => location.reload()} /></div>
{:else}<div class="pad"><Waiting what={w.frame.the.place} rows={4} /></div>{/if}

<style>
  .pad { padding: var(--s5) var(--size-side); }
</style>
