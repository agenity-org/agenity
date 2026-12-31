<!--
  StepRuns: what became of the steps with a key (docs/adr/0059): at the project and at a ticket. What each printed opens below it.

    runs      of GET /api/v1/steps
    steps     of the same, for the way back when one ended badly
    onundo    (step, run) the person wants to take back what a run did; without it nothing is offered
    onchange  something was asked for: look again
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { ask } from '../../lib/setup.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { w } from '../../words/index.js';

  let { runs = [], steps = [], onundo, onchange = () => {} } = $props();
  const t = w.steps, open = ['asked', 'waits', 'makes', 'runs'], bad = ['failed', 'stopped', 'unknown'];
  let logs = $state({}), wrong = $state({});

  const withWhat = (r) => [...Object.entries(r.values || {}).filter(([, v]) => v !== r.commit).map(([, v]) => v), r.commit && r.commit.slice(0, 8)].filter(Boolean).join(', ');
  const undo = (r) => bad.includes(r.state) && r.began && steps.find((s) => s.undoes === r.step);
  async function log(r) {
    try { logs[r.id] = (await ask(`/steps/runs/${r.id}/log`)).log || t.nothing; } catch (e) { logs[r.id] = e.message; }
  }
  async function stop(r) {
    try { await ask(`/steps/runs/${r.id}/stop`, 'POST', {}); await onchange(); } catch (e) { wrong = { [r.id]: e.message }; }
  }
</script>

<ul role="list" data-testid="step-runs">
  {#each runs as r (r.id)}
    <li>
      <div class="line"><b class={r.state}>{t.state[r.state]}</b> <span>{r.step} {withWhat(r)}</span></div>
      <p class="hint">{t.askedBy(r.agent && calledOf(r.agent), r.asked.wall, r.ticket)}</p>
      {#if r.words}<p>{r.words}</p>{/if}
      {#if bad.includes(r.state) && r.last?.length && !logs[r.id]}<pre data-testid="last">{r.last.slice(-3).join('\n')}</pre>{/if}
      {#if r.state === 'runs' || r.state === 'makes'}<Button onclick={() => stop(r)}>{t.stop}</Button>{/if}
      {#if onundo && undo(r)}<Button onclick={() => onundo(undo(r), r)}>{t.undo(undo(r).name)}</Button>{/if}
      {#if wrong[r.id]}<p role="alert" class="wrong">{wrong[r.id]}</p>{/if}
      {#if r.began || !open.includes(r.state) && r.last?.length}
        <details ontoggle={(e) => e.currentTarget.open && log(r)}><summary>{t.log}</summary><pre>{logs[r.id] ?? t.loading}</pre></details>
      {/if}
    </li>
  {/each}
</ul>

<style>
  ul { list-style: none; margin: 0; padding: 0; }
  li { padding: var(--s3) 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
  li:first-child { border-top: 0; }
  p { margin: 0 0 var(--s1); }
  .hint { font-size: var(--small); color: var(--soft); }
  .failed, .stopped, .unknown, .wrong { color: var(--red); }
  summary { min-height: 44px; display: flex; align-items: center; cursor: pointer; text-decoration: underline; }
  pre { margin: 0; padding: var(--s3); max-height: 24rem; overflow: auto; border: 1px solid var(--line); font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
