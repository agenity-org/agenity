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
  import more from '../../words/more.js';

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

  const w = more.skills, LEVELS = Object.entries(w.levels);
  function why(e, measurable) {
    switch (e.by) {
      case 'person': return w.chosen(e.on);
      case 'here': return w.here(e.on);
      case 'agenity': return e.why || w.byAgenity(e.on);
      default: return measurable ? w.unmeasured : w.noExercise;
    }
  }
  const name = (m) => m.model.split('/').pop();
</script>

<div class="skills">
<h2>{more.places.skills}</h2>
<p class="lede">{w.why}</p>
{#if error}<p class="bad" role="alert">{error}</p>{/if}
{#if f}
  {#if model}
    <div class="bar">
      <Field label={w.model}>
        <select value={key(model)} onchange={(e) => (chosen = e.currentTarget.value)}>
          {#each f.models as m (key(m))}<option value={key(m)}>{w.modelOn(name(m), m.program)}</option>{/each}
        </select>
      </Field>
      <Button disabled={busy || runs} onclick={() => act('/skill-fit/measure', 'POST', { program: model.program, model: model.model })}>{runs ? w.measuring : w.measure}</Button>
    </div>
    {#if f.trial}
      <p class={f.trial.failed ? 'bad' : 'hint'} role="status">
        {f.trial.failed ? w.failed(name(f.trial), f.trial.failed) : w.trial(name(f.trial), f.trial.step, f.trial.of)}
      </p>
    {/if}
  {:else}
    <p class="hint">{w.noModel}</p>
  {/if}

  <ul>
    {#each practices as s (s.id)}
      {@const e = model?.fits[s.id]}
      <li aria-label={s.name}>
        <div class="top">
          <div><b>{s.name}</b><p>{s.asks || s.what}</p></div>
          {#if e}
            <Switch label={w.told(s.name, name(model))} options={LEVELS.map(([id, label]) => ({ id, label }))} value={e.level} disabled={busy} onchange={(level) => act('/skill-fit', 'PUT', { skill: s.id, program: model.program, model: model.model, level })} />
          {/if}
        </div>
        {#if e}
          <p class="hint">{why(e, s.measurable)}{#if e.by === 'person'}{' '}<Button quiet disabled={busy} onclick={() => act('/skill-fit', 'PUT', { skill: s.id, program: model.program, model: model.model, level: '' })}>{w.back}</Button>{/if}</p>
        {/if}
        <details>
          <summary>{e?.counts ? w.textsAndCounts : w.texts}</summary>
          {#if e?.counts}
            <table>
              <thead><tr><th>{w.table[0]}</th><th class="n">{w.table[1]}</th><th class="n">{w.table[2]}</th></tr></thead>
              <tbody>{#each LEVELS as [id, says] (id)}{@const c = e.counts[id]}{#if c}<tr><td>{says}</td><td class="n">{w.found(c.found, c.of)}</td><td class="n">{w.wrong(c.wrong, c.tried)}</td></tr>{/if}{/each}</tbody>
            </table>
            <p class="hint">{w.shortest}</p>
          {/if}
          {#if s.light}<h4>{w.levels.light}</h4><pre>{s.light}</pre>{/if}
          <h4>{w.levels.full}</h4><pre>{s.full}</pre>
        </details>
      </li>
    {/each}
  </ul>

  {#if others.length}
    <h3>{w.everyModel}</h3>
    <p class="hint">{w.everyModelWhy}</p>
    <ul>
      {#each others as s (s.id)}
        <li aria-label={s.name}><b>{s.name}</b><p>{s.what}</p><details><summary>{w.text}</summary><pre>{s.full}</pre></details></li>
      {/each}
    </ul>
  {/if}

  <label class="check"><input type="checkbox" value="" checked={f.checks} disabled={busy} onchange={(e) => act('/skill-fit', 'PUT', { checks: e.currentTarget.checked })} /> {w.byItself}</label>
{:else if !error}
  <Waiting what={w.waits} rows={5} />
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
