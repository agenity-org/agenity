<!--
  WsClosed: Agenity itself does not let this person in (docs/adr/0029). It says why, and what helps. The page goes on
  asking, so it opens by itself as soon as they may come in.

  Props:
    why   the words of the daemon
    out   somebody has taken them out; else nobody has said yet whose Agenity this is
-->
<script>
  import Door from '../../frame/Door.svelte';
  import Button from '../../parts/Button.svelte';
  import { w } from '../../words/index.js';

  let { why = '', out = false } = $props();
</script>

<Door title={out ? w.people.out : w.people.nobodysYet} data-testid="closed">
  <p class="why" role="alert">{why}</p>
  <p>{w.people.opensByItself}</p>
  <Button onclick={() => location.reload()}>{w.frame.loadAgain}</Button>
</Door>

<style>
  p.why { color: var(--ink); }
</style>
