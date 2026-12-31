<!--
  OneProject: how far one project is, as a scrum master shows it: burn-down or burn-up with the first plan, the new one and how it goes on, the
  sprint, the velocity, whether the backlog shrinks, what came in after the first plan, and what was finished.

    got       the numbers, from the daemon
    p         those of this project
    span      visit, today or week
    onticket  (number): shows this ticket
    waits     the numbers are of another moment than the page: the picture stands there alone
    bare      it has no ticket, or nobody can read them: the picture says why, and there is nothing else to say
-->
<script>
  import Bars from '../state/Bars.svelte';
  import Hero from '../state/Hero.svelte';
  import Button from '../../parts/Button.svelte';
  import KindSign from '../../parts/KindSign.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Choice from './Choice.svelte';
  import Columns from './Columns.svelte';
  import Panel from './Panel.svelte';
  import SprintLine from './SprintLine.svelte';
  import Velocity from './Velocity.svelte';
  import { ticketLink } from '../../frame/does.svelte.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { here, sift, to } from '../../lib/here.svelte.js';
  import { whenWas } from '../../lib/home.svelte.js';
  import { toneOf } from '../../lib/numbers.svelte.js';
  import { w as words } from '../../words/index.js';
  let { got, p, span, onticket, waits = false, bare = false } = $props();
  const w = words.home.numbers, FEW = 6;

  const up = $derived(here.asks.chart === 'up'), now = $derived(Date.parse(got.now));
  const stand = $derived((p.plans ?? []).filter((x) => x.state === 'stands')), asks = $derived(!got.past && (p.plans ?? []).some((x) => x.state === 'asked'));
  const refused = $derived(asks ? null : (p.plans ?? []).findLast((x) => x.state === 'refused'));
  // The first one, and the one that holds now. Those between them are in the Inbox, where they were answered.
  const plans = $derived([['first', stand.find((x) => x.nr === 1)], ['new', stand.findLast((x) => x.nr > 1)]].filter(([, x]) => x).map(([id, x]) => ({ id, at: Date.parse(x.at), of: x.of, left: x.left, ends: x.ends ? Date.parse(x.ends) : 0 })));
  const grows = $derived(p.end?.is === 'grows' && p.end.pace ? p.end.pace.left / (Math.max(1, p.end.pace.hours) * 3_600_000) : 0);
  const [main, beside] = $derived(w.end(p.end));
  const burn = $derived({ up, scale: true, plans, shade: Date.parse(got.since[span]) || 0, grows: Math.max(0, grows) });

  const s = $derived(p.sprint), ahead = $derived(s ? s.proven - s.even : 0);
  const tooEarly = $derived(p.end?.is === 'early'); // all that is there came in: that is how a project begins
  const young = $derived(!s && !p.velocity?.last?.length); // one sentence each: then all four stand beside the burn-down
  const week = $derived(p.moved?.week), smaller = $derived(week?.left < 0);
  const days = $derived((got.days ?? []).map((d) => ({ id: d.day, name: w.dayOf(d.day), short: w.dayShort(d.day), values: [d.done, d.came] })));
  const kinds = $derived((p.came?.kinds ?? []).map((k) => ({ id: k.kind, name: w.kinds[k.kind] ?? k.kind, value: p.unit === 'tickets' ? k.tickets : k.points, says: w.count(p.unit === 'tickets' ? k.tickets : k.points, p.unit), more: p.unit === 'tickets' ? '' : w.inTickets(k.tickets) })));

  let shown = $state(FEW);
  $effect.pre(() => { span; shown = FEW; });
  const done = $derived((got.finished ?? []).filter((f) => f.in.includes(span))), many = $derived(got.many?.[span] ?? done.length);
  const named = $derived(got.past ? w.finishedThen[span] : span === 'visit' && got.first_visit ? w.finished.first : w.finished[span]);
</script>

