<!--
  Speed: how fast the work goes and what it takes: how much was done in one go, who checks it, velocity, how long a ticket of each kind takes until its proof, tokens for one
  point, and whose subscription has worked. For one project, with the tickets that were done again, or for all projects beside each other.

    got    the numbers, from the daemon
    p      those of the one project, null for all
-->
<script>
  import Bars from '../state/Bars.svelte';
  import Looks from './Looks.svelte';
  import Once from './Once.svelte';
  import Panel from './Panel.svelte';
  import Repeats from './Repeats.svelte';
  import Velocity from './Velocity.svelte';
  import { partsOf } from '../../lib/once.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { w as words } from '../../words/index.js';
  let { got, p = null } = $props();
  const w = words.home.numbers, o = words.once;
  const goes = $derived(got.projects.map((x) => ({ x, is: partsOf(x.once) })).filter(({ is }) => is).map(({ x, is }) => ({ id: x.name, name: projectName(x.name), value: 100 - is.again, says: String(100 - is.again), more: x.once.tickets < x.once.few ? o.of(x.once.tickets) : '' })));
  const fast = $derived(got.projects.filter((x) => x.velocity?.last?.length).map((x) => ({ id: x.name, name: projectName(x.name), value: x.velocity.mean * (24 / Math.max(1, x.velocity.hours)), says: w.pace(x.velocity), more: [w.trend[x.velocity.trend], x.unit === 'tickets' ? w.countsTickets : ''].filter(Boolean).join(', ') })));
  const cost = $derived(got.projects.filter((x) => x.price?.one).map((x) => ({ id: x.name, name: projectName(x.name), value: x.price.one, says: w.priceOf(x.price.one) })));
  const took = $derived((got.took ?? []).map((t) => ({ id: t.kind, name: w.kinds[t.kind] ?? t.kind, value: t.half, says: t.half ? w.tookOf(t.half) : w.few, more: w.inTickets(t.tickets) })));
  const gave = $derived([
    ...(got.on ?? []).map((s) => ({ id: s.id, name: s.name ? w.whoseBy(s.name, s.whose) : w.whoseGone, value: s.tokens, says: w.whoseOf(s.tokens) })),
    ...(got.on_nobody_knows ? [{ id: '', name: w.whoseOld, value: got.on_nobody_knows, says: w.whoseOf(got.on_nobody_knows) }] : []),
  ]);
</script>

<div class="speed" data-testid="speed">
{#if !p || p.once || got.looks}<div class="first">
  {#if p?.once}<Once {p} />
  {:else if !p}<Panel title={o.title} state={partsOf(got.once) ? o.state(partsOf(got.once)) : ''} data-testid="once">{#if goes.length}<Bars label={o.title} bars={goes} line={100} /><p>{o.each}</p>{:else}<p>{o.none}</p>{/if}</Panel>{/if}
  {#if got.looks}<Looks looks={got.looks} />{/if}
</div>{/if}

<div class="rest" class:one={p}>
  {#if p}<Velocity {p} />
  {:else}<Panel title={w.velocity} data-testid="velocity">{#if fast.length}<Bars label={w.velocity} bars={fast} /><p>{w.velocitySays}</p>{:else}<p>{w.velocityNone}</p>{/if}</Panel>{/if}

  <Panel title={w.took} data-testid="took">
    {#if took.some((t) => t.value)}<Bars label={w.took} bars={took} /><p>{w.tookSays}</p>{:else}<p>{w.tookNone}</p>{/if}
  </Panel>

  <div class="two">
    <Panel title={w.price} state={got.price?.one ? w.priceOf(got.price.one) : ''} data-testid="price">
      {#if !p && cost.length > 1}<Bars label={w.price} bars={cost} />{/if}
      <p>{got.price?.one ? w.priceSays(got.price) : w.priceNone}</p>
    </Panel>

    <Panel title={w.whose} data-testid="whose">
      {#if gave.length}<Bars label={w.whose} bars={gave} />{:else}<p>{w.whoseNone}</p>{/if}
    </Panel>
  </div>
</div>
</div>
{#if p?.once}<Repeats {p} />{/if}

<style>
  .speed, .first, .rest, .two { display: flex; gap: var(--s4); min-width: 0; }
  .speed { flex-direction: column; }
  .first, .rest, .two { flex-wrap: wrap; }
  .first > :global(*) { flex: 5 1 min(100%, 20rem); }
  .first > :global([data-testid='once']) { flex: 7 1 min(100%, 26rem); }
  .rest > :global(*), .two > :global(*) { flex: 1 1 min(100%, 26rem); }
  /* What a point costs is one line for one project, so it shares its place with whose subscription has worked. */
  .one > :global(*), .one > .two > :global(*) { flex-basis: min(100%, 18rem); }
  .rest:not(.one) > .two { flex-basis: 100%; }
</style>
