<!--
  Fell: the one line about the scores that Home has, and only when one of them fell: which, why, and what is being done (docs/adr/0047). The daemon
  decides whether it is there (internal/ledger/scores.go, fell). It is of now: Home does not show it at an earlier moment.

    team   the project
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { courseOf } from '../../lib/courses.svelte.js';
  import { open, plain, to } from '../../lib/here.svelte.js';
  import { w as words } from '../../words/index.js';

  let { team } = $props();
  const w = words.scores;
  const scores = $derived(courseOf(team)?.course?.scores), f = $derived(scores?.fell);
  const part = $derived(f && scores.now.find((a) => a.axis === f.axis)?.parts.find((p) => p.part === f.part));
</script>

{#if f}
  {@const href = to('score', f.axis)}
  <p class="fell" data-testid="home-fell"><b>{w.fell(f, w.axis[f.axis])}</b> {w.done(part)} <Button quiet {href} onclick={(e) => { if (!plain(e)) return; e.preventDefault(); open(href); }}>{w.see}</Button></p>
{/if}

<style>
  .fell { max-width: 64ch; margin: 0 0 var(--s4); }
</style>
