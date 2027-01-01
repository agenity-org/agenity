<!--
  ScoreSheet: one score of a project: the rule in a sentence, its way, each number of which it is made with the scale of that, and the tickets behind
  it (docs/adr/0047). It has an address of its own, #/score/security, and shows the moment that the page shows. Only now it knows the tickets.

    team       the project
    axis       one of lib/scores.js, AXES
    title      what the project is called
    onticket   (number): show this ticket
    onclose
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import Course from './Course.svelte';
  import Found from './Found.svelte';
  import { askAgain, courseOf, follow } from '../../lib/courses.svelte.js';
  import { unitOf } from '../../lib/course.js';
  import { seen } from '../../lib/moment.svelte.js';
  import { changesOf, fewOf, scoresAt, wayOf } from '../../lib/scores.js';
  import { w as words } from '../../words/index.js';

  let { team, axis, title, onticket, onclose } = $props();
  const w = words.scores, FEW = 6;

  $effect(() => follow(team));
  let now = $state(Date.now());
  $effect(() => { const clock = setInterval(() => (now = Date.now()), 60_000); return () => clearInterval(clock); });
  const known = $derived(courseOf(team)), course = $derived(known?.course), scores = $derived(course?.scores);
  const at = $derived(seen()), is = $derived(scoresAt(scores, at)), unit = $derived(course ? unitOf(course) : 'ticket');
  const a = $derived(is?.axes.find((a) => a.axis === axis)), rule = $derived(is?.rule.axes.find((r) => r.axis === axis));
  const way = $derived(is ? wayOf(scores, axis, at, now) : []), changes = $derived(is ? changesOf(scores, axis, at) : []);
  const counted = $derived(rule?.parts.filter((r) => r.weight) ?? []); // the others explain the number and have none themselves
  const before = $derived(way.length > 1 ? way[Math.max(0, way.length - 8)] : null);
  const gap = $derived(a?.score === null ? a.parts.find((p) => p.part === a.gap) ?? a.parts.find((p) => p.why) : null);
  let all = $state({}); // the parts of which all tickets are shown
  const called = (n) => course.byNumber.get(n)?.title || w.ticket(n);
</script>

