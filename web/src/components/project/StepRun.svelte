<!--
  StepRun: a person runs a step with a key themselves (docs/adr/0059). That they press it is their yes.

    step      of GET /api/v1/steps
    from      what it begins with, by the names of its values: of the run that this one takes back
    onclose
    onran     it was asked for
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { step, from = {}, onclose = () => {}, onran = () => {} } = $props();
  const t = w.steps, asked = $derived((step.values || []).filter((v) => v.kind !== 'commit'));
  let values = $state(untrack(() => Object.fromEntries(asked.map((v) => [v.name, from[v.name] ?? (v.kind === 'list' ? v.of[0] : '')]))));
  let busy = $state(false), wrong = $state('');
  async function run() {
    busy = true; wrong = '';
    try {
      await ask('/steps/run', 'POST', { repo: step.repo, name: step.name, values: Object.fromEntries(Object.entries(values).map(([name, v]) => [name, String(v)])) });
      onran();
    } catch (e) { wrong = e.message; }
    busy = false;
  }
</script>

<Sheet title={t.runWhat(step.name)} small {onclose}>
  <p>{step.does}</p>
  {#each asked as v (v.name)}
    <Field label={v.about || v.name}>
      {#if v.kind === 'list'}<select bind:value={values[v.name]}>{#each v.of as one (one)}<option>{one}</option>{/each}</select>
      {:else}<input bind:value={values[v.name]} inputmode={v.kind === 'number' ? 'numeric' : 'text'} autocapitalize="off" spellcheck="false" placeholder={t.kinds[v.kind]} />{/if}
    </Field>
  {/each}
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
  {#snippet actions()}<Button full {busy} onclick={run}>{t.runNow}</Button>{/snippet}
</Sheet>

<style>
  p { margin: 0 0 var(--s2); max-width: 64ch; overflow-wrap: anywhere; }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
</style>
