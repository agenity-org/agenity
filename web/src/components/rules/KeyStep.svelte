<!--
  KeyStep: one step with a key, beside the list (docs/adr/0059, 0080): what it does, its program, what ran, and what a person does with it. Or one that an
  agent proposes: then it is to be read first.

    one       its row of GET /api/v1/rules/keys
    offer     it is proposed
    may       this person may change it
    yes       they want to say yes from now on
    onchange  something is different: read the list again
    onsaved   (name) a proposal was accepted
    onclose
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import StepChanges from '../project/StepChanges.svelte';
  import StepForm from '../project/StepForm.svelte';
  import StepRun from '../project/StepRun.svelte';
  import StepRuns from '../project/StepRuns.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { stepsAt } from '../../lib/steps.svelte.js';
  import { w } from '../../words/index.js';
  let { one, offer = false, may = false, yes = $bindable(false), onchange = () => {}, onsaved = () => {}, onclose = () => {} } = $props();
  const t = w.steps, steps = stepsAt(() => one.repo), all = $derived(steps.all);
  const step = $derived(all?.steps.find((s) => s.name === one.name)), proposed = $derived(offer ? all?.proposals.find((s) => s.name === one.name) : null);
  const runs = $derived(all?.runs.filter((r) => r.step === one.name).slice(0, 10) ?? []);
  let over = $state.raw(null), wrong = $state(''), busy = $state(''), reads = $state(false); // over: { what: 'form' | 'run' | 'drop', ... }

  // A program that came from a file of the project: the step keeps what the person has read, also when the file is another one by now.
  let file = $state.raw(null);
  const path = $derived(step?.program?.file ?? ''), other = $derived(file?.path === path && path && file.text !== step.program.text);
  $effect(() => {
    const from = path, repo = one.repo;
    if (from) ask(`/steps/file?${new URLSearchParams({ repo, file: from })}`).then((got) => { file = { ...got, path: from }; }, () => {}); // the step runs all the same
  });

  async function does(what, to, body) {
    if (busy) return false;
    busy = what; wrong = '';
    let is = true;
    try { await ask(to, 'POST', { repo: one.repo, name: one.name, ...body }); over = null; } catch (e) { wrong = e.message; is = false; }
    busy = '';
    onchange();
    steps.read();
    return is;
  }
  const drop = async (proposal) => { if (await does('drop', '/steps/drop', proposal ? { proposal } : {})) onclose(); };

  // A yes from now on is for what is chosen here, and within limits: see Steps.Stands of internal/steps.
  const fixed = $derived((step?.values ?? []).filter((v) => v.kind === 'number' || (v.kind === 'list' && v.of.length > 1)));
  const free = $derived((step?.values ?? []).filter((v) => v.kind === 'version').map((v) => v.about || v.name));
  let choices = $state({}), limits = $state({ a_day: 5, from: 8, to: 18 });
  const chosen = $derived(Object.fromEntries(fixed.map((v) => [v.name, String(choices[v.name] ?? (v.kind === 'list' ? v.of[0] : v.least ?? 0))])));
  const says = $derived(fixed.map((v) => (v.kind === 'number' ? `${v.about || v.name} ${chosen[v.name]}` : chosen[v.name])));
  async function stands(e) {
    e.preventDefault();
    const from = { a_day: Number(limits.a_day), from: Number(limits.from), to: Number(limits.to), zone: Intl.DateTimeFormat().resolvedOptions().timeZone };
    if (await does('yes', '/steps/stands', { sum: all.sums?.[one.name], choices: chosen, from })) yes = false;
  }
</script>

