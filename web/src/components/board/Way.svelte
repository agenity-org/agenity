<!--
  Way: the eight steps of a ticket in its sheet, each with what happened there (docs/adr/0082). What is red, what waits for the person and the step that somebody has
  tapped stand open, and Security as long as the ticket is on its way. Nothing stands here that nobody has measured or seen.

    sheet      see board.Sheet of the daemon, with the newest round of its checks
    step       the one that the address names, '' for none
    tries      the commands that a box runs now for it, see lib/crew.svelte.js
    by         (who) as words
    may        this person may order work here
    onchange   something was asked for: look again
-->
<script>
  import { tick, untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import { standsAt } from '../../lib/backlog.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import w from '../../words/board.js';
  import { w as words } from '../../words/index.js';
  import Checks from '../project/Checks.svelte';
  import Tries from '../Tries.svelte';
  import SecondReader from './SecondReader.svelte';
  import StepSign from './StepSign.svelte';

  let { sheet, step = '', tries = [], by = () => '', may = false, onchange = () => {} } = $props();
  const MARKS = { work: ['work', 'review', 'returned'], checked: ['checked', 'checks_failed'], safe: ['safe', 'unsafe', 'unseen'], read: ['read'], merged: ['merged'], tried: ['tried', 'try_failed'], proven: ['built', 'proven'], rolled_out: ['rolled_out', 'taken_back'] };
  const ENDS = { work: 'review' }; // what says that a step is done, where that is not its own name
  const scores = words.scores, at = (iso) => iso && w.when(new Date(iso));
  const way = $derived(standsAt(sheet.card, sheet.steps).map((s) => ({ ...s, marks: sheet.way.filter((m) => MARKS[s.step].includes(m.step)) })));
  const looked = $derived(sheet.looked ?? []), found = $derived(looked.every((m) => m.state === 'measured') ? looked.reduce((n, m) => n + m.value, 0) : undefined);
  /** A round that security has stopped has its words there, and not at the checks, which did not begin. */
  const roundAt = $derived(sheet.round && (sheet.round.step === 'safe' && sheet.round.state !== 'green' ? 'safe' : 'checked'));
  const second = $derived(sheet.second_reader), reading = $derived(second?.now);
  const fact = ({ step, is, marks }) => (is === 'lacks' ? w.noStep[step] : step === 'read' && reading && is === 'runs' ? w.second.by(calledOf(reading.by)) : step === 'read' && is === 'failed' ? w.second.givenBack : step === 'safe' && ['passed', 'failed'].includes(is) && looked.length && found !== undefined ? w.foundIn(found) : (is === 'passed' && at(marks.findLast((m) => m.step === (ENDS[step] ?? step))?.at)) || w.stepIs[is]);

  let opened = $state({}), rows = $state({});
  const open = ({ step: its, is }) => opened[its] ?? (its === step || ['failed', 'asks'].includes(is) || (its === 'tried' && tries.length > 0) || (its === 'safe' && looked.length > 0 && sheet.card.column !== 'proven'));
  // Who came by a step sees it, also when the sheet is open already.
  $effect(() => {
    const it = rows[step];
    if (it) untrack(async () => { opened[step] = true; await tick(); it.scrollIntoView({ block: 'center' }); it.querySelector('summary').focus({ preventScroll: true }); });
  });
</script>

<div data-testid="way">
  {#each way as s (s.step)}
    {#snippet head()}<StepSign is={s.is} /><b>{w.stepShort[s.step]}</b><span class="fact" class:bad={s.is === 'failed'} class:ask={s.is === 'asks'}>{fact(s)}</span>{/snippet}
    {#if s.is === 'lacks'}<p class="row" data-step={s.step}>{@render head()}</p>
    {:else}
      <details data-step={s.step} bind:this={rows[s.step]} open={open(s)} ontoggle={(e) => (opened[s.step] = e.currentTarget.open)}>
        <summary class="row">{@render head()}</summary>
        <div class="in">
          {#if s.step === 'rolled_out' && s.is === 'passed' && sheet.out}<p>{w.outBy(sheet.out)}</p>{#if sheet.out.commit}<p class="soft">{w.outCommit(sheet.out.commit.slice(0, 8))}</p>{/if}
          {:else if s.step === 'read' && second && (reading || !s.marks.length)}<SecondReader {sheet} {may} {onchange} />
          {:else if s.marks.length}<ul>{#each s.marks as m, i (i)}<li><time datetime={m.at}>{at(m.at)}</time> <span>{w.mark(m)}{#if by(m.by)}<span class="soft">, {by(m.by)}</span>{/if}</span></li>{/each}</ul>{/if}
          {#if s.step === 'safe'}{#each looked as m (m.name)}<p><b>{scores.part(m.name)}:</b> {m.state === 'measured' ? scores.is({ part: m.name, n: m.value, of: m.of, by: m.parts }) : scores.why({ why: m.why })}</p>{/each}{/if}
          {#if s.step === 'rolled_out' && w.releaseIs[s.is]}<p>{w.releaseIs[s.is]}</p>{#if s.is === 'asks'}<Button quiet href={to('inbox')}>{words.inbox.title}</Button>{/if}{/if}
          {#if s.step === roundAt}<Checks checks={{ rounds: [sheet.round] }} alone {onchange} />{/if}
          {#if s.step === 'tried'}<Tries {tries} whose />{/if}
          {#if !s.marks.length && !(s.step === 'read' && second) && !(s.step === 'rolled_out' && w.releaseIs[s.is]) && !(s.step === roundAt)}<p class="soft">{w.stepSays[s.step]}</p>{/if}
        </div>
      </details>
    {/if}
  {/each}
</div>

<style>
  div[data-testid] { margin-top: var(--s2); border-bottom: 1px solid var(--line); }
  .row { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); padding: var(--s1) 0; border-top: 1px solid var(--line); list-style: none; }
  summary { cursor: pointer; }
  summary::-webkit-details-marker { display: none; }
  .fact { margin-inline-start: auto; color: var(--soft); font-size: var(--small); text-align: end; }
  .bad { color: var(--warn); font-weight: var(--w-strong); }
  .ask { color: var(--red); font-weight: var(--w-strong); }
  @media (hover: hover) { summary:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  .in { display: grid; justify-items: start; gap: var(--s1); padding: 0 0 var(--s3) calc(28px + var(--s3)); overflow-wrap: anywhere; }
  .in > :global(*) { max-width: 100%; }
  .soft { color: var(--soft); font-size: var(--small); }
  ul { margin: 0; padding: 0; list-style: none; }
  li { padding: 2px 0; font-size: var(--small); }
  time { color: var(--soft); font-variant-numeric: tabular-nums; }
</style>
