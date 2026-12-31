<!--
  SprintSheet: one sprint that is over, as six questions (docs/adr/0035, 25). Agenity answers five of them, and whoever leads
  the last one. The person may read it or not: nothing waits for that.

    sprint     lib/sprints.js
    course     lib/course.js
    unit       "point" or "ticket"
    title      (number): what a ticket is called
    onticket   (number): show this ticket
    onclose
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { momentAt, stoodAt } from '../../lib/course.js';
  import { w as words } from '../../words/index.js';

  let { sprint: s, course, unit, title, onticket, onclose } = $props();
  const w = words.sprint;

  const last = $derived(momentAt(course, s.until));
  const proven = (n) => { const t = course.byNumber.get(n); return !!t && stoodAt(t, last)?.place === 'proven'; };
  const short = $derived(s.kept < s.promise || s.back.length > 0);
</script>

{#snippet tickets(numbers, marks)}
  {#if numbers.length}
    <ul role="list">{#each numbers as n (n)}<li><Button quiet onclick={() => onticket(n)}>{title(n)}</Button>{#if marks}<span>{proven(n) ? w.where.proven : w.where[stoodAt(course.byNumber.get(n), last)?.place ?? '']}</span>{/if}</li>{/each}</ul>
  {/if}
{/snippet}

<Sheet title={w.over(w.span(s, Date.now()))} kicker={w.brought(s, unit)} {onclose} data-testid="sprint-sheet">
  <h3>{w.reached}</h3>
  <p>{s.goal ? w.goalIs(title(s.goal), proven(s.goal)) : w.noGoal}</p>
  <h3>{w.keptWhat}</h3>
  <p>{w.keptSays(s, unit)}</p>
  {@render tickets(s.promised, true)}
  {#if s.promised.length}
    <h3>{w.between}</h3>
    <p>{s.added.length ? w.betweenSays(s, unit) : w.nothingBetween}</p>
    {@render tickets(s.added, true)}
  {/if}
  <h3>{w.returned}</h3>
  <p>{s.back.length ? w.backSays(s, unit) : w.nothingBack}</p>
  {@render tickets(s.back, false)}
  {#if s.promised.length}
    <h3>{w.heldUp}</h3>
    <p>{w.heldSays(s, words.state.long)}</p>
  {/if}
  <h3>{w.another}</h3>
  <p>{s.change ? w.change : s.reviewed ? w.noChange : short ? w.notSaid : w.noNeed}</p>
  {#if s.change}{@render tickets([s.change], false)}{/if}
</Sheet>

<style>
  h3 { margin: var(--s4) 0 2px; font-size: var(--name); font-weight: var(--w-strong); line-height: var(--l-head); }
  h3:first-child { margin-top: 0; }
  p { margin: 0; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); }
  li span { font-size: var(--small); color: var(--soft); }
</style>
