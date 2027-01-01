<!--
  Bars: some things and how much of each, one under the other, all on one scale. The number stands behind its bar, so
  nothing has to be read off, and nothing depends on a colour.

    label   of what, for who does not see where it stands
    bars    [{ id, name, value, says, more, needs, onclick, parts }]: `more` is what one reads second, `needs` it waits for
            this person, `onclick` opens it, `parts` are [kind, value] that make up the bar, each with its own pattern
            (new, keep, repair, learn): what they are is said beside it, too
    kinds   [[kind, name]]: what the patterns of `parts` mean, under the bars; those that no bar has are left out
    line    a value that all are compared with: a thin line through each row, 0 for none
    tail    (bar): what stands under a row, behind `more`
-->
<script>
  let { label, bars, line = 0, kinds = [], tail } = $props();
  const id = $props.id();
  const most = $derived(Math.max(line, ...bars.map((b) => b.value)) || 1);
  const meant = $derived(kinds.filter(([kind]) => bars.some((b) => b.parts?.some(([its, n]) => its === kind && n > 0))));
  const part = (value) => `${((Math.max(0, value) / most) * 100).toFixed(2)}%`;
</script>

<ul role="list" aria-label={label}>
  {#each bars as b (b.id)}
    <li class:needs={b.needs}>
      <svelte:element this={b.onclick ? 'button' : 'div'} role={b.onclick ? 'button' : undefined} type={b.onclick ? 'button' : undefined} class="bar" data-leads={b.onclick ? '' : undefined} aria-describedby={b.onclick && b.more ? `${id}-${b.id}` : undefined} onclick={b.onclick}>
        <span class="name">{b.name}</span>
        <span class="track" aria-hidden="true">{#if b.parts}<span class="parts" style:width={part(b.value)}>{#each b.parts as [kind, n] (kind)}{#if n > 0}<i class={kind} style:flex-grow={n}></i>{/if}{/each}</span>{:else if b.value > 0}<i style:width={part(b.value)}></i>{/if}{#if line}<em style:inset-inline-start={part(line)}></em>{/if}</span>
        <span class="says">{b.says}</span>
      </svelte:element>
      {#if b.more}<div class="under"><span class="more" id={`${id}-${b.id}`}>{b.more}</span>{@render tail?.(b)}</div>{/if}
    </li>
  {/each}
</ul>
{#if meant.length > 1}<ul class="kinds" role="list">{#each meant as [kind, name] (kind)}<li><i class={kind} aria-hidden="true"></i>{name}</li>{/each}</ul>{/if}

<style>
  /* One grid for all rows: a longer name or number in one of them must not give it a scale of its own. */
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(0, 38%) minmax(0, 1fr) max-content; column-gap: var(--s2); }
  li, .bar { grid-column: 1 / -1; display: grid; grid-template-columns: subgrid; }
  .bar { align-items: center; min-height: 34px; padding: 5px 0; border: 0; background: none; color: inherit; text-align: start; }
  button.bar { min-height: var(--size-tap); cursor: pointer; }
  @media (hover: hover) { button.bar:hover .name { text-decoration: underline; text-underline-offset: 3px; } }
  .name { font-weight: var(--w-strong); overflow-wrap: anywhere; }
  /* A page can have them thinner and in the colour of its charts. */
  .track { position: relative; height: var(--bar-high, 22px); }
  i { position: absolute; inset: 0 auto 0 0; min-width: 2px; border-radius: var(--bar-round, 0); background: var(--bar, var(--ink)); }
  .parts { position: absolute; inset: 0 auto 0 0; display: flex; gap: 2px; }
  .parts i { position: static; flex-basis: 0; }
  i:global(.keep) { background: var(--edge); }
  i:global(.repair) { background: repeating-linear-gradient(135deg, var(--ink) 0 2px, transparent 2px 6px); box-shadow: inset 0 0 0 1.5px var(--ink); }
  i:global(.learn) { background: none; box-shadow: inset 0 0 0 1.5px var(--ink); }
  em { position: absolute; inset-block: -5px; width: 2px; margin-inline-start: -1px; background: var(--ink); box-shadow: 0 0 0 1.5px var(--ground); }
  .says { font-size: var(--small); font-weight: var(--w-strong); font-variant-numeric: tabular-nums; }
  .under { grid-column: 1 / -1; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s1) var(--s3); margin-bottom: var(--s2); }
  .more { flex: 1 1 14rem; font-size: var(--small); color: var(--soft); overflow-wrap: anywhere; }
  .needs i { background: var(--red); }
  .needs .more { color: var(--red); font-weight: var(--w-strong); }
  .kinds { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin: var(--s2) 0 var(--s3); font-size: var(--small); }
  .kinds li { display: flex; align-items: center; gap: 6px; }
  .kinds i { position: static; flex: 0 0 auto; width: 16px; height: 16px; }
  @media (forced-colors: active) { i, em { background: CanvasText; } .parts i, .kinds i { forced-color-adjust: none; } }
</style>
