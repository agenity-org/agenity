<!--
  WsSkills: what good work has, for every agent, and how much more each model is told
  (GET /api/v1/skill-fit, docs/adr/0016). Agenity measures it; a person can choose otherwise.
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Switch from '../../parts/Switch.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { onMount } from 'svelte';
  import { ask } from '../../lib/setup.js';

  let f = $state(null);
  let error = $state('');
  let chosen = $state('');
  let busy = $state(false);
  const key = (m) => `${m.model} ${m.program}`;
  const model = $derived(f?.models.find((m) => key(m) === chosen) ?? f?.models[0] ?? null);
  const runs = $derived(!!f?.trial && !f.trial.failed);
  const practices = $derived(f ? f.skills.filter((s) => !s.everybody) : []);
  const others = $derived(f ? f.skills.filter((s) => s.everybody) : []);

  async function call(...args) {
    try { f = await ask(...args); error = ''; } catch (why) { error = why?.message || String(why); }
  }
  async function act(...args) { busy = true; await call(...args); busy = false; }
  onMount(() => {
    call('/skill-fit');
    const again = setInterval(() => { if (!busy) call('/skill-fit'); }, 5_000);
    return () => clearInterval(again);
  });

  const LEVELS = [['none', 'Nothing more'], ['light', 'Light'], ['full', 'Whole text']];
  const day = new Intl.DateTimeFormat('en', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
  const on = (e) => (e.on ? ` on ${day.format(new Date(e.on))}` : '');
  function why(e, measurable) {
    switch (e.by) {
      case 'person': return `You chose this${on(e)}.`;
      case 'here': return `Measured here${on(e)}.`;
      case 'agenity': return e.why || `Measured by Agenity${on(e)}.`;
      default: return measurable ? 'Nobody has measured this model yet, so it gets the whole text.' : 'Agenity has no exercise for this skill yet, so a model that it does not know gets the whole text.';
    }
  }
  const name = (m) => m.model.split('/').pop();
</script>

<div class="skills">
<h2>Skills</h2>
<p class="lede">What good work has is the same for every agent. How much more a model has to be told differs: Agenity measures it, and measures again when a new model comes.</p>
{#if error}<p class="bad" role="alert">{error}</p>{/if}
{#if f}
  {#if model}
    <div class="bar">
      <Field label="Model">
        <select value={key(model)} onchange={(e) => (chosen = e.currentTarget.value)}>
          {#each f.models as m (key(m))}<option value={key(m)}>{name(m)} on {m.program}</option>{/each}
        </select>
      </Field>
      <Button disabled={busy || runs} onclick={() => act('/skill-fit/measure', 'POST', { program: model.program, model: model.model })}>{runs ? 'Measuring…' : 'Measure now'}</Button>
    </div>
    {#if f.trial}
      <p class={f.trial.failed ? 'bad' : 'hint'} role="status">
        {#if f.trial.failed}{name(f.trial)} was not measured: {f.trial.failed}
        {:else}{name(f.trial)} is measured now{f.trial.of ? `, part ${Math.max(f.trial.step ?? 0, 1)} of ${f.trial.of}` : ''}. Three agents at a time do the same exercise, each with another text. It takes a few minutes.{/if}
      </p>
    {/if}
  {:else}
    <p class="hint">Once an agent works here, you see for its model how much it is told.</p>
  {/if}

  <ul>
    {#each practices as s (s.id)}
      {@const e = model?.fits[s.id]}
      <li aria-label={s.name}>
        <div class="top">
          <div><b>{s.name}</b><p>{s.asks || s.what}</p></div>
          {#if e}
            <Switch label={`${s.name}: what ${name(model)} is told`} options={LEVELS.map(([id, label]) => ({ id, label }))} value={e.level} disabled={busy} onchange={(level) => act('/skill-fit', 'PUT', { skill: s.id, program: model.program, model: model.model, level })} />
          {/if}
        </div>
        {#if e}
          <p class="hint">{why(e, s.measurable)}{#if e.by === 'person'}{' '}<Button quiet disabled={busy} onclick={() => act('/skill-fit', 'PUT', { skill: s.id, program: model.program, model: model.model, level: '' })}>Take it back</Button>{/if}</p>
        {/if}
        <details>
          <summary>{e?.counts ? 'The texts and what was measured' : 'The texts'}</summary>
          {#if e?.counts}
            <table>
              <thead><tr><th>It was told</th><th class="n">Faults found</th><th class="n">False alarms</th></tr></thead>
              <tbody>{#each LEVELS as [id, says] (id)}{@const c = e.counts[id]}{#if c}<tr><td>{says}</td><td class="n">{c.found} of {c.of}</td><td class="n">{c.wrong} in {c.tried}</td></tr>{/if}{/each}</tbody>
            </table>
            <p class="hint">The shortest text that does about as well as the best one stays.</p>
          {/if}
          {#if s.light}<h4>Light</h4><pre>{s.light}</pre>{/if}
          <h4>Whole text</h4><pre>{s.full}</pre>
        </details>
      </li>
    {/each}
  </ul>

  {#if others.length}
    <h3>For every model</h3>
    <p class="hint">No model can know these: they are about Agenity, or you wrote them.</p>
    <ul>
      {#each others as s (s.id)}
        <li aria-label={s.name}><b>{s.name}</b><p>{s.what}</p><details><summary>The text</summary><pre>{s.full}</pre></details></li>
      {/each}
    </ul>
  {/if}

  <label class="check"><input type="checkbox" value="" checked={f.checks} disabled={busy} onchange={(e) => act('/skill-fit', 'PUT', { checks: e.currentTarget.checked })} /> Measure a new model by itself, one skill after the other, when that costs less than ten cents each or a subscription has room</label>
{:else if !error}
  <Waiting what="the skills" rows={5} />
{/if}
</div>

<style>
  h3 { margin: var(--s5) 0 var(--s1); font-size: 1.0625rem; }
  h4 { margin: var(--s4) 0 var(--s1); font-size: var(--small); color: var(--soft); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  .hint { margin-top: var(--s2); color: var(--soft); font-size: var(--small); }
  .bar { display: flex; flex-wrap: wrap; align-items: flex-end; gap: var(--s3); max-width: 40rem; }
  .bar > :global(.field) { flex: 1 1 14rem; }
  ul { margin: var(--s4) 0 0; padding: 0; list-style: none; }
  li { min-width: 0; padding: var(--s4) 0; border-top: 1px solid var(--line); }
  li p { color: var(--soft); }
  .top { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-start; gap: var(--s3) var(--s5); }
  .top > div:first-child { flex: 1 1 18rem; min-width: 0; }
  .top > :global(.switch) { flex: 0 1 25rem; }
  summary { display: inline-flex; align-items: center; min-height: var(--size-tap); font-size: var(--small); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; list-style: none; }
  summary::-webkit-details-marker { display: none; }
  pre { margin: 0; padding: var(--s3); white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; background: var(--tint); }
  table { border-collapse: collapse; }
  th, td { padding: var(--s1) var(--s4) var(--s1) 0; text-align: start; font-weight: var(--w-text); }
  th { color: var(--soft); font-size: var(--small); }
  .n { text-align: end; font-variant-numeric: tabular-nums; }
  .check { display: flex; gap: var(--s3); align-items: center; max-width: 40rem; min-height: var(--size-tap); margin-top: var(--s4); padding-top: var(--s4); border-top: 1px solid var(--line); cursor: pointer; }
  .check input { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  @media (max-width: 700px) { .top > :global(.switch) { flex-basis: 100%; } }
</style>
