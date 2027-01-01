<!--
  Velocity: what the last sprints of a project brought, or its last days where sprints are off, and what the plan needs of them.

    p    the numbers of the project, from the daemon
-->
<script>
  import Columns from './Columns.svelte';
  import Panel from './Panel.svelte';
  import { w as words } from '../../words/index.js';
  let { p } = $props();
  const w = words.home.numbers, v = $derived(p.velocity), there = $derived(!!v?.last?.length);
  const rows = $derived(there ? v.last.map((n, i) => ({ id: i, name: w.velocityOf(v, i), short: w.velocityOf(v, i), values: [n] })) : []);
  const first = $derived(p.once?.last?.[0]), since = $derived(there && first && p.once.since && Date.parse(p.once.since) > Date.parse(first.from) ? Date.parse(p.once.since) : 0);
  const slow = $derived(there && v.needs > v.mean * 1.1);
</script>

<Panel title={w.velocity} state={there ? w.pace(v) : ''} data-testid="velocity">
  {#if there}
    <Columns label={w.velocityLine(v)} of={v.days ? w.day : w.sprintNone} {rows} series={[['done', w.kindsOf.done]]} mean={v.last.length > 1 ? v.mean : 0} meant={w.mean} />
    <p>{w.goes[v.trend] ?? ''} {v.needs ? w.needs(v, p.unit) : ''}{#if slow}{' '}{w.needsMore}{/if}</p>
    {#if since}<p data-testid="velocity-since">{words.once.since(since)}</p>{/if}
  {:else}<p>{v?.days ? w.velocityNoneDays : w.velocityNone}</p>{/if}
</Panel>
