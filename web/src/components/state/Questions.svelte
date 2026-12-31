<!--
  Questions: the state of a project, as answers to what a person asks. Each is a sentence with its picture, and leads to
  the tickets behind it. How far it is stands above it (Hero). What is in work while nobody works on it comes first.
  All numbers are looked up in the course (lib/course.js, docs/adr/0037), for now or for the moment that the page shows.

    team
    onticket   (number): show this ticket
    onagent    (name): show this agent
    agents     what each of them used, from GET /api/v1/teams/{name}/progress
    checks     what stands under the question whether it is good
-->
<script>
  import Bars from './Bars.svelte';
  import Button from '../../parts/Button.svelte';
  import Chart from '../project/Chart.svelte';
  import Ends from './Ends.svelte';
  import Flow from './Flow.svelte';
  import Lanes from './Lanes.svelte';
  import { untrack } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { calledOf, forYou } from '../../lib/chats.svelte.js';
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { begunOf, daysAt, lanesOf, linesAt, momentAt, provenOf, tallyAt, ticketsAt, unitOf } from '../../lib/course.js';
  import { costs } from '../../lib/progress.js';
  import { moves, seen } from '../../lib/moment.svelte.js';
  import { w as words } from '../../words/index.js';

  let { team, onticket, onagent, agents = [], checks: rounds } = $props();
  const w = words.state;
  const FEW = 6, SQUARES = 40, HOUR = 3_600_000, WEEK = 168 * HOUR;

  $effect(() => follow(team));
  const course = $derived(courseOf(team)?.course);
  let now = $state(Date.now());
  $effect(() => { const clock = setInterval(() => (now = Date.now()), 20_000); return () => clearInterval(clock); });
  // While a hand draws through the past these answers follow ten times a second, and the picture above with every movement.
  let at = $state(untrack(seen)), followed = 0;
  $effect(() => {
    const to = seen(), early = moves() ? followed + 100 - performance.now() : 0;
    const follows = () => { followed = performance.now(); at = to; };
    if (early <= 0) { follows(); return; }
    const later = setTimeout(follows, early); // where the hand rests is reached too
    return () => clearTimeout(later);
  });
  const place = $derived(course ? momentAt(course, at) : -1), t = $derived(at || now);
  const lines = $derived(course ? linesAt(course, place) : null), unit = $derived(course ? unitOf(course) : 'ticket');
  const there = $derived(course ? ticketsAt(course, place) : []);
  const title = (k) => k.title || `Ticket ${k.number}`;

  // What stands still: all that is begun, the oldest first; before that what nobody works on, and before all what waits for the person.
  const alone = $derived(new Map(at || !course ? [] : course.alone.map((a) => [a.ticket, a])));
  const begun = $derived.by(() => {
    const first = (k) => { const a = alone.get(k.number); return a?.needs ? 2 : a ? 1 : 0; };
    return begunOf(course, there).map((k) => ({ ...k, age: Math.max(0, t - k.begins) })).sort((a, b) => first(b) - first(a) || b.age - a.age);
  });
  let all = $state(false);
  const usual = $derived((lines?.usual ?? 0) * 1000);
  const shown = $derived((all ? begun : begun.slice(0, Math.max(FEW, alone.size))).map((k) => {
    const a = alone.get(k.number);
    return {
      id: k.number, name: title(k), value: k.age, says: w.long(k.age), needs: a?.needs, show: a && !['waits', 'gone', 'nobody'].includes(a.why) ? a.who : '', onclick: () => onticket(k.number),
      more: [a ? w.why({ ...a, who: calledOf(a.who), for: calledOf(a.for) }, now) : w.hasIt(calledOf(k.name), w.size(k)), k.place === 'review' ? w.handedInNow : k.place === 'built' ? w.waitsForProof : '', usual && k.age > usual ? w.tooLong : '', k.back ? w.back(k.back) : ''].filter(Boolean).join(' '),
    };
  }));

  // How fast it goes: what each day proved, by the clock of the person.
  const days = $derived(course ? daysAt(course, at) : []);
  const marks = $derived(days.map((d, i) => { const value = d.proven - (days[i - 1]?.proven ?? 0); return { at: d.at, value, says: (value < 0 ? w.lostOn : w.provenOn)(w.day(d.at)) }; }));

  // Is it good: each proven ticket in the order of its proof, and how the pushes went through the checks.
  const proven = $derived(course ? provenOf(course, there, place).slice(-SQUARES) : []);
  const named = (sums, from) => Object.entries(sums).filter(([name, n]) => n && name.startsWith(from)).map(([name, n]) => [name.slice(from.length), n]).sort((a, b) => b[1] - a[1]);
  const checks = $derived(course ? tallyAt(course.checks, at) : {});
  const stops = $derived(named(checks, 'red.').map(([name, n]) => ({ id: name, name: w.step(name), value: n, says: w.number(n) })));

  // What it costs, in tokens.
  const cost = $derived(course ? tallyAt(course.cost, at) : {});
  const used = $derived((cost.proven ?? 0) + (cost.open ?? 0) + (cost.dropped ?? 0) + (cost.none ?? 0));
  const models = $derived(named(cost, 'model.').filter(([name]) => cost[`points.${name}`]).map(([name, n]) => {
    const points = cost[`points.${name}`];
    return { id: name, name: w.model(name, course.models), value: n / points, says: w.tokens(n / points), more: w.points(points, unit) };
  }).sort((a, b) => a.value - b.value));
  const uses = $derived(named(cost, 'activity.').map(([name, n]) => ({ id: name, name: w.activity(name), value: n, says: w.tokens(n) })));

  const money = $derived(at ? '' : w.money(costs(agents, lines?.proven ?? 0), unit)); // of an earlier moment nobody knows it

  // Who had what in work, and how long the proven tickets took.
  const since = $derived(course?.many ? Math.max(course.at[0], t - WEEK) : 0);
  const lanes = $derived(course ? lanesOf(course, since, t) : []);
  const took = $derived(course ? tallyAt(course.took, at) : {});
  const handed = $derived(named(took, 'handed.'));
  const timed = $derived(w.spans.reduce((n, [s]) => n + (took[`within.${s}`] ?? 0), 0));
  const spans = $derived.by(() => {
    const all = w.spans.map(([s, name]) => ({ id: s, name, value: took[`within.${s}`] ?? 0 })).map((b) => ({ ...b, says: w.number(b.value) }));
    return all.slice(all.findIndex((b) => b.value), all.findLastIndex((b) => b.value) + 1);
  });
  const sizes = $derived(named(took, 'middle.').map(([size, s]) => ({ id: size, name: w.points(+size, 'point'), value: s, says: w.long(s * 1000), more: w.points(took[`size.${size}`], 'ticket') })).sort((a, b) => a.id - b.id));

  // Does it wait for the person: asked when something may have changed, once the hand that goes through the past rests.
  let waits = $state.raw(null);
  const minute = $derived(Math.floor(now / 60_000));
  $effect(() => {
    minute; forYou(); course;
    const of = team, then = at;
    let over = false;
    const timer = setTimeout(async () => {
      const got = await ask(`/teams/${encodeURIComponent(of)}/waited${then ? `?at=${encodeURIComponent(new Date(then).toISOString())}` : ''}`).catch(() => null);
      if (!over && got) waits = { ...got, of, then };
    }, 200);
    return () => { over = true; clearTimeout(timer); };
  });
  const mine = $derived(waits?.of === team && waits.then === at ? waits : null);
  const asked = $derived((mine?.days ?? []).reduce((n, d) => n + d.asked, 0)), hours = $derived((mine?.days ?? []).reduce((n, d) => n + d.hours, 0));
