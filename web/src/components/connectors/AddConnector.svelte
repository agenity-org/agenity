<!--
  AddConnector: all that there is to connect, by kind. One press opens the one, and there it is connected.

    all     the answer of the daemon
    kind    only this one, '' for all
  On the page My accounts the same stands for who adds an account there:
    only    (connector) it is shown
    of      (connector) how many accounts of it there are
    at      (id) where a service leads, and address: where an address of one's own does
    backTo  where all kinds stand
    own     one can be brought here. Without it the sheet says the kind itself, and a service only what there is of it
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Icon from '../Icon.svelte';
  import { eachSigns, isConnected } from '../../lib/connectors.js';
  import { to } from '../../lib/here.svelte.js';
  import { w } from '../../words/index.js';
  import Sign from './Sign.svelte';
  let { all, kind = '', only = () => true, of = (c) => c.accounts.length, at = (id) => to('connectors', id), address = to('me', 'accounts', 'add.models.own'), backTo = to('connectors', 'add'), own = true } = $props();
  const t = w.connectors, a = t.adding;
  const kinds = $derived(all.kinds.filter((one) => !kind || one === kind).map((id) => ({ id, name: t.kindOf(id), there: all.connectors.filter((c) => c.gives.some((g) => g.kind === id) && only(c)) })).filter((one) => kind || one.there.length));
  const says = (c, id) => (!c.asks?.length && !eachSigns(c) ? t.noAccount : isConnected(c, id) && of(c) ? t.connectedTo(of(c)) : own ? t.withAccount : '');
</script>

{#snippet tile(href, name, about, mark, mine = false)}
  <a class="tile" class:own={mine} {href}>{@render mark()}<b>{name}</b>{#if about}<small>{about}</small>{/if}</a>
{/snippet}

{#if kind}<div class="back"><Button quiet sign="back" href={backTo}>{a.back}</Button></div>{/if}
{#each kinds as one (one.id)}
  <section aria-labelledby="add-{one.id}">
    <h3 id="add-{one.id}" class:heard={!own}>{one.name}</h3>
    {#if !one.there.length}<p>{a.none}</p>{/if}
    <div class="tiles">
      {#each one.there as c (c.id)}{#snippet mark()}<Sign {c} size={42} />{/snippet}{@render tile(at(c.id), c.name, says(c, one.id), mark)}{/each}
      {#if one.id === 'models'}{#snippet plug()}<Icon name="plug" size={26} />{/snippet}{@render tile(address, a.address, a.addressWhy, plug)}{/if}
      {#if kind}{@render mine()}{/if}
    </div>
  </section>
{/each}
{#if !kind}<div class="tiles last">{@render mine()}</div>{/if}

{#snippet mine()}{#if own && all.may_change}{#snippet plus()}<Icon name="plus" size={26} />{/snippet}{@render tile(to('connectors', 'own'), a.own, a.ownWhy, plus, true)}{/if}{/snippet}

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
