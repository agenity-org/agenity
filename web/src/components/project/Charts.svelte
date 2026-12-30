<!--
  Charts: how far a project is. What is left, what is done in each part of the time, and what a
  point costs. All of it is made from the tickets at the Git server and what the agents used.

  Props:
    data   the answer of GET /api/v1/teams/{name}/progress
-->
<script>
  import Chart from './Chart.svelte';
  import { costs, progress } from '../../lib/progress.js';

  let { data } = $props();

  const p = $derived(progress(data.tickets));
  const c = $derived(costs(data.agents, p.done));
  const usd = (n) => `$${n < 10 ? n.toFixed(2) : Math.round(n).toLocaleString('en')}`;
  const many = (n, unit = p.unit) => `${n.toLocaleString('en', { maximumFractionDigits: 1 })} ${n === 1 ? unit.slice(0, -1) : unit}`;
  const long = $derived(p.left.length && Date.now() - p.left[0].at > 2 * 86_400_000);
  const time = $derived(new Intl.DateTimeFormat('en', long ? { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false } : { hour: '2-digit', minute: '2-digit', hour12: false }));
  const day = new Intl.DateTimeFormat('en', { weekday: 'long', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false });

  // A forecast is no better than the parts of the time that it is made from.
  const about = (at) => new Intl.DateTimeFormat('en', { weekday: 'long', day: 'numeric', month: 'long' }).format(at);
  const EACH = { hour: 'an hour', '6 hours': 'in 6 hours', day: 'a day', week: 'a week', month: 'a month' };

  const left = $derived(p.left.map((s) => ({ at: s.at, value: s.left, says: `${time.format(s.at)}: ${s.change > 0 ? `${many(s.change)} new` : s.change < 0 ? `${many(-s.change)} done` : 'as many new as done'}` })));
  const speed = $derived(p.speed.map((s) => ({ at: s.from, to: s.to, value: s.done, says: `done from ${time.format(s.from)} to ${time.format(s.to)}` })));
  const now = $derived(Math.max(Date.now(), p.left.at(-1)?.at ?? 0));
</script>

{#if p.left.length}
  <section aria-labelledby="left-title">
    <h3 id="left-title">What is left <span>(burn-down, {p.unit})</span></h3>
    <p class="says">
      {#if p.open}{many(p.open)} of {p.all} are open{p.ends ? `. At the present speed they are done about ${p.each === 'hour' || p.each === '6 hours' ? time.format(p.ends) : about(p.ends)}` : ''}.{:else}Everything is done: {many(p.all)}.{/if}
    </p>
    <Chart kind="steps" label={`What was left at each time, in ${p.unit}`} marks={left} begin={p.left[0].at} end={now} unit={p.unit === 'points' ? 'points left' : 'tickets left'} />
  </section>
  <section aria-labelledby="speed-title">
    <h3 id="speed-title">Speed <span>(velocity, {p.unit} {EACH[p.each]})</span></h3>
    <p class="says">{p.pace ? `About ${many(p.pace)} ${EACH[p.each]} lately.` : `${many(p.done)} done so far.`}</p>
    <Chart kind="columns" label={`What was done in each ${p.each}, in ${p.unit}`} marks={speed} begin={p.speed[0].from} end={p.speed.at(-1).to} unit={`${p.unit} done`} />
  </section>
  <section aria-labelledby="cost-title">
    <h3 id="cost-title">Cost of a {p.unit.slice(0, -1)}</h3>
    <dl>
      <div><dt>For each {p.unit.slice(0, -1)} that is done</dt><dd>{p.done && c.all ? usd(c.each) : '–'}</dd></div>
      <div><dt>Paid so far</dt><dd>{usd(c.paid)}</dd></div>
      <div><dt>Worth of the work on subscriptions</dt><dd>{usd(c.worth)}</dd></div>
      {#if c.tokens}<div><dt>Tokens for each {p.unit.slice(0, -1)}, of what is paid by use</dt><dd>{p.done ? Math.round(c.tokensEach).toLocaleString('en') : '–'}</dd></div>{/if}
    </dl>
  </section>
  <details>
    <summary>The numbers as a table</summary>
    <div class="wide"><table>
      <thead><tr><th scope="col">Time</th><th scope="col">Change</th><th scope="col" class="n">Left</th></tr></thead>
      <tbody>{#each p.left as s (s.at)}<tr><td>{day.format(s.at)}</td><td>{s.change > 0 ? `${many(s.change)} new` : s.change < 0 ? `${many(-s.change)} done` : '–'}</td><td class="n">{s.left}</td></tr>{/each}</tbody>
    </table></div>
  </details>
  {#if p.without}<p class="hint">{many(p.without, 'tickets')} {p.without === 1 ? 'has' : 'have'} no points yet and {p.without === 1 ? 'is' : 'are'} not in the charts. The Tech Lead estimates them.</p>{/if}
  {#if p.parked}<p class="hint">{many(p.parked, 'tickets')} {p.parked === 1 ? 'is' : 'are'} parked and not in the charts.</p>{/if}
  {#if data.more}<p class="hint">Older tickets than the newest 500 are not in the charts.</p>{/if}
{:else}
  <p class="empty">{data.error || (data.repo ? 'There are no tickets yet. The Tech Lead makes them when the work begins, and the charts follow from them.' : 'This project is not on GitHub, GitLab or another Git server, so it has no tickets to draw.')}</p>
{/if}

<style>
  section { margin: 0 0 1.6rem; }
  h3 { margin: 0; font-size: 1rem; color: var(--calm-fg); }
  h3 span { font-weight: 400; font-size: 0.85rem; color: var(--calm-fg-muted); }
  .says { margin: 0.2rem 0 0.6rem; font-size: 0.9rem; color: var(--calm-fg); }
  .hint { margin: 0.5rem 0 0; font-size: 0.85rem; color: var(--calm-fg-muted); }
  .empty { color: var(--calm-fg-muted); }
  dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr)); gap: 0.7rem; margin: 0.6rem 0 0; }
  dl div { display: flex; flex-direction: column-reverse; justify-content: flex-end; padding: 0.7rem 0.9rem; border: 1px solid var(--calm-border); border-radius: 10px; background: var(--calm-surface); }
  dt { font-size: 0.82rem; color: var(--calm-fg-muted); }
  dd { margin: 0; font-size: 1.35rem; font-weight: 600; color: var(--calm-fg); }
  summary { cursor: pointer; font-size: 0.87rem; color: var(--calm-fg-muted); padding: 0.5rem 0; }
  .wide { overflow-x: auto; }
  table { border-collapse: collapse; font-size: 0.85rem; }
  th, td { padding: 0.35rem 1.2rem 0.35rem 0; text-align: left; border-bottom: 1px solid var(--calm-border); color: var(--calm-fg); }
  .n { text-align: right; font-variant-numeric: tabular-nums; }
</style>
