<!-- Over: something with several steps lies over the whole page: new work, one more agent. It brings its own way to close it, and Escape does it too. -->
<script>
  import { onDestroy, tick } from 'svelte';
  import { size } from '../lib/size.svelte.js';
  let { label, children } = $props();
  const before = document.activeElement; // the keyboard goes back there
  onDestroy(() => { tick().then(() => { if (before?.isConnected && before !== document.body) before.focus({ preventScroll: true }); }); });
  // With the keyboard of a phone the field one writes in comes back into sight.
  $effect(() => {
    if (size.fit || size.keyboard) tick().then(() => { const field = document.activeElement; if (field?.matches('.over :is(input, textarea)')) field.scrollIntoView({ block: 'center' }); });
  });
</script>

<div class="over" role="dialog" aria-label={label} aria-modal="true" style={size.fit}>{@render children()}</div>

<style>
  .over { position: fixed; inset: 0; z-index: 1200; display: flex; align-items: center; justify-content: center; padding: 2vh 2vw; background: rgb(0 0 0 / 0.55); container: wizard / size; }
  @media (max-width: 719px) { .over { padding: 0; } }
</style>