<Sheet title={w.axis[axis] ?? w.title} kicker={w.of(title)} {onclose} data-testid="score-sheet">
  {#if !w.axis[axis]}<p>{w.noSuch}</p>
  {:else if !course}
    {#if known?.failed}<Trouble title={words.home.numbers.failed} why={known.failed} onagain={() => askAgain(team)} />{:else}<Waiting what={words.home.numbers.what} rows={4} />{/if}
  {:else if !a}<p>{!at || !scores ? w.none : w.early}</p>
  {:else}
    <p class="is">{#if a.score === null}<b class="gap">{w.gap}</b>{:else}<b>{a.score}</b> <span>{w.ofAll}{#if fewOf(a) !== null}, {w.few(fewOf(a))}{/if}</span>{/if}</p>
    <p class="soft">{#if is.day}{w.then(is.day.begins)}{' '}{/if}{#if before}{w.wasWeek(before.score, way.length - 1 - way.indexOf(before))}{/if}</p>
    {#if gap}<p>{w.gapWhy(w.part(gap.part), w.why(gap), counted.length > 1 ? rule.enough : 0)}</p>{/if}
    {#if a.held}<p><b>{w.held(a.held, rule.hold)}.</b></p>{/if}
    <p>{w.rule[axis]}{#if rule.hold}{' '}{w.hold(rule.hold)}{/if}</p>
    <p class="soft">{w.not[axis]}</p>

    <h3>{w.course}</h3>
    {#if way.length > 1}
      <Course {way} from={way[0].day} until={way.at(-1).at} {changes} label={w.courseLabel(w.axis[axis], way[0].day, way.at(-1).day)} />
      {#each changes as c (c.day)}<p class="soft">{w.changed(c)}</p>{/each}
    {:else}<p class="soft">{w.oneDay}</p>{/if}

    <h3>{w.made}</h3>
    <ul role="list">
      {#each a.parts as p, i (p.part)}
        {@const r = rule.parts[i]}
        <li data-testid={`part-${p.part}`}>
          <div class="line"><h4>{w.part(p.part)}</h4>{#if !r.weight}{:else if p.score === null}<span class="none">{w.gap}</span>{:else}<b class="score">{p.score}</b>{/if}</div>
          <p>{p.score === null ? w.why(p, !!is.day) : w.is(p, is.rule, unit)}</p>
          {#if p.score !== null && r.weight}<div class="track" aria-hidden="true"><i style:width={`${p.score}%`}></i></div>{/if}
          <p class="soft">{w.weight(r.weight)}.{#if r.weight}{' '}{w.scale(r)}{/if}{#if p.at}{' '}{w.counted(p.tool, p.at)}{#if /^\d{4}-\d\d-\d\d$/.test(p.data ?? '')}{' '}{w.data(p.data)}{/if}{/if}</p>
          {#if p.many}
            <h5>{w.behind(p.part)}</h5>
            <ul role="list" class="tickets">
              {#each p.tickets.slice(0, all[p.part] ? undefined : FEW) as n (n)}<li><Button quiet onclick={() => onticket(n)}>{called(n)}</Button><span>#{n}{#if p.doing.includes(n)}, {w.works}{/if}</span></li>{/each}
            </ul>
            {#if p.tickets.length > FEW && !all[p.part]}<Button onclick={() => (all = { ...all, [p.part]: true })}>{w.all(p.tickets.length)}</Button>{/if}
            {#if p.many > p.tickets.length && all[p.part]}<p class="soft">{w.andMore(p.many - p.tickets.length)}</p>{/if}
          {/if}
        </li>
      {/each}
    </ul>
    {#if is.day}<p class="soft">{w.onlyNow}</p>
    {:else if axis === 'security'}<Found {team} counted={Math.max(...a.parts.map((p) => p.at ?? 0))} {onticket} />
    {:else if axis === 'code'}<p class="soft">{w.noFiles}</p>{/if}

    {#if way.length > 1}
      <details>
        <summary>{w.table}</summary>
        <div class="wide"><table>
          <thead><tr><th scope="col">{w.day}</th><th scope="col" class="n">{w.axis[axis]}</th>{#each counted as r (r.part)}<th scope="col" class="n">{w.part(r.part)}</th>{/each}</tr></thead>
          <tbody>{#each way.toReversed() as d (d.at)}<tr><th scope="row">{d.isNow ? w.now : w.dayIs(d.day)}</th><td class="n">{d.score ?? w.noScore}</td>{#each counted as r (r.part)}{@const p = d.parts.find((p) => p.part === r.part)}<td class="n">{p?.score ?? w.noScore}</td>{/each}</tr>{/each}</tbody>
        </table></div>
      </details>
    {/if}
    <p class="soft">{w.rules(is.rule.version)}</p>
  {/if}
</Sheet>

<style>
  p { margin: 0 0 var(--s2); }
  .is { display: flex; align-items: baseline; gap: var(--s2); margin: 0; }
  .is b { font-size: var(--display); font-weight: var(--w-head); line-height: 1; font-variant-numeric: tabular-nums; }
  .is .gap { font-size: var(--title); line-height: var(--l-head); }
  .soft, .none, .tickets span { font-size: var(--small); color: var(--soft); }
  h3 { margin: var(--s5) 0 var(--s2); font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  h4 { margin: 0; font-size: var(--name); font-weight: var(--w-strong); }
  h5 { margin: var(--s2) 0 0; font-size: var(--small); font-weight: var(--w-strong); }
  ul { list-style: none; margin: 0; padding: 0; }
  ul > li { padding: var(--s3) 0; border-top: 1px solid var(--line); }
  .line { display: flex; align-items: baseline; justify-content: space-between; gap: var(--s3); }
  .score { font-size: var(--name); font-variant-numeric: tabular-nums; }
  li p { margin-bottom: var(--s1); }
  .track { height: 8px; margin-bottom: var(--s1); background: var(--tint); box-shadow: inset 0 0 0 1px var(--line); }
  i { display: block; height: 100%; background: var(--ink); }
  .tickets li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); padding: 0; border: 0; }
  summary { min-height: var(--size-tap); align-content: center; font-size: var(--small); cursor: pointer; }
  .wide { overflow-x: auto; margin-bottom: var(--s3); }
  table { border-collapse: collapse; font-size: var(--small); }
  th, td { padding: var(--s1) var(--s4) var(--s1) 0; border-bottom: 1px solid var(--line); text-align: start; vertical-align: bottom; font-weight: var(--w-text); }
  tbody th { white-space: nowrap; }
  thead th { min-width: 5.5rem; font-weight: var(--w-strong); }
  .n { text-align: end; font-variant-numeric: tabular-nums; }
  @media (forced-colors: active) { i { background: CanvasText; } .track { border: 1px solid; } }
</style>
