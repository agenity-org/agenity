<!--
  Speed: how fast the work goes and what it takes: velocity, tokens for one point, how long a ticket of each kind takes until its proof, and whose
  subscription has worked. For one project, or for all of them beside each other.

    got    the numbers, from the daemon
    p      those of the one project, null for all
-->
<script>
  import Bars from '../state/Bars.svelte';
  import Panel from './Panel.svelte';
  import Velocity from './Velocity.svelte';
  import { projectName } from '../../lib/project.svelte.js';
  import { w as words } from '../../words/index.js';
  let { got, p = null } = $props();
  const w = words.home.numbers;
  const fast = $derived(got.projects.filter((x) => x.velocity?.last?.length).map((x) => ({ id: x.name, name: projectName(x.name), value: x.velocity.mean * (24 / Math.max(1, x.velocity.hours)), says: w.pace(x.velocity), more: [w.trend[x.velocity.trend], x.unit === 'tickets' ? w.countsTickets : ''].filter(Boolean).join(', ') })));
  const cost = $derived(got.projects.filter((x) => x.price?.one).map((x) => ({ id: x.name, name: projectName(x.name), value: x.price.one, says: w.priceOf(x.price.one) })));
  const took = $derived((got.took ?? []).map((t) => ({ id: t.kind, name: w.kinds[t.kind] ?? t.kind, value: t.half, says: t.half ? w.tookOf(t.half) : w.few, more: w.inTickets(t.tickets) })));
  const gave = $derived([
    ...(got.on ?? []).map((s) => ({ id: s.id, name: s.name ? w.whoseBy(s.name, s.whose) : w.whoseGone, value: s.tokens, says: w.whoseOf(s.tokens) })),
    ...(got.on_nobody_knows ? [{ id: '', name: w.whoseOld, value: got.on_nobody_knows, says: w.whoseOf(got.on_nobody_knows) }] : []),
  ]);
</script>

<div class="panels" data-testid="speed">
  {#if p}<Velocity {p} />
  {:else}<Panel title={w.velocity} data-testid="velocity">{#if fast.length}<Bars label={w.velocity} bars={fast} /><p>{w.velocitySays}</p>{:else}<p>{w.velocityNone}</p>{/if}</Panel>{/if}

  <Panel title={w.price} state={got.price?.one ? w.priceOf(got.price.one) : ''} data-testid="price">
    {#if !p && cost.length > 1}<Bars label={w.price} bars={cost} />{/if}
    <p>{got.price?.one ? w.priceSays(got.price) : w.priceNone}</p>
  </Panel>

  <Panel title={w.took} data-testid="took">
    {#if took.some((t) => t.value)}<Bars label={w.took} bars={took} /><p>{w.tookSays}</p>{:else}<p>{w.tookNone}</p>{/if}
  </Panel>

  <Panel title={w.whose} data-testid="whose">
    {#if gave.length}<Bars label={w.whose} bars={gave} />{:else}<p>{w.whoseNone}</p>{/if}
  </Panel>
</div>

<style>
  .panels { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 28rem), 1fr)); gap: var(--s4); }
</style>
