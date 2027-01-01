<!--
  Steps: what one agent did, a line for each step, the same for every program (docs/adr/0069). In a tile the last three; on the page of the agent
  under what it was told each time, the newest part first and in each part one after the other.

    steps    as GET /api/v1/history/{id} gives them
    tile     the last ones only
    until    when it ended, for how long a part took
    left     so many are not there any more
-->
<script>
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { w } from '../../words/index.js';
  import { partsOf, saysOf, signOf } from './steps.js';
  import { clockOf, forTime } from './times.js';
  let { steps = [], tile = false, until = undefined, left = 0 } = $props();
  const t = w.team, o = t.one, IN_TILE = 3, IN_PART = 8, PARTS = 4;
  const named = (s) => (s.by ? { ...s, by: calledOf(s.by, true) } : s);
  const parts = $derived(tile ? [] : partsOf(steps.map(named), until).reverse());
  let most = $state(PARTS), whole = $state({});
</script>

{#snippet one(s)}
  {@const says = saysOf(s)}
  <li class:thinks={says.thinks} class:wrong={says.wrong} class:needs={says.needs} data-kind={s.kind}>
    <Icon name={signOf(s)} size={18} />
    <span class="words"><span class="title">{says.title}</span>{#if says.thinks || says.more}<span class="more">{says.thinks ? [t.thought, says.more].filter(Boolean).join(' · ') : says.more}</span>{/if}</span>
    {#if !tile}<time datetime={s.at}>{clockOf(s.at)}</time>{/if}
  </li>
{/snippet}

{#if tile}
  <ol class="tile" aria-label={t.steps}>{#each steps.slice(-IN_TILE).map(named) as s (s.n)}{@render one(s)}{:else}<li class="none">{t.noStep}</li>{/each}</ol>
{:else}
  <div class="parts" data-testid="steps">
    {#each parts.slice(0, most) as p, i (p.key)}
      {@const cut = whole[p.key] ? 0 : Math.max(0, p.steps.length - IN_PART)}
      <section aria-label={p.told ? saysOf(p.told).title : o.alone}>
        <header class:long={p.told}>
          <h3>{p.told ? saysOf(p.told).title : o.alone}</h3>
          <p>{[p.told ? saysOf(p.told).more : '', clockOf((p.told ?? p.steps[0])?.at), p.took >= 60 ? forTime(p.took) : ''].filter(Boolean).join(' · ')}</p>
        </header>
        {#if cut > 1}<Button quiet onclick={() => (whole[p.key] = true)}>{o.earlier(cut)}</Button>{/if}
        <ol aria-label={t.steps}>{#each cut > 1 ? p.steps.slice(cut) : p.steps as s (s.n)}{@render one(s)}{:else}{#if i === 0 && !until}<li class="none">{t.noStep}</li>{/if}{/each}</ol>
      </section>
    {/each}
    {#if parts.length > most}<Button onclick={() => (most += 10)}>{o.parts(Math.min(10, parts.length - most))}</Button>{/if}
    {#if left}<p class="none">{o.left(left)}</p>{/if}
  </div>
{/if}

<style>
  ol { display: grid; margin: 0; padding: 0; list-style: none; }
  li { position: relative; display: grid; grid-template-columns: 28px minmax(0, 1fr) auto; gap: 0 var(--s2); padding-block: 5px; font-size: var(--small); }
  li > :global(.icon) { box-sizing: content-box; padding: 5px; border-radius: 8px; background: var(--tint); }
  /* One line of signs: each is joined to the one below it. */
  .parts li:not(:last-child)::before { content: ''; position: absolute; inset-block: 33px -5px; inset-inline-start: 13px; border-inline-start: 2px solid var(--line); }
  .words { display: grid; min-width: 0; align-content: center; min-height: 28px; overflow-wrap: anywhere; }
  .title { font-weight: var(--w-strong); display: -webkit-box; overflow: hidden; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; }
  .more { color: var(--soft); font-size: var(--tiny); display: -webkit-box; overflow: hidden; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; }
  .thinks .title { font-style: italic; font-weight: var(--w-text); }
  .wrong .more, .needs .more { color: var(--red); font-weight: var(--w-strong); }
  time { padding-block-start: 5px; color: var(--soft); font-size: var(--tiny); font-variant-numeric: tabular-nums; }
  .tile { align-content: end; }
  .tile li { grid-template-columns: 28px minmax(0, 1fr); }
  .tile .title, .tile .more { display: block; text-overflow: ellipsis; white-space: nowrap; }
  li.none { display: block; }
  .none { color: var(--soft); font-size: var(--small); }
  .parts { display: grid; gap: var(--s4); justify-items: start; }
  .parts section { display: grid; gap: var(--s1); justify-self: stretch; justify-items: start; }
  .parts ol { justify-self: stretch; }
  header { min-width: 0; }
  h3 { margin: 0; font-size: var(--text); line-height: 1.35; overflow-wrap: anywhere; display: -webkit-box; overflow: hidden; -webkit-box-orient: vertical; -webkit-line-clamp: 4; line-clamp: 4; }
  header p { margin: 0; color: var(--soft); font-size: var(--tiny); }
</style>