<!-- The picture is one and the same with and without the rest: it stays under the hand that moves its point. -->
<div class="panels" class:young class:bare data-testid="one-project">
  <div class="large">
    <Hero team={p.name} {onticket} tile {burn}>
      {#snippet top()}
        <div class="head">
          <Choice label={w.ways} options={['down', 'up'].map((id) => ({ id, label: w.way[id] }))} value={up ? 'up' : 'down'} onpick={(id) => sift({ chart: id === 'up' ? 'up' : '' })} />
          {#if p.end && !tooEarly && !waits}<!-- too early: the line below says it, and what it takes --><b class={toneOf(p.end)} data-testid="verdict">{(p.end.is === 'date' ? beside : main) || main}</b>{:else}<b aria-hidden="true">&nbsp;</b>{/if}
        </div>
      {/snippet}
      {#snippet foot()}
        <div class:hides={waits}>
        <ul class="legend" role="list">
          <li><i class="left"></i>{up ? w.lines.done : w.lines.left}</li>
          {#if up}<li><i class="all"></i>{w.lines.all}</li>{/if}
          {#if p.end?.is === 'date'}<li><i class="likely"></i>{w.lines.likely} <b>{w.short(p.end.likely)}</b></li>{/if}
          {#each plans as one (one.id)}<li><i class={one.id}></i>{w.lines[one.id]} <b>{one.ends ? w.short(one.ends) : w.noDate}</b></li>{/each}
          <li><i class="span"></i>{w.lines.span}</li>
        </ul>
        {#if p.end?.is === 'grows' && p.end.pace}<p class="says" data-testid="grows-says">{w.grows(p.end.pace, p.unit)}</p>{/if}
        {#if asks}<p class="says"><b>{w.asked}</b> <a href={to('inbox')}>{w.toInbox}</a></p>{:else if refused}<p class="says">{w.refused(refused.at)}</p>{/if}
        {#if p.first_plan}<p class="says" data-testid="no-plan">{w.noPlan[p.first_plan.is]?.(p.first_plan)}</p>{/if}
        </div>
      {/snippet}
    </Hero>
  </div>

  {#if !bare}
  <Panel title={s ? w.sprint(s.until) : w.sprintNone} state={s ? w.sprintPace(ahead) : ''} tone={ahead < 0 ? 'late' : 'good'} data-testid="sprint">
    {#if s}<SprintLine sprint={s} {now} label={w.sprintLine(s, p.unit)} /><p>{w.sprintOf(s, p.unit)}</p>
    {:else}<p>{p.velocity?.days ? w.sprintOff : w.sprintWhy}</p>{/if}
  </Panel>

  <Velocity {p} />

  <Panel title={w.shrinks} state={!week || (!week.done && !week.came && !week.left) ? '' : smaller ? w.yes : tooEarly ? w.tooEarly : w.no} tone={smaller ? 'good' : !tooEarly && week?.left > 0 ? 'bad' : ''} data-testid="shrinks">
    {#if days.length}<Columns label={w.daysLine} of={w.day} rows={days} series={[['done', w.kindsOf.done], ['came', w.kindsOf.came]]} />{/if}
    {#if week}<p>{week.done || week.came ? w.week(week, p.unit) : w.still}</p>{/if}
  </Panel>

  <Panel title={w.cameAfter} state={p.came ? w.count(p.came.came, p.unit) : ''} data-testid="came">
    {#if p.came}
      {#if kinds.length}<Bars label={w.cameKinds} bars={kinds} />{:else}<p>{w.cameNone}</p>{/if}
      {#if stand[0]}<p>{w.planWas(stand[0], p.unit)}</p>{/if}
    {:else}<p>{w.cameWaits}</p>{/if}
  </Panel>
  {/if}
</div>

{#if !bare}
<section class="finished" aria-labelledby="home-finished" data-testid="finished">
  <h2 id="home-finished">{named}{#if many}{' '}<small>{w.inTickets(many)}</small>{/if}</h2>
  {#if done.length}
    <Rows>
      {#each done.slice(0, shown) as f (f.number)}
        <Row title={`#${f.number} ${f.title}`} more={[w.count(f.points, 'points'), f.by ? calledOf(f.by) : '', whenWas(f.at, now, true)].filter(Boolean).join(', ')} {...ticketLink(f, p.name) ?? {}}>
          {#snippet lead()}<KindSign kind={f.kind} />{/snippet}
        </Row>
      {/each}
    </Rows>
    {#if done.length > shown}<Button data-leads onclick={() => (shown += 24)}>{w.more(Math.min(24, done.length - shown))}</Button>
    {:else if many > done.length}<p class="soft">{w.moreNot(many - done.length)}</p>{/if}
  {:else}<p class="soft">{w.finishedNone}</p>{/if}
</section>
{/if}

<style>
  .panels { display: grid; grid-template-columns: repeat(12, minmax(0, 1fr)); gap: var(--s4); }
  /* The burn-down at the left as high as the sprint and the velocity beside it. */
  .panels > .large { grid-column: span 7; grid-row: span 2; min-width: 0; padding: var(--s4) var(--s5); border-radius: 18px; background: var(--tint); }
  .panels > .large ~ :global(*) { grid-column: span 5; }
  @media (min-width: 1081px) { .panels > .large ~ :global([data-testid='shrinks']) { grid-column: span 7; } }
  @media (min-width: 1081px) { .young > .large { grid-row: span 4; } .young > .large ~ :global([data-testid='shrinks']) { grid-column: span 5; } }
  @media (max-width: 1080px) { .panels > .large ~ :global(*) { grid-column: span 6; } .panels > .large { grid-column: 1 / -1; grid-row: auto; } }
  @media (max-width: 720px) { .panels > .large ~ :global(*) { grid-column: 1 / -1; } .panels > .large { padding: var(--s4); } }
  .panels.bare > .large { grid-column: 1 / -1; padding: 0; background: none; }
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2) var(--s4); margin-bottom: var(--s2); }
  .head :global(fieldset) { background: var(--line); }
  @media (max-width: 720px) { .head { flex-direction: column; align-items: flex-start; } } /* so high as well while there is no end to speak of */
  .hides { visibility: hidden; }
  .good { color: var(--good); }
  .late { color: var(--warn); }
  .bad { color: var(--red); }
  .legend { display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin: var(--s2) 0; padding: 0; list-style: none; font-size: var(--small); color: var(--soft); }
  .legend li { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
  .legend b { color: var(--ink); }
  .legend i { width: 20px; height: 0; border-top: 3px solid var(--burn, var(--ink)); }
  .legend .likely { border-top-style: dotted; }
  .legend .first { border-top: 1.5px solid var(--soft); }
  .legend .new { border-top: 2px dashed var(--ink); }
  .legend .all { border-top: 2px solid var(--ink); }
  .legend .span { width: 14px; height: 14px; border: 0; background: color-mix(in srgb, var(--burn, var(--ink)) 25%, transparent); }
  .says { max-width: 70ch; margin-top: var(--s1); font-size: var(--small); }
  .finished { margin-top: var(--s5); }
  h2 { font-size: var(--name); }
  h2 small { font-size: var(--small); font-weight: var(--w-text); color: var(--soft); }
  .soft { color: var(--soft); font-size: var(--small); }
</style>
