<!--
  Bars: some things and how much of each, one under the other, all on one scale. The number stands behind its bar, so
  nothing has to be read off, and nothing depends on a colour.

    label   of what, for who does not see where it stands
    bars    [{ id, name, value, says, more, needs, onclick }]: `more` is what one reads second, `needs` it waits for
            this person, `onclick` opens it
    line    a value that all are compared with: a thin line through each row, 0 for none
    tail    (bar): what stands under a row, behind `more`
-->
<script>
  let { label, bars, line = 0, tail } = $props();
  const id = $props.id();
  const most = $derived(Math.max(line, ...bars.map((b) => b.value)) || 1);
  const part = (value) => `${((Math.max(0, value) / most) * 100).toFixed(2)}%`;
</script>

<ul role="list" aria-label={label}>
  {#each bars as b (b.id)}
    <li class:needs={b.needs}>
      <svelte:element this={b.onclick ? 'button' : 'div'} role={b.onclick ? 'button' : undefined} type={b.onclick ? 'button' : undefined} class="bar" data-leads={b.onclick ? '' : undefined} aria-describedby={b.onclick && b.more ? `${id}-${b.id}` : undefined} onclick={b.onclick}>
        <span class="name">{b.name}</span>
        <span class="track" aria-hidden="true">{#if b.value > 0}<i style:width={part(b.value)}></i>{/if}{#if line}<em style:inset-inline-start={part(line)}></em>{/if}</span>
        <span class="says">{b.says}</span>
      </svelte:element>
      {#if b.more}<div class="under"><span class="more" id={`${id}-${b.id}`}>{b.more}</span>{@render tail?.(b)}</div>{/if}
    </li>
  {/each}
</ul>

<style>
  /* One grid for all rows: a longer name or number in one of them must not give it a scale of its own. */
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: minmax(0, 38%) minmax(0, 1fr) max-content; column-gap: var(--s2); }
  li, .bar { grid-column: 1 / -1; display: grid; grid-template-columns: subgrid; }
  .bar { align-items: center; min-height: 34px; padding: 5px 0; border: 0; background: none; color: inherit; text-align: start; }
  button.bar { min-height: var(--size-tap); cursor: pointer; }
  @media (hover: hover) { button.bar:hover .name { text-decoration: underline; text-underline-offset: 3px; } }
  .name { font-weight: var(--w-strong); overflow-wrap: anywhere; }
  .track { position: relative; height: 22px; }
  i { position: absolute; inset: 0 auto 0 0; min-width: 2px; background: var(--ink); }
  em { position: absolute; inset-block: -5px; width: 2px; margin-inline-start: -1px; background: var(--ink); box-shadow: 0 0 0 1.5px var(--ground); }
  .says { font-size: var(--small); font-weight: var(--w-strong); font-variant-numeric: tabular-nums; }
  .under { grid-column: 1 / -1; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s1) var(--s3); margin-bottom: var(--s2); }
  .more { flex: 1 1 14rem; font-size: var(--small); color: var(--soft); overflow-wrap: anywhere; }
  .needs i { background: var(--red); }
  .needs .more { color: var(--red); font-weight: var(--w-strong); }
  @media (forced-colors: active) { i, em { background: CanvasText; } }
</style>
