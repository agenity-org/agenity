<!--
  StepProgram: the program that runs with a key when somebody says yes to it here (docs/adr/0059).

    id        of the run
    of        GET /api/v1/steps/runs/<id>, to bind
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { id, of = $bindable(null) } = $props();
  const t = w.steps;
  let wrong = $state('');
  async function read() {
    wrong = '';
    try { of = await ask(`/steps/runs/${encodeURIComponent(id)}`); } catch (e) { wrong = e.message; }
  }
  $effect(() => { id; read(); });
</script>

{#if wrong}<p class="wrong" role="alert">{t.noProgram} {wrong} <Button quiet onclick={read}>{t.readAgain}</Button></p>
{:else}{#if of && !of.same}<p class="wrong" role="status">{t.changed}</p>{/if}<details data-testid="step-program"><summary>{t.program}</summary><pre>{of ? of.step?.program?.text : t.loading}</pre></details>{/if}

<style>
  summary { display: flex; align-items: center; min-height: var(--size-tap); cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  pre { margin: 0; padding: var(--s3); max-height: 20rem; overflow: auto; border: 1px solid var(--line); border-radius: var(--round); font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
</style>
