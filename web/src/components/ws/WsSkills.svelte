<!--
  WsSkills: what good work has, for every agent, and how much more each model is told
  (GET /api/v1/skill-fit, docs/adr/0016). Agenity measures it; a person can choose otherwise.
-->
<script>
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
      <div class="which"><label for="skills-model">Model</label>
        <select id="skills-model" value={key(model)} onchange={(e) => (chosen = e.currentTarget.value)}>
          {#each f.models as m (key(m))}<option value={key(m)}>{name(m)} on {m.program}</option>{/each}
        </select>
      </div>
      <button disabled={busy || runs} onclick={() => act('/skill-fit/measure', 'POST', { program: model.program, model: model.model })}>{runs ? 'Measuring…' : 'Measure now'}</button>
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
            <div class="levels" role="radiogroup" aria-label={`${s.name}: what ${name(model)} is told`}>
              {#each LEVELS as [id, says] (id)}
                <label class:on={e.level === id}><input type="radio" value="" name={`fit-${s.id}`} checked={e.level === id} disabled={busy} onchange={() => act('/skill-fit', 'PUT', { skill: s.id, program: model.program, model: model.model, level: id })} />{says}</label>
              {/each}
            </div>
          {/if}
        </div>
        {#if e}
          <p class="hint">{why(e, s.measurable)}{#if e.by === 'person'} <button class="link" disabled={busy} onclick={() => act('/skill-fit', 'PUT', { skill: s.id, program: model.program, model: model.model, level: '' })}>Take it back</button>{/if}</p>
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
  <p role="status">Loading…</p>
{/if}
</div>

<style>
  h3 { margin: 1.4rem 0 0.2rem; font-size: 0.95rem; color: var(--calm-fg); }
  h4 { margin: 0.7rem 0 0.2rem; font-size: 0.8rem; color: var(--calm-fg-muted); }
  .lede { margin: 0 0 1rem; color: var(--calm-fg-muted); }
  .bad { color: var(--calm-danger-text); }
  .hint { margin: 0.35rem 0 0; color: var(--calm-fg-muted); font-size: 0.85rem; }
  .bar { display: flex; flex-wrap: wrap; align-items: end; gap: 0.6rem; }
  .which { display: grid; gap: 0.25rem; flex: 1 1 14rem; font-size: 0.85rem; color: var(--calm-fg-muted); }
  select, .bar button { min-height: 2.5rem; padding: 0.4rem 0.8rem; font: inherit; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong); border-radius: 8px; }
  select { width: 100%; min-width: 0; }
  button { cursor: pointer; }
  button:disabled { cursor: default; opacity: 0.75; }
  ul { margin: 0.9rem 0 0; padding: 0; list-style: none; display: grid; gap: 0.6rem; }
  li { padding: 0.8rem 0.9rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 12px; color: var(--calm-fg); min-width: 0; }
  li p { margin: 0.2rem 0 0; font-size: 0.88rem; color: var(--calm-fg-muted); }
  .top { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: start; gap: 0.6rem 1rem; }
  .top > div:first-child { flex: 1 1 16rem; min-width: 0; }
  .levels { display: inline-flex; border: 1px solid var(--calm-border-strong); border-radius: 8px; overflow: hidden; }
  .levels label { position: relative; display: inline-flex; align-items: center; min-height: 2.2rem; padding: 0 0.7rem; font-size: 0.82rem; color: var(--calm-fg-muted); cursor: pointer; white-space: nowrap; }
  .levels label + label { border-left: 1px solid var(--calm-border); }
  .levels label.on { color: var(--calm-fg); font-weight: 600; background: color-mix(in srgb, var(--calm-accent) 22%, var(--calm-surface)); }
  .levels input { position: absolute; inset: 0; margin: 0; opacity: 0; cursor: pointer; }
  .levels label:focus-within { outline: 2px solid var(--calm-accent); outline-offset: -2px; }
  .link { padding: 0; font: inherit; color: var(--calm-fg); text-decoration: underline; background: none; border: 0; }
  details { margin-top: 0.4rem; font-size: 0.85rem; }
  summary { cursor: pointer; color: var(--calm-fg-muted); }
  pre { margin: 0; padding: 0.6rem 0.7rem; white-space: pre-wrap; overflow-wrap: anywhere; font: inherit; line-height: 1.5; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 8px; }
  table { margin-top: 0.5rem; border-collapse: collapse; }
  th, td { padding: 0.25rem 1rem 0.25rem 0; text-align: left; font-weight: 400; }
  th { color: var(--calm-fg-muted); }
  .n { text-align: right; font-variant-numeric: tabular-nums; }
  .check { display: flex; gap: 0.5rem; align-items: start; margin-top: 1.2rem; font-size: 0.88rem; color: var(--calm-fg); }
</style>
