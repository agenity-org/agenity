<!--
  Tries: which commands of agents a box runs now, away from the agents, and which wait for one (docs/adr/0052): "Runs go test ./... for 4 minutes".
  It is nothing where nobody tries anything.

    tries   as lib/crew.svelte.js has them
    whose   true where more than one agent can stand there: each line begins with its name
-->
<script>
  import { calledOf } from '../lib/chats.svelte.js';
  import { w } from '../words/index.js';

  let { tries = [], whose = false } = $props();
  const t = w.checks;
  const seconds = (iso) => Math.max(0, (Date.now() - new Date(iso)) / 1000);
  const runs = $derived(tries.filter((x) => x.state === 'runs' && !x.waits)), waits = $derived(tries.filter((x) => x.state === 'waits' || x.waits));
  const lines = $derived([
    ...runs.map((x) => ({ who: x.agent, says: t.tries(x.command, seconds(x.since), x.step), all: x.command })),
    ...(waits.length ? [{ who: whose && waits.every((x) => x.agent === waits[0].agent) ? waits[0].agent : '', says: t.triesWait(waits.map((x) => x.command), waits[0].waits), all: waits.map((x) => x.command).join('\n') }] : []),
  ]);
</script>

{#if lines.length}
  <ul data-testid="tries">
    {#each lines as l, i (i)}<li title={l.all}>{#if whose && l.who}<b>{calledOf(l.who)}</b>:{' '}{/if}{l.says}</li>{/each}
  </ul>
{/if}

<style>
  ul { list-style: none; margin: 0; padding: 0; color: var(--soft); font-size: var(--small); line-height: 1.35; }
  li { overflow-wrap: anywhere; }
</style>
