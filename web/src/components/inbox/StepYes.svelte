<!--
  StepYes: what else there is to say to a step with a key than the yes and the no to this one run (docs/adr/0059, 5): a yes from now on within limits, and a
  no with its reason. The yes goes out with the step and the item as they are shown here, so it counts for nothing else.

    is        the item
    of        GET /api/v1/steps/runs/<id>
    onno      (text) a no with this reason
    onsent    the yes has gone out
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import SayBox from '../../parts/SayBox.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { is, of, onno = () => {}, onsent = () => {} } = $props();
  const t = w.steps;
  let opens = $state(''), why = $state(''), wrong = $state(''), busy = $state(false), limits = $state({ a_day: 5, from: 8, to: 18 });
  const run = $derived(of.run), called = (v) => v.about || v.name;
  // What a yes from now on is about, as Standing.Choices of internal/steps, and what stays free.
  const choices = $derived((of.step?.values || []).filter((v) => v.kind === 'number' || (v.kind === 'list' && v.of.length > 1)).map((v) => (v.kind === 'number' ? `${called(v)} ${run.values[v.name]}` : run.values[v.name])));
  const free = $derived((of.step?.values || []).filter((v) => v.kind === 'version').map(called));

  async function yes() {
    busy = true; wrong = '';
    try {
      await ask(`/steps/runs/${encodeURIComponent(run.id)}/yes`, 'POST', { sum: run.sum, shown: is.shown, from: { a_day: Number(limits.a_day), from: Number(limits.from), to: Number(limits.to), zone: Intl.DateTimeFormat().resolvedOptions().timeZone } });
      onsent();
    } catch (e) { wrong = e.message; }
    busy = false;
  }
  const opened = (what) => { opens = opens === what ? '' : what; };
</script>

<div class="acts">
  <Button aria-expanded={opens === 'from'} onclick={() => opened('from')}>{t.yesFrom}</Button>
  <Button aria-expanded={opens === 'no'} onclick={() => opened('no')}>{t.no}</Button>
</div>
{#if opens === 'from'}
  <div class="more" data-testid="step-limits">
    <p>{t.limits(choices, run.commit, free)}</p>
    <div class="three">
      <Field label={t.aDay}><input type="number" min="1" max="100" inputmode="numeric" bind:value={limits.a_day} /></Field>
      <Field label={t.from}><input type="number" min="0" max="24" inputmode="numeric" bind:value={limits.from} /></Field>
      <Field label={t.to}><input type="number" min="0" max="24" inputmode="numeric" bind:value={limits.to} /></Field>
    </div>
    <p>{t.allDay}</p>
    <div><Button {busy} onclick={yes}>{t.yesLimits}</Button></div>
  </div>
{:else if opens === 'no'}
  <SayBox bind:value={why} label={t.whyNot} placeholder={t.whyNot} onsend={(text) => onno(text.trim())} testid="why-not" />
{/if}
{#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}

<style>
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .more { display: grid; gap: var(--s3); }
  .three { display: grid; grid-template-columns: repeat(auto-fit, minmax(7rem, 1fr)); gap: var(--s2); }
  .three :global(.field + .field) { margin-top: 0; }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
</style>
