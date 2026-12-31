<!--
  AsOf: what stands here was known when somebody was here before, and there is no newer answer yet. It says from when it is. That there is
  no line is said once, above the page (WsTopLine). It is silent about what is only a little older than that, and about what the next answer replaces
  within a second.

    at    when the answer came that stands here, in milliseconds
    of    what stands here: its address. Another one begins anew
-->
<script>
  import { line } from '../lib/line.svelte.js';
  import { thenWas } from '../lib/home.svelte.js';
  import { w } from '../words/index.js';
  let { at = 0, of = '' } = $props();

  const LITTLE = 150_000;
  let opened = $state(Date.now()), late = $state(false);
  $effect.pre(() => {
    of;
    opened = Date.now(); late = false;
    const timer = setTimeout(() => (late = true), 1000);
    return () => clearTimeout(timer);
  });
  const old = $derived(at > 0 && at < opened && at < (line.cut ? line.at : opened) - LITTLE);
</script>

{#if old && (line.cut || late)}<p class="as-of" role="status" data-testid="as-of">{w.parts.asOf(thenWas(at))}{line.cut ? '' : ` ${w.parts.newComes}`}</p>{/if}

<style>
  .as-of { margin-bottom: var(--s3); font-size: var(--small); color: var(--soft); }
</style>
