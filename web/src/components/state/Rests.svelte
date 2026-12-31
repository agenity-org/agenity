<!--
  Rests: which agents cannot go on now, why and until when, and the one thing that the person can do about it (docs/adr/0048).
  Those with one reason stand in one sentence. It is the same on Home, in State and in the conversation, and Team has it at
  each agent. It is not there while everybody can go on.

    rests    each with `who`, `team` and why: `rest` of Home, or restOf an agent
    called   (name, project): what the person calls an agent
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { restsTogether, whyTheyRest } from '../../lib/agentHalt.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { wayOn } from '../../lib/rests.svelte.js';

  let { rests, called = (name) => calledOf(name) } = $props();
  let now = $state(Date.now()); // "tomorrow" becomes "today"
  $effect(() => { const clock = setInterval(() => (now = Date.now()), 20_000); return () => clearInterval(clock); });
</script>

{#each restsTogether(rests) as all (all.map((r) => r.who).join())}
  {@const on = wayOn(all)}
  <div class="rests" data-testid="rests">
    <p>{whyTheyRest(all, called, now)}</p>
    {#if on}<Button href={on.href} onclick={on.does} data-leads>{on.says}</Button>{/if}
  </div>
{/each}

<style>
  .rests { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); }
  .rests + :global(.rests) { margin-top: var(--s3); }
  p { flex: 1 1 17rem; min-width: 0; max-width: 60ch; margin: 0; overflow-wrap: anywhere; }
</style>
