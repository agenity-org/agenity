<!--
  KeyNew: a person makes a step with a key: from a template, or with a program of their own.

    projects  [{ project, repo }] where they may; with more than one they choose it first, and then it is the project above too
    onsaved
    onclose
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import StepForm from '../project/StepForm.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { stepsAt } from '../../lib/steps.svelte.js';
  import { w } from '../../words/index.js';
  let { projects, onsaved = () => {}, onclose = () => {} } = $props();
  const t = w.steps, at = $derived(projects.length === 1 ? projects[0] : null), steps = stepsAt(() => at?.repo ?? '');
  let form = $state.raw(null); // { step, title, help }
</script>

{#if form}<StepForm draft={{ ...form.step, repo: at.repo }} title={form.title} help={form.help} all={steps.all} {onclose} {onsaved} />
{:else if !at}
  <Sheet title={w.rules.key.where} small {onclose}>
    <ul role="list">{#each projects as one (one.project)}<li><Button href={to('rules', 'keys', 'new', { project: one.project })}>{one.project}</Button></li>{/each}</ul>
  </Sheet>
{:else}
  <Sheet title={t.addWhat} kicker={at.project} {onclose}>
    {#if steps.error}<Trouble title={t.notShown} why={steps.error} onagain={steps.read} />
    {:else if !steps.all}<Waiting what={t.what} />
    {:else}
      <ul role="list">
        {#each steps.all.templates ?? [] as one (one.step.name)}<li><Button onclick={() => { form = { step: one.step, title: one.title, help: one.key }; }}>{one.title}</Button></li>{/each}
        <li><Button onclick={() => { form = { step: { name: '', does: '' }, title: t.own }; }}>{t.own}</Button> <span>{t.ownSays}</span></li>
      </ul>
    {/if}
  </Sheet>
{/if}

<style>
  ul { display: grid; gap: var(--s2); margin: 0; padding: 0; list-style: none; }
  span { color: var(--soft); font-size: var(--small); }
</style>
