<!--
  Portfolio: all projects beside each other, each number beside its whole: what is left as a small burn-down, what is done of everything there is to
  do, what moved since the time they look at, the sprint, and when it is done against the plan. On a phone each project is a block of its own.

    got     the numbers, from the daemon
    span    visit, today or week
-->
<script>
  import Of from '../../parts/Of.svelte';
  import ProjectMark from '../../parts/ProjectMark.svelte';
  import Mini from './Mini.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { whenWas } from '../../lib/home.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { toneOf } from '../../lib/numbers.svelte.js';
  import { say, w as words } from '../../words/index.js';
  let { got, span } = $props();
  const w = words.home.numbers, c = w.columns;
  const now = $derived(Date.parse(got.now)), shade = $derived(Date.parse(got.since[span]));
  const since = $derived(got.past ? w.spansThen[span] : w.sinceColumn[span](whenWas(got.since[span], now, true)));
  const heads = $derived([c.project, c.left, c.done, since, c.sprint, c.end]);
</script>

{#snippet line(p, name)}
  {@const moved = p.moved?.[span]}
  <tr role="row" class:together={!name} data-testid="project-row" data-project={name}>
    <th role="rowheader" scope="row">
      {#if name}<a href={to('home', 'progress', '', { project: name })}><ProjectMark {name} /><span>{projectName(name)}</span></a>{:else}{w.together}{/if}
      {#if p.as_of}<small>{w.notNew(whenWas(p.as_of, now, true))}</small>{/if}
    </th>
    {#if p.trouble}<td role="cell" class="trouble" colspan="5">{w.trouble[p.trouble]}</td>
    {:else}
      <td role="cell" class="left" data-label={c.left}><div><span><b>{say(p.left)}</b> <small>{w.unitOf(p.left, p.unit)}</small></span>{#if p.line}<Mini line={p.line} since={shade} end={p.end} label={w.mini(p.line, p.unit)} />{/if}</div></td>
      <td role="cell" class="done" data-label={c.done}><div><Of n={p.done} all={p.of} /><small>{w.part(p.done, p.of)}</small></div></td>
      <td role="cell" class="since" data-label={since}>{#if moved}<b>{w.nDone(moved.done)}</b><small class:late={moved.came > moved.done}>{w.nCame(moved.came)}</small>{/if}</td>
      <td role="cell" class="sprint" data-label={c.sprint}>{#if name}<b>{p.sprint ? w.of(p.sprint.proven, p.sprint.of) : p.velocity?.days ? '' : w.noSprint}</b><small>{p.velocity?.last?.length ? [w.pace(p.velocity), w.trend[p.velocity.trend]].filter(Boolean).join(', ') : ''}</small>{/if}</td>
      <td role="cell" class="end" data-label={c.end}>{#if name && p.end}{@const [main, beside] = w.end(p.end)}<b class:bad={p.end.is === 'grows'}>{main}</b><small class={toneOf(p.end)}>{beside}</small>{/if}</td>
    {/if}
  </tr>
{/snippet}

<table role="table" aria-label={w.table} data-testid="portfolio">
  <thead role="rowgroup"><tr role="row">{#each heads as h (h)}<th role="columnheader" scope="col">{h}</th>{/each}</tr></thead>
  <tbody role="rowgroup">
    {#each got.projects as p (p.name)}{@render line(p, p.name)}{/each}
    {#if got.together}{@render line(got.together, '')}{/if}
  </tbody>
</table>
{#if got.together && got.without}<p>{w.without(got.without)}</p>{/if}

<style>
  table { width: 100%; border-collapse: collapse; table-layout: fixed; }
  thead th { padding: var(--s2) var(--s3) var(--s2) 0; font-size: var(--small); font-weight: var(--w-text); color: var(--soft); text-align: start; vertical-align: bottom; }
  thead th:nth-child(1) { width: 19%; }
  thead th:nth-child(2) { width: 25%; }
  thead th:nth-child(3) { width: 17%; }
  thead th:nth-child(4) { width: 11%; }
  thead th:nth-child(5) { width: 13%; }
  tbody tr { position: relative; border-top: 1px solid var(--line); }
  tbody th, td { padding: var(--s3) var(--s3) var(--s3) 0; text-align: start; vertical-align: middle; overflow-wrap: anywhere; }
  a { display: inline-flex; align-items: center; gap: var(--s2); min-height: var(--size-tap); font-weight: var(--w-strong); text-decoration: none; }
  a::after { content: ''; position: absolute; inset: 0; } /* the whole line opens it */
  a:focus-visible { outline: none; }
  a:focus-visible::after { outline: var(--size-ring) solid var(--ink); outline-offset: -2px; }
  @media (hover: hover) { tbody tr:has(a):hover { background: var(--tint); } tr:hover a span { text-decoration: underline; text-underline-offset: 3px; } }
  b, small { display: block; font-variant-numeric: tabular-nums; }
  small { font-size: var(--small); color: var(--soft); font-weight: var(--w-text); }
  .left span { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 5px; line-height: 1.3; }
  .left b { font-size: var(--name); font-weight: var(--w-head); }
  .done > div { position: relative; max-width: 176px; }
  .done small { position: absolute; inset: 0 0 auto auto; }
  .together th { font-weight: var(--w-strong); }
  .trouble { color: var(--soft); }
  small.good { color: var(--good); }
  small.late { color: var(--warn); }
  .bad, small.bad { color: var(--red); }
  p { margin-top: var(--s3); font-size: var(--small); color: var(--soft); }
  @media (min-width: 1100px) { .left > div { display: grid; grid-template-columns: 84px minmax(0, 1fr); align-items: center; gap: var(--s2); } }
  @media (max-width: 820px) {
    table, tbody { display: block; }
    thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
    tbody tr { display: grid; grid-template: 'name end' 'left left' 'done since' 'sprint sprint' / minmax(0, 1fr) minmax(0, 1fr); gap: var(--s2) var(--s4); padding: var(--s3) 0; }
    tbody th, td { padding: 0; }
    tbody th { grid-area: name; }
    .left { grid-area: left; }
    .done { grid-area: done; }
    .since { grid-area: since; text-align: end; }
    .sprint { grid-area: sprint; display: flex; flex-wrap: wrap; gap: 0 var(--s2); align-items: baseline; }
    .end { grid-area: end; text-align: end; }
    .trouble { grid-column: 1 / -1; }
    .since::before, .sprint::before { content: attr(data-label); display: block; font-size: var(--small); color: var(--soft); }
  }
</style>
