<!--
  Steps: the steps with a key of this project (docs/adr/0059) where the work is: a person runs one, and sees what ran. Which there are, which agents may
  ask for one and whether anybody is asked before it runs stands under Rules, Keys (docs/adr/0080), and the row of a step leads to it there.

    repo      the address of its repository
    project   its name, '' where it has none
    all       what the daemon says of them, for who binds it
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import StepRun from './StepRun.svelte';
  import StepRuns from './StepRuns.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { stepsAt } from '../../lib/steps.svelte.js';
  import { w } from '../../words/index.js';

  let { repo, project = '', all = $bindable(null) } = $props();
  const t = w.steps, steps = stepsAt(() => repo);
  $effect.pre(() => { all = steps.all; });
  let over = $state.raw(null); // { step, from } that the person runs now
  /** What it does, and whether anybody is asked before it runs. */
  const says = (s) => [s.does, ...(s.standing?.length ? s.standing.map(t.standing) : [s.never ? t.who.never : s.each ? t.who.ask : t.who.goes])].join(' · ');
</script>

<div data-testid="steps">
  <div class="line"><h3>{t.title}</h3><Button href={to('rules', 'keys')}>{t.rules}</Button></div>
  {#if steps.error}<Trouble title={t.notShown} why={steps.error} onagain={steps.read} />{/if}
  {#if !all && !steps.error}<Waiting what={t.what} />
  {:else if all}
    {#if all.off}<p>{all.off}</p>{/if}
    {#if all.proposals.length}<p><a href={to('rules', 'keys')}>{t.toRead(all.proposals.length)}</a></p>{/if}
    {#if all.steps.length}
      <Rows>
        {#each all.steps as s (s.name)}
          {#snippet act()}<Button onclick={() => { over = { step: s }; }} label={t.runWhat(s.name)}>{t.run}</Button>{/snippet}
          <Row title={s.name} more={s.accepted ? says(s) : t.nobodys} wrong={!s.accepted} clip href={to('rules', 'keys', `${s.name}@${project || repo}`)} tail={!all.off && s.accepted ? act : undefined} data-testid="step" />
        {/each}
      </Rows>
    {:else if !all.off && !all.proposals.length}<p>{t.none}</p>{/if}
    {#if all.runs.length}<h4>{t.runs}</h4><StepRuns runs={all.runs.slice(0, 10)} steps={all.steps} onchange={steps.read} onundo={(step, r) => { over = { step, from: r.values }; }} />{/if}
  {/if}
</div>

{#if over}<StepRun {...over} onclose={() => { over = null; }} onran={() => { over = null; steps.read(); }} />{/if}

<style>
  .line { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2); }
  h3 { margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  h4 { margin: var(--s4) 0 0; font-size: var(--text); font-weight: var(--w-head); }
  p { margin: 0 0 var(--s2); max-width: 64ch; overflow-wrap: anywhere; }
  p a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: inherit; }
</style>
