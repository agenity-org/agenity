<!--
  StepRuns: what became of the steps with a key (docs/adr/0059): at the project and at a ticket. Each run is one row: what ran, and how it ended. It opens
  what it said and what it printed.

    runs      of GET /api/v1/steps
    steps     of the same, for the way back when one ended badly
    onundo    (step, run) the person wants to take back what a run did; without it nothing is offered
    onchange  something was asked for: look again
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { ask } from '../../lib/setup.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { w } from '../../words/index.js';

  let { runs = [], steps = [], onundo, onchange = () => {} } = $props();
  const t = w.steps, open = ['asked', 'waits', 'makes', 'runs'], bad = ['failed', 'stopped', 'unknown'];
  let logs = $state({}), wrong = $state({}), opened = $state('');

  const withWhat = (r) => [...Object.entries(r.values || {}).filter(([, v]) => v !== r.commit).map(([, v]) => v), r.commit && r.commit.slice(0, 8)].filter(Boolean).join(', ');
  const undo = (r) => bad.includes(r.state) && r.began && steps.find((s) => s.undoes === r.step);
  const printed = (r) => r.began || (!open.includes(r.state) && r.last?.length);
  /** Its second line. Of one that ended badly the last thing that it printed says why. */
  const says = (r, whole) => [t.state[r.state], !whole && ((bad.includes(r.state) && r.last?.at(-1)) || r.words), t.askedBy(r.agent && calledOf(r.agent), r.asked.wall, r.ticket)].filter(Boolean).join(' · ');
  async function log(r) {
    try { logs[r.id] = (await ask(`/steps/runs/${r.id}/log`)).log || t.nothing; } catch (e) { logs[r.id] = e.message; }
  }
  function opens(r) {
    opened = opened === r.id ? '' : r.id;
    if (opened && printed(r)) log(r);
  }
  async function stop(r) {
    try { await ask(`/steps/runs/${r.id}/stop`, 'POST', {}); await onchange(); } catch (e) { wrong = { [r.id]: e.message }; }
  }
</script>

<Rows data-testid="step-runs">
  {#each runs as r (r.id)}
    {@const shows = opened === r.id}{@const back = onundo && undo(r)}{@const stops = ['runs', 'makes'].includes(r.state)}
    {#snippet act()}{#if stops}<Button onclick={() => stop(r)}>{t.stop}</Button>{:else}<Button label={t.undo(back.name)} onclick={() => onundo(back, r)}>{t.undoIt}</Button>{/if}{/snippet}
    <Row title={[r.step, withWhat(r)].filter(Boolean).join(' ')} more={says(r, shows)} wrong={bad.includes(r.state)} clip={!shows} onclick={() => opens(r)} aria-expanded={shows} tail={stops || back ? act : undefined}>
      {#if wrong[r.id]}<p role="alert" class="wrong">{wrong[r.id]}</p>{/if}
      {#if shows}
        {#if r.words}<p>{r.words}</p>{/if}
        {#if printed(r)}<p class="hint">{t.log}</p><pre>{logs[r.id] ?? (r.last?.join('\n') || t.loading)}</pre>{/if}
      {/if}
    </Row>
  {/each}
</Rows>

<style>
  p { margin: 0 0 var(--s1); overflow-wrap: anywhere; }
  .hint { font-size: var(--small); color: var(--soft); }
  .wrong { color: var(--red); }
  pre { margin: 0; padding: var(--s3); max-height: 24rem; overflow: auto; border: 1px solid var(--line); font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
