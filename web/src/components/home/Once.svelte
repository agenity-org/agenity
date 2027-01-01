<!--
  Once: how much of the work of a project was done in one go (docs/adr/0081): one bar for each of the last sprints, with what was done again on top, what
  went into checks in the middle and what was done for the first time below, of 100. Over each stands how much was done again. Who does not see it gets a table.

    p    the numbers of the project, from the daemon
-->
<script>
  import Panel from './Panel.svelte';
  import { partsOf, toneOf } from '../../lib/once.js';
  import { w as words } from '../../words/index.js';
  let { p } = $props();
  const w = words.once, once = $derived(p.once), last = $derived(once?.last ?? []);
  const days = $derived(!p.sprint && (!!p.velocity?.days || !p.velocity?.last?.length)); // sprints are off, or there was none yet
  const rows = $derived(last.map((s, i) => {
    const ago = last.length - 1 - i + (last.at(-1).over ? 1 : 0);
    return { id: s.from, parts: partsOf(s), name: ago ? w.ago(ago, days) : w.now(days), tickets: s.tickets, over: !!s.over };
  }));
  const now = $derived(last.at(-1)), is = $derived(now && !now.over ? partsOf(now) : null), few = $derived(!!is && now.tickets < once.few);
  const some = $derived(rows.some((r) => r.parts));
  const since = $derived(once?.since && last[0] && Date.parse(once.since) > Date.parse(last[0].from) ? Date.parse(once.since) : 0);
</script>

<Panel title={w.title} state={is ? `${w.state(is)}${few ? `, ${w.of(now.tickets)}` : ''}` : ''} tone={is ? toneOf(now, once) : ''} data-testid="once">
  {#if some}
    <figure>
      <div class="field" aria-hidden="true">
        {#each rows as r (r.id)}
          <span class="row" class:now={!r.over} title={r.parts ? `${r.name}: ${w.parts.map(([id, name]) => `${r.parts[id]} ${name}`).join(', ')}` : `${r.name}: ${w.nothing}`}>
            {#if r.parts}<small>{r.parts.again}</small><span class="bar">{#each w.parts as [id] (id)}{#if r.parts[id]}<i class={id} style:flex-grow={r.parts[id]}></i>{/if}{/each}</span>{/if}
          </span>
        {/each}
      </div>
      <p class="ends" aria-hidden="true"><span>{rows.length > 1 ? rows[0].name : ''}</span><span>{rows.at(-1).name}</span></p>
      <ul class="legend" role="list" aria-hidden="true">{#each w.parts.toReversed() as [id, name] (id)}<li><i class={id}></i>{name}{#if is}{' '}<b>{is[id]}</b>{/if}</li>{/each}</ul>
      <table class="heard"><caption>{w.label(days)}</caption>
        <thead><tr><th scope="col">{w.stretch(days)}</th>{#each w.parts as [id, name] (id)}<th scope="col">{name}</th>{/each}<th scope="col">{w.finished}</th></tr></thead>
        <tbody>{#each rows as r (r.id)}<tr><th scope="row">{r.name}</th>{#each w.parts as [id] (id)}<td>{r.parts ? r.parts[id] : w.nothing}</td>{/each}<td>{r.tickets}</td></tr>{/each}</tbody>
      </table>
    </figure>
    <p>{#if !is && !now.over}{w.idle(days)}{' '}{/if}{#if few}{w.few(once.few)}{' '}{/if}{w.points}</p>
    <p>{once.read ? w.read(once.reread, once.read) : w.unread}</p>
    {#if since}<p data-testid="once-since">{w.since(since)}</p>{/if}
  {:else}<p>{w.none}</p>{/if}
</Panel>

<style>
  figure { display: flex; flex-direction: column; gap: var(--s2); min-width: 0; margin: 0; }
  .field { display: flex; align-items: stretch; justify-content: space-between; gap: var(--s1); height: 168px; }
  .row { flex: 1 1 0; display: flex; flex-direction: column; align-items: center; gap: 2px; min-width: 0; max-width: 56px; }
  .bar { flex: 1 1 auto; display: flex; flex-direction: column; gap: 2px; width: 100%; max-width: 32px; min-height: 0; border-radius: 4px; overflow: hidden; }
  .row small { font-size: var(--tiny); line-height: 1.5; font-variant-numeric: tabular-nums; }
  .now small { font-weight: var(--w-head); }
  i { display: block; flex: 0 1 0; min-height: 2px; background: var(--burn, var(--ink)); }
  i.checks { background: var(--edge); }
  i.again { background: var(--warn); }
  .ends { display: flex; justify-content: space-between; gap: var(--s2); }
  figure .ends { font-size: var(--tiny); }
  .legend { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin: 0; padding: 0; list-style: none; font-size: var(--small); }
  .legend li { display: inline-flex; align-items: center; gap: 6px; }
  .legend i { flex: none; width: 12px; height: 12px; border-radius: 3px; }
  @media (forced-colors: active) { i { forced-color-adjust: none; } }
</style>