</script>

{#snippet still()}
  <section aria-labelledby="q-still" data-testid="q-still">
    <h3 id="q-still">{w.still}</h3>
    {#if alone.size}<p class="first">{w.alone(alone.size)}</p>{/if}
    <p>{!begun.length ? w.nothingBegun : usual ? w.usually(lines.half * 1000, usual) : w.notUsual}</p>
    {#if begun.length}
      <Bars label={w.begunLabel} bars={shown} line={usual}>
        {#snippet tail(b)}{#if b.show}<Button onclick={() => onagent(b.show)} data-leads>{w.show(calledOf(b.show))}</Button>{/if}{/snippet}
      </Bars>
    {/if}
    {#if begun.length > shown.length}<Button onclick={() => (all = true)} data-leads>{w.showAll(begun.length)}</Button>{/if}
  </section>
{/snippet}

{#if course?.many && place >= 0}
  <div class="questions" data-testid="questions">
    {#if alone.size}{@render still()}{/if}
    {#if !at && course.when?.ends.length}
      <section aria-labelledby="q-when" data-testid="q-when">
        <h3 id="q-when">{w.whenDone}</h3>
        <p>{w.how(course.when.ends.length)}</p>
        <Ends when={course.when} />
      </section>
    {/if}
    <section aria-labelledby="q-daily" data-testid="q-daily">
      <h3 id="q-daily">{w.daily}</h3>
      <p>{w.dailySays(lines.proven, days.length, unit)}</p>
      {#if marks.length}<Chart label={w.dailyLabel(unit)} {marks} unit={`${unit}s`} />{/if}
      <details>
        <summary>{w.table}</summary>
        <div class="wide"><table>
          <thead><tr>{#each w.tableHead as h, i (h)}<th scope="col" class:n={i}>{h}</th>{/each}</tr></thead>
          <tbody>{#each days as d (d.day)}<tr><th scope="row">{w.day(d.at)} {w.month(d.at)}</th>{#each ['scope', 'proven', 'built', 'left', 'done'] as key (key)}<td class="n">{w.number(d[key])}</td>{/each}</tr>{/each}</tbody>
        </table></div>
      </details>
    </section>
    {#if !alone.size}{@render still()}{/if}
    <section aria-labelledby="q-good" data-testid="q-good">
      <h3 id="q-good">{w.good}</h3>
      <p>{w.right(lines.first, lines.done, SQUARES)}</p>
      {#if proven.length}
        <ul class="squares" role="list" aria-label={w.provenLabel}>
          {#each proven as k (k.number)}<li><button data-leads class:back={k.back} aria-label={[title(k), k.back ? w.cameBack(k.back) : ''].filter(Boolean).join(', ')} title={title(k)} onclick={() => onticket(k.number)}><i></i></button></li>{/each}
        </ul>
      {/if}
      {#if checks.pushes}
        <p class="next">{w.pushes(checks.right, checks.firsts)}{#if stops.length}{' '}{w.stopped}{/if}</p>
        {#if stops.length}<Bars label={w.stoppedLabel} bars={stops} />{/if}
      {/if}
      {#if !at}{@render rounds?.()}{/if}
    </section>
    <section aria-labelledby="q-cost" data-testid="q-cost">
      <h3 id="q-cost">{w.costs}</h3>
      <p>{used ? w.pointCosts(cost, lines.proven, unit) : w.noTokens}</p>
      {#if models.length}<Bars label={w.byModel(unit)} bars={models} />{/if}
      {#if used}
        <p class="next">{w.besides(cost, used)}</p>
        <Bars label={w.usedFor} bars={uses} />
      {/if}
      {#if money}<p class="next">{money}</p>{/if}
    </section>
    {#if mine}
      <section aria-labelledby="q-me" data-testid="q-me">
        <h3 id="q-me">{w.forMe}</h3>
        <p>{w.waitsForMe(mine.open, at)} {asked || hours >= 0.1 ? words.home.waited(mine.days.length, asked, hours) : w.notAsked(mine.days.length)}</p>
        {#if hours >= 0.1}<Bars label={w.waitedLabel} bars={mine.days.map((d) => ({ id: d.day, name: w.day(new Date(`${d.day}T00:00`)), value: d.hours, says: d.hours ? w.long(d.hours * HOUR) : w.nothing }))} />{/if}
      </section>
    {/if}
    <section aria-labelledby="q-pile" data-testid="q-pile">
      <h3 id="q-pile">{w.pile}</h3>
      <p>{w.piles(lines, unit)}</p>
      <Flow {course} {at} {now} {unit} />
    </section>
    <section aria-labelledby="q-who" data-testid="q-who">
      <h3 id="q-who">{w.whoDid}</h3>
      <p>{lanes.length ? w.laneSays(since === course.at[0]) : w.noLanes}{#if handed.length}{' '}{w.handed(handed)}{/if}</p>
      {#if lanes.length}<Lanes {lanes} from={since} to={t} {onticket} />{/if}
    </section>
    {#if timed}
      <section aria-labelledby="q-long" data-testid="q-long">
        <h3 id="q-long">{w.howLong}</h3>
        <p>{w.tookSays(timed, lines.done)}</p>
        <Bars label={w.tookLabel} bars={spans} />
        {#if sizes.length > 1}
          <p class="next">{w.sizesSay(sizes.every((s, i) => !i || s.value > sizes[i - 1].value))}</p>
          <Bars label={w.sizesLabel} bars={sizes} />
        {/if}
      </section>
    {/if}
  </div>
{/if}

<style>
  section { padding: var(--s5) 0; border-top: 1px solid var(--line); }
  .questions section:first-child { padding-top: 0; border-top: 0; }
  h3 { margin: 0 0 var(--s1); font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  p { margin: 0 0 var(--s3); max-width: 64ch; }
  .first { margin-bottom: var(--s1); font-weight: var(--w-strong); font-size: var(--name); }
  .next { margin-top: var(--s4); }
  summary { min-height: var(--size-tap); align-content: center; font-size: var(--small); cursor: pointer; }
  .wide { overflow-x: auto; }
  table { border-collapse: collapse; font-size: var(--small); }
  th, td { padding: var(--s1) var(--s4) var(--s1) 0; border-bottom: 1px solid var(--line); text-align: start; font-weight: var(--w-text); }
  thead th { font-weight: var(--w-strong); }
  .n { text-align: end; font-variant-numeric: tabular-nums; }
  .squares { list-style: none; display: flex; flex-wrap: wrap; margin: 0 -5px; padding: 0; }
  .squares button { display: grid; place-items: center; width: var(--size-tap); height: var(--size-tap); padding: 0; border: 0; background: none; cursor: pointer; }
  .squares i { width: 34px; height: 34px; background: var(--ink); }
  .squares .back i { background: none; border: 3px solid var(--ink); }
  @media (hover: hover) { .squares button:hover i { outline: 2px solid var(--ink); outline-offset: 2px; } }
  @media (forced-colors: active) { .squares i { background: CanvasText; } .squares .back i { background: none; border-color: CanvasText; } }
</style>
