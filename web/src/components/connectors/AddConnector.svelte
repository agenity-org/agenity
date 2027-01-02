<!--
  AddConnector: all that there is to connect, by kind. One press opens the one, and there it is connected.

    all     the answer of the daemon
    kind    only this one, '' for all
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Icon from '../Icon.svelte';
  import { eachSigns, isConnected } from '../../lib/connectors.js';
  import { to } from '../../lib/here.svelte.js';
  import { w } from '../../words/index.js';
  import Sign from './Sign.svelte';
  let { all, kind = '' } = $props();
  const t = w.connectors, a = t.adding;
  const kinds = $derived(all.kinds.filter((one) => !kind || one === kind).map((id) => ({ id, name: t.kindOf(id), there: all.connectors.filter((c) => c.gives.some((g) => g.kind === id)) })).filter((one) => kind || one.there.length));
  const says = (c, id) => (!c.asks?.length && !eachSigns(c) ? t.noAccount : isConnected(c, id) && c.accounts.length ? t.connectedTo(c.accounts.length) : t.withAccount);
</script>

{#snippet tile(href, name, about, mark, own = false)}
  <a class="tile" class:own {href}>{@render mark()}<b>{name}</b><small>{about}</small></a>
{/snippet}

{#if kind}<div class="back"><Button quiet sign="back" href={to('connectors', 'add')}>{a.back}</Button></div>{/if}
{#each kinds as one (one.id)}
  <section aria-labelledby="add-{one.id}">
    <h3 id="add-{one.id}">{one.name}</h3>
    {#if !one.there.length}<p>{a.none}</p>{/if}
    <div class="tiles">
      {#each one.there as c (c.id)}{#snippet mark()}<Sign {c} size={42} />{/snippet}{@render tile(to('connectors', c.id), c.name, says(c, one.id), mark)}{/each}
      {#if one.id === 'models'}{#snippet plug()}<Icon name="plug" size={26} />{/snippet}{@render tile(to('me', 'subscriptions'), a.address, a.addressWhy, plug)}{/if}
      {#if kind}{@render mine()}{/if}
    </div>
  </section>
{/each}
{#if !kind}<div class="tiles last">{@render mine()}</div>{/if}

{#snippet mine()}{#if all.may_change}{#snippet plus()}<Icon name="plus" size={26} />{/snippet}{@render tile(to('connectors', 'own'), a.own, a.ownWhy, plus, true)}{/if}{/snippet}

<style>
  .back { margin-block: calc(-1 * var(--s2)) var(--s2); }
  section { margin-bottom: var(--s5); }
  h3 { margin-bottom: var(--s2); font-size: 1rem; }
  p { margin-bottom: var(--s2); color: var(--soft); }
  .tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(7.5rem, 1fr)); gap: var(--s2); }
  .tile { box-sizing: border-box; display: grid; justify-items: center; align-content: start; gap: var(--s1); min-width: 0; min-height: 112px; padding: var(--s3) var(--s2); border: 1px solid var(--line); border-radius: var(--round); color: var(--ink); text-align: center; text-decoration: none; overflow-wrap: anywhere; }
  .own { border: 1.5px dashed var(--edge); }
  .tile > :global(svg) { margin-block: 8px; }
  @media (hover: hover) { .tile:hover { border-color: var(--edge); background: var(--tint); } }
  small { color: var(--soft); font-size: var(--small); line-height: 1.25; }
</style>