<div class="all" data-testid="key-step">
  {#if wrong && !over}<p class="wrong" role="alert">{wrong}</p>{/if}
  {#if steps.error}<Trouble title={t.notShown} why={steps.error} onagain={steps.read} />
  {:else if !all}<Waiting what={t.what} />
  {:else if offer && proposed}
    <p>{proposed.does}</p>
    <p class="soft">{t.proposes(calledOf(proposed.proposed.agent))}</p>
    {#if proposed.proposed.why}<figure><figcaption>{t.writes(calledOf(proposed.proposed.agent))}</figcaption><blockquote><bdi>{proposed.proposed.why}</bdi></blockquote></figure>{/if}
    {#if step}<StepChanges was={step} is={proposed} {all} />{/if}
    <div class="do"><Button full onclick={() => { over = { what: 'form', step: { ...proposed, never: step?.never }, was: step }; }}>{t.readIt}</Button><Button busy={busy === 'drop'} onclick={() => drop(true)}>{t.notWanted}</Button></div>
  {:else if step && !offer}
    <p>{step.does}</p>
    {#if !step.accepted}<p class="wrong">{t.nobodys}</p>{/if}
    {#each step.standing ?? [] as st, i (i)}<p class="soft">{t.standing(st)}</p>{/each}
    {#if other}<p>{t.otherFile(path)} <Button quiet onclick={() => { over = { what: 'form', step: { ...step, program: { text: file.text, file: path, commit: file.commit } }, was: step }; }}>{t.readNew}</Button></p>{/if}
    {#if yes && one.mine && !step.never}
      <form onsubmit={stands} data-testid="key-yes">
        {#each fixed as v (v.name)}
          <Field label={v.about || v.name}>
            {#if v.kind === 'list'}<select value={chosen[v.name]} onchange={(e) => { choices[v.name] = e.currentTarget.value; }}>{#each v.of as o (o)}<option>{o}</option>{/each}</select>
            {:else}<input type="number" min={v.least} max={v.most} inputmode="numeric" value={chosen[v.name]} oninput={(e) => { choices[v.name] = e.currentTarget.value; }} />{/if}
          </Field>
        {/each}
        <p>{t.limits(says, step.values?.some((v) => v.kind === 'commit'), free)}</p>
        <div class="three">
          <Field label={t.aDay}><input type="number" min="1" max="100" inputmode="numeric" bind:value={limits.a_day} /></Field>
          <Field label={t.from}><input type="number" min="0" max="24" inputmode="numeric" bind:value={limits.from} /></Field>
          <Field label={t.to}><input type="number" min="0" max="24" inputmode="numeric" bind:value={limits.to} /></Field>
        </div>
        <p class="soft">{t.allDay}</p>
        <div class="do"><Button full busy={busy === 'yes'} type="submit" onclick={stands}>{t.yesLimits}</Button><Button onclick={() => { yes = false; }}>{t.stillAsk}</Button></div>
      </form>
    {:else if may || one.mine}
      <div class="do">
        {#if !all.off && one.mine}<Button onclick={() => { over = { what: 'run' }; }}>{t.run}</Button>{/if}
        <Button onclick={() => { over = { what: 'form', step }; }}>{t.change}</Button>
        {#if one.mine && !step.never}<Button onclick={() => { yes = true; }}>{step.each ? t.yesFrom : t.setLimits}</Button>{/if}
        <Button quiet onclick={() => { wrong = ''; over = { what: 'drop' }; }}>{t.drop}</Button>
      </div>
    {/if}
    <Fold title={t.program} says={path} open={reads} onopen={(is) => { reads = is; }}><pre>{step.program?.text}</pre></Fold>
    {#if runs.length}<h3>{t.runs}</h3><StepRuns {runs} steps={all.steps} onchange={steps.read} onundo={(back, r) => { over = { what: 'run', step: back, from: r.values }; }} />{/if}
  {:else}<p>{t.goneNow}</p>{/if}
</div>

{#if over?.what === 'form'}
  <StepForm draft={{ ...over.step, repo: one.repo }} was={over.was} title={one.name} {all} onclose={() => { over = null; }} onsaved={() => { over = null; steps.read(); onchange(); if (offer) onsaved(one.name); }} />
{:else if over?.what === 'run'}
  <StepRun step={over.step ?? step} from={over.from} onclose={() => { over = null; }} onran={() => { over = null; steps.read(); onchange(); }} />
{:else if over?.what === 'drop'}
  <Sheet title={t.dropSure(one.name)} small onclose={() => { over = null; }}>
    {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
    {#snippet actions()}<Button onclick={() => { over = null; }}>{t.keepIt}</Button><Button danger busy={busy === 'drop'} onclick={() => drop(false)}>{t.drop}</Button>{/snippet}
  </Sheet>
{/if}

<style>
  .all, form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); }
  p { margin: 0; overflow-wrap: anywhere; }
  h3 { margin: 0; font-size: var(--text); }
  .soft, figcaption { color: var(--soft); font-size: var(--small); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
  figure { margin: 0; padding-inline-start: var(--s3); border-inline-start: 3px solid var(--line); }
  blockquote { margin: 0; overflow-wrap: anywhere; }
  .do { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); }
  .three { display: grid; grid-template-columns: repeat(auto-fit, minmax(7rem, 1fr)); gap: var(--s2); }
  form :global(.field) { margin-block-start: 0; }
  pre { margin: 0; padding: var(--s3); border-radius: var(--round-s); background: var(--tint); font-family: var(--code); font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
