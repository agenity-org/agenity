<!--
  Columns: how much there was in each of some stretches of time, the last one at the right. Who does not see it gets the same as a table.

    label    of what
    of       what one stretch is: "Day"
    rows     [{ id, name, short, values }]: `short` stands under the first and the last one
    series   [[id, name]]: what the values of a row are, each with a look of its own
    mean     a line through all of them, 0 for none, and `meant` its name
    says     (n) => a number as it is said
-->
<script>
  import { say } from '../../words/index.js';
  let { label, of, rows, series, mean = 0, meant = '', says = say } = $props();
  const most = $derived(Math.max(1, mean, ...rows.flatMap((r) => r.values))), least = $derived(Math.min(0, ...rows.flatMap((r) => r.values)));
  const part = (n) => (n / (most - least)) * 100;
  const some = $derived(series.length === 1 && rows.length <= 14); // then each has its number over it
</script>

<figure>
  <div class="field" aria-hidden="true" style:--zero="{part(-least)}%">
    {#if mean}<span class="mean" style:--at={part(mean - least) / 100}></span>{/if}
    {#each rows as r (r.id)}
      <span class="row" title={`${r.name}: ${series.map(([, name], i) => `${says(r.values[i])} ${name}`).join(', ')}`}>
        {#each series as [id], i (id)}{@const n = r.values[i]}<i class={id} style:height="{Math.abs(part(n))}%" style:margin-bottom="{n < 0 ? -Math.abs(part(n)) : 0}%"></i>{#if some}<small style:bottom="{Math.abs(part(n))}%">{say(n)}</small>{/if}{/each}
      </span>
    {/each}
  </div>
  <figcaption aria-hidden="true">
    <span>{rows[0]?.short}</span>
    <span class="names">{#if series.length > 1}{#each series as [id, name] (id)}<span><i class={id}></i>{name}</span>{/each}{/if}{#if mean}<span><i class="line"></i>{meant} {says(mean)}</span>{/if}</span>
    <span>{rows.length > 1 ? rows.at(-1).short : ''}</span>
  </figcaption>
  <table class="heard"><caption>{label}</caption>
    <thead><tr><th scope="col">{of}</th>{#each series as [id, name] (id)}<th scope="col">{name}</th>{/each}</tr></thead>
    <tbody>{#each rows as r (r.id)}<tr><th scope="row">{r.name}</th>{#each r.values as n, i (i)}<td>{says(n)}</td>{/each}</tr>{/each}</tbody>
  </table>
</figure>

<style>
  figure { position: relative; flex: 1 1 auto; display: flex; flex-direction: column; gap: var(--s2); min-width: 0; margin: 0; }
  .field { --over: 18px; position: relative; flex: 1 1 116px; max-height: 220px; display: flex; align-items: flex-end; justify-content: space-between; gap: 3px; min-height: 116px; padding-top: var(--over); box-sizing: border-box; border-bottom: 1px solid var(--edge); background: linear-gradient(var(--line) 0 0) 0 var(--over) / 100% 1px no-repeat; }
  .row { position: relative; flex: 1 1 0; min-width: 0; max-width: 44px; height: 100%; display: flex; align-items: flex-end; justify-content: center; gap: 1px; padding-bottom: 0; }
  .row i { flex: 1 1 0; min-width: 2px; max-width: 28px; min-height: 1px; border-radius: 3px 3px 0 0; background: var(--burn, var(--ink)); }
  .row i.came { background: var(--edge); }
  small { position: absolute; z-index: 2; left: 50%; padding: 0 2px; background: var(--tint); translate: -50% 0; font-size: var(--tiny); line-height: 1.5; font-variant-numeric: tabular-nums; color: var(--ink); }
  .mean { position: absolute; inset-inline: 0; bottom: calc((100% - var(--over)) * var(--at)); border-top: 2px dotted var(--ink); z-index: 1; }
  figcaption { display: flex; justify-content: space-between; gap: var(--s2); font-size: var(--tiny); color: var(--soft); }
  .names { display: flex; flex-wrap: wrap; justify-content: center; gap: 0 var(--s3); color: var(--ink); }
  .names > span { display: inline-flex; align-items: center; gap: 5px; }
  .names i { width: 10px; height: 10px; border-radius: 3px; background: var(--burn, var(--ink)); }
  .names .came { background: var(--edge); }
  .names .line { height: 0; width: 16px; border-top: 2px dotted var(--ink); border-radius: 0; background: none; }
  @media (forced-colors: active) { i { forced-color-adjust: none; } }
</style>
