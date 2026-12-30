<!--
  Charts: what a project delivered on each day, and what a point costs. The numbers come from its course
  (lib/course.js, docs/adr/0037), as the burn-down does.

  Props:
    team
    agents   what each of them used, from GET /api/v1/teams/{name}/progress
-->
<script>
  import Chart from './Chart.svelte';
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { linesAt, momentAt } from '../../lib/course.js';
  import { costs } from '../../lib/progress.js';
  import { seen } from '../../lib/moment.svelte.js';
  import w from '../../words/state.js';

  let { team, agents } = $props();
  $effect(() => follow(team));
  const known = $derived(courseOf(team)), course = $derived(known?.course);
  const at = $derived(seen()), place = $derived(course ? momentAt(course, at) : -1);
  const unit = $derived(!course?.many || course.lines.guessed[course.many - 1] === course.lines.scope[course.many - 1] ? 'ticket' : 'point');
  const proven = $derived(course?.many ? linesAt(course, course.many - 1).proven : 0);
  const c = $derived(costs(agents, proven));
  const usd = (n) => `$${n < 10 ? n.toFixed(2) : Math.round(n).toLocaleString('en')}`;

  const start = (day) => +new Date(`${day}T00:00`);
  const next = (t) => { const d = new Date(t); d.setDate(d.getDate() + 1); return +d; };
  const days = $derived((course?.days ?? []).map((d, i, all) => ({ ...d, at: start(d.day), burnt: d.proven - (all[i - 1]?.proven ?? 0) })).filter((d) => !at || d.at <= at));
  const marks = $derived(days.map((d) => ({ at: d.at, to: next(d.at), value: Math.max(0, d.burnt), says: w.provenOn(w.day(d.at)) })));
</script>

{#if course?.many && place >= 0}
  <section aria-labelledby="speed-title">
    <h3 id="speed-title">{w.daily(unit)}</h3>
    <p class="says">{w.dailySays(linesAt(course, place).proven, days.length, unit)}</p>
    {#if marks.length}<Chart label={w.dailyLabel(unit)} {marks} begin={marks[0].at} end={marks.at(-1).to} unit={`${unit}s`} />{/if}
  </section>
  {#if !at}
    <section aria-labelledby="cost-title">
      <h3 id="cost-title">Cost of a {unit}</h3>
      <dl>
        <div><dt>For each {unit} that is proven</dt><dd>{proven && c.all ? usd(c.each) : '–'}</dd></div>
        <div><dt>Paid so far</dt><dd>{usd(c.paid)}</dd></div>
        <div><dt>Worth of the work on subscriptions</dt><dd>{usd(c.worth)}</dd></div>
        {#if c.tokens}<div><dt>Tokens for each {unit}, of what is paid by use</dt><dd>{proven ? Math.round(c.tokensEach).toLocaleString('en') : '–'}</dd></div>{/if}
      </dl>
    </section>
  {/if}
  <details>
    <summary>{w.table}</summary>
    <div class="wide"><table>
      <thead><tr>{#each w.tableHead as h, i (h)}<th scope="col" class:n={i}>{h}</th>{/each}</tr></thead>
      <tbody>{#each days as d (d.day)}<tr><th scope="row">{w.day(d.at)} {w.month(d.at)}</th><td class="n">{w.number(d.scope)}</td><td class="n">{w.number(d.proven)}</td><td class="n">{w.number(d.built)}</td><td class="n">{w.number(d.left)}</td></tr>{/each}</tbody>
    </table></div>
  </details>
{:else if course}
  <p class="empty">{place < 0 && course.many ? w.before : course.repo ? (course.error ? w.noServer(course.server, course.asOf) : w.noTickets) : w.noRepo}</p>
{:else}
  <p class="empty" role="status">{known?.failed || w.looking}</p>
{/if}

<style>
  section { margin: 0 0 1.6rem; }
  h3 { margin: 0; font-size: 1rem; color: var(--calm-fg); }
  .says { margin: 0.2rem 0 0.6rem; font-size: 0.9rem; color: var(--calm-fg); }
  .empty { color: var(--calm-fg-muted); }
  dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr)); gap: 0.7rem; margin: 0.6rem 0 0; }
  dl div { display: flex; flex-direction: column-reverse; justify-content: flex-end; padding: 0.7rem 0.9rem; border: 1px solid var(--calm-border); border-radius: 10px; background: var(--calm-surface); }
  dt { font-size: 0.82rem; color: var(--calm-fg-muted); }
  dd { margin: 0; font-size: 1.35rem; font-weight: 600; color: var(--calm-fg); }
  summary { cursor: pointer; font-size: 0.87rem; color: var(--calm-fg-muted); padding: 0.5rem 0; }
  .wide { overflow-x: auto; }
  table { border-collapse: collapse; font-size: 0.85rem; }
  th, td { padding: 0.35rem 1.2rem 0.35rem 0; text-align: left; font-weight: 400; border-bottom: 1px solid var(--calm-border); color: var(--calm-fg); }
  thead th { font-weight: 600; }
  .n { text-align: right; font-variant-numeric: tabular-nums; }
</style>
