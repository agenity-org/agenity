<!--
  Sprints: what the sprint that runs promises and has kept, and what the last ones brought (docs/adr/0035, 20 to 26). A
  sprint is a stretch of the clock and nothing waits for it, so there is nothing here that a person has to do. How long
  one lasts, or that there are none, is a limit (docs/adr/0080), and what was measured here about it is said below.

    course     lib/course.js
    team
    at         the moment that is shown, 0 for now
    there      the tickets as they stood then (ticketsAt)
    unit       "point" or "ticket"
    onticket   (number): show this ticket
-->
<script>
  import Bars from './Bars.svelte';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import SprintSheet from './SprintSheet.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { ended, runs } from '../../lib/sprints.js';
  import { w as words } from '../../words/index.js';

  let { course, team, at, there, unit, onticket } = $props();
  const w = words.sprint;
  const FEW = 6;

  const is = $derived(course.sprints), one = $derived(is.off ? undefined : runs(is, at)), over = $derived(ended(is, at));
  const stands = $derived(new Map(there.map((t) => [t.number, t])));
  const open = $derived(there.filter((t) => !t.own && !['proven', 'parked'].includes(t.place)).length);
  const title = (n) => course.byNumber.get(n)?.title || `Ticket ${n}`;
  const mine = $derived(one ? [...one.promised].sort((a, b) => (b === one.goal) - (a === one.goal)) : []); // the goal first

  let all = $state(false), many = $state(false), read = $state.raw(null);
  const bars = $derived((many ? over : over.slice(0, FEW)).map((s) => ({
    id: s.from, name: w.span(s, Date.now()), value: s.proven, says: w.brought(s, unit), more: w.result(s, unit), parts: w.kinds.map(([kind]) => [kind, s[kind]]), onclick: () => (read = s),
  })));
</script>

<section aria-labelledby="q-sprint" data-testid="q-sprint">
  <div class="line"><h3 id="q-sprint">{w.title}</h3>{#if !at}<Button href={to('rules', 'limits', 'sprint-hours', { project: team })} data-leads>{is.off ? w.switchOn : w.choose}</Button>{/if}</div>
  {#if one}
    <p>{one.promise ? w.running(one, unit) : w.first(one, unit)} {w.nothingWaits}</p>
    {#if mine.length}
      <Rows label={w.promised}>
        {#each all ? mine : mine.slice(0, FEW) as n (n)}
          <Row title={title(n)} more={n === one.goal ? `${w.goal} · ${w.where[stands.get(n)?.place ?? '']}` : w.where[stands.get(n)?.place ?? '']} onclick={() => onticket(n)} />
        {/each}
      </Rows>
      {#if !all && mine.length > FEW}<Button onclick={() => (all = true)} data-leads>{w.more(mine.length)}</Button>{/if}
    {/if}
    {#if one.added.length || one.back.length}<p class="next">{[w.cameIn(one, unit), w.cameBack(one, unit)].filter(Boolean).join(' ')}</p>{/if}
  {:else}
    <p>{at ? (over.length ? '' : w.noneEnded) : is.off ? w.off : w.none(open)}</p>
  {/if}
  {#if over.length}
    <h4>{w.past}</h4>
    {#if course.onceSince > over.at(-1).from}<p>{words.once.since(course.onceSince)}</p>{/if}
    <Bars label={w.past} {bars} kinds={w.kinds} />
    {#if !many && over.length > FEW}<Button onclick={() => (many = true)} data-leads>{w.more(over.length)}</Button>{/if}
  {/if}
  {#if !at}<p class="next">{is.fits ? w.fits(is.fits) : w.notMeasured}</p>{/if}
</section>

{#if read}<SprintSheet sprint={read} {course} {unit} {title} onticket={(n) => { read = null; onticket(n); }} onclose={() => (read = null)} />{/if}

<style>
  section { padding: var(--s5) 0; border-top: 1px solid var(--line); }
  .line { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2); margin-bottom: var(--s1); }
  h3 { margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  h4 { margin: var(--s4) 0 var(--s1); font-size: var(--name); font-weight: var(--w-strong); }
  p { margin: 0 0 var(--s3); max-width: 64ch; }
  .next { margin-top: var(--s3); }
</style>
