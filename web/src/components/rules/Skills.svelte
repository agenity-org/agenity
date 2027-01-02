<!--
  Skills (docs/adr/0079): a row for each skill, a column for each role, and a tick where it comes with that role. How much of it a model is told is measured
  (GET /api/v1/skill-fit, docs/adr/0016): the line below the name says it for one model, which the filter chooses. A skill opens beside the grid with its
  texts, what was measured, and the choice of a person. The arrow keys go through the ticks, and Space sets one. Above the grid stands the life of a skill:
  how many are tried, in use, at rest and retired, with the number that decides it. A person makes skills of their own (docs/adr/0080): name, when it helps and
  its text, for the roles that are ticked. Theirs they write in and remove; one that Agenity brings they can only take from the roles.

    all       the roles with their skills, as the daemon says them (GET /api/v1/rules/roles)
    project   the one that is looked at, '' for all: the numbers hold in all of them
    id        the skill that is open
    may       this person may change what comes with a role here
    busy      a change is on its way
    no        why the last one was not taken
    does(path, method, body)   gives the new state, or null
    making    the new one while it is written, else null
-->
<script>
  import { onMount } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Side from '../../parts/Side.svelte';
  import Switch from '../../parts/Switch.svelte';
  import { offers } from '../../lib/filter.svelte.js';
  import { go, here, to } from '../../lib/here.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import { clockOf } from '../team/times.js';
  import { calledIn } from './called.js';
  import Gone from './Gone.svelte';
  import { tick } from './tick.js';
  let { all, project = '', id = '', may = false, busy = false, no = '', does, making = $bindable(null) } = $props();
  const t = w.rules, s = t.skill, LEVELS = Object.entries(s.levels).map(([level, label]) => ({ id: level, label }));

  // What is known of the models. A measurement takes minutes, and its steps are seen here.
  let fit = $state.raw(null), trouble = $state(''), waits = $state(false), refused = $state(0), turn = 0;
  async function call(...args) {
    const mine = ++turn;
    try { const got = await ask(...args); if (mine === turn) { fit = got; trouble = ''; } return true; } catch (why) { if (mine === turn) trouble = why?.message || String(why); return false; }
  }
  async function act(...args) { waits = true; const taken = await call(...args); if (!taken) refused++; waits = false; return taken; }
  onMount(() => {
    const again = setInterval(() => { if (!waits) call('/skill-fit'); }, 5_000);
    return () => clearInterval(again);
  });
  // Another number moves the skills at once, and so does another skill.
  const signs = $derived(JSON.stringify([(all.life ?? []).map((n) => n.is), all.skills]));
  $effect(() => { void signs; call('/skill-fit'); });

  const key = (m) => `${m.model} ${m.program}`, called = (m) => s.modelOn(m.model_name, m.program_name);
  const models = $derived(fit?.models ?? []), model = $derived(models.find((m) => key(m) === here.asks.model) ?? models[0] ?? null);
  offers(() => (models.length < 2 ? [] : [{ id: 'model', label: s.model, usual: key(models[0]), value: key(model), options: models.map((m) => ({ id: key(m), label: called(m) })) }]));
  const runs = $derived(!!fit?.trial && !fit.trial.failed), sets = $derived(may && all.mayAll); // how much a model is told holds in all projects
  const textOf = (skill) => fit?.skills.find((x) => x.id === skill);
  function told(skill) {
    const text = textOf(skill), is = model?.fits[skill], counts = is?.counts;
    const state = stateOf(skill);
    if (!state || state === 'retired' || (!is && !text.everybody)) return '';
    if (text.everybody) return `, ${text.always ? s.always : s.everybody}`;
    const had = is.level === 'none' ? counts?.full ?? counts?.light : counts?.[is.level];
    return `${is.level === 'none' ? '' : `, ${s.levels[is.level].toLowerCase()}`}${had && counts.none ? `, ${s.counted(had.found, counts.none.found, had.of)}` : ''}`;
  }
  /** Where a skill is in its life: on this model as the daemon says it, and retired when it comes with no role. */
  function stateOf(skill) {
    const text = textOf(skill);
    if (!text) return '';
    if (!text.always && !all.roles.some((role) => role.skills.includes(skill))) return 'retired';
    return text.everybody ? 'use' : model?.states?.[skill] ?? (text.own ? 'tried' : '');
  }
  const lives = $derived(Object.keys(s.states).map((state) => ({ state, n: model ? all.skills.filter((skill) => stateOf(skill.id) === state).length : null })));
  async function setNumber(e, n) {
    const box = e.currentTarget, value = Number(box.value);
    if (!box.value || !Number.isInteger(value) || !await does('/rules/skills', 'PUT', { number: n.id, value })) box.value = n.is;
  }
  const one = $derived(all.skills.find((x) => x.id === id)), text = $derived(textOf(id)), is = $derived(model?.fits[id]);
  function why() {
    switch (is.by) {
      case 'person': return s.chosen(is.on);
      case 'here': return model.states?.[id] === 'tried' ? `${s.here(is.on)} ${s.again(all.life?.find((n) => n.id === 'days')?.is)}` : s.here(is.on);
      case 'agenity': return is.why || s.byAgenity(is.on);
      case 'maker': return is.why || s.byMaker(is.on);
      default: return text.measurable ? s.unmeasured : one.own ? s.ownWhy : s.noExercise;
    }
  }
  const tells = (level) => act('/skill-fit', 'PUT', { skill: id, program: model.program, model: model.model, level });
  async function byItself(e) { const box = e.currentTarget, on = box.checked; if (!await act('/skill-fit', 'PUT', { checks: on })) box.checked = !on; }

  // A skill of a person is the same in all projects: it is written and removed where one looks at all of them. What is not saved yet stays while the page is open.
  const LIBRARY = '/rules/library', FIELDS = ['name', 'what', 'text'], makes = $derived(sets && !project);
  let drafts = $state({}), leaves = $state(false);
  const draft = $derived({ ...one, ...drafts[id] }), edits = $derived(one?.own ? FIELDS.filter((f) => draft[f].trim() !== one[f]) : []);
  const carriers = (skill) => all.roles.filter((role) => role.skills.includes(skill)).map((role) => role.name);
  const writes = (field) => (e) => { drafts[id] = { ...drafts[id], [field]: e.currentTarget.value }; };
  async function save(e) {
    e.preventDefault();
    const mine = id;
    if (edits.length && !busy && await does(LIBRARY, 'PUT', { skill: mine, ...Object.fromEntries(edits.map((f) => [f, draft[f].trim()])) })) delete drafts[mine];
  }
  async function make(e) {
    e.preventDefault();
    if (busy || !making.name.trim()) return;
    const got = await does(LIBRARY, 'POST', $state.snapshot(making));
    if (got) { making = null; go(to('rules', 'skills', got.made)); }
  }
  async function remove() {
    if (await does(`${LIBRARY}/remove`, 'POST', { skill: id })) { leaves = false; go(to('rules', 'skills')); }
  }

  // One stop of the Tab key for all ticks.
  let at = $state([0, 0]), grid = $state();
  const r = $derived(Math.min(at[0], all.skills.length - 1)), c = $derived(Math.min(at[1], all.roles.length - 1));
  function onkeydown(e) {
    const end = all.roles.length - 1, next = { ArrowUp: [r - 1, c], ArrowDown: [r + 1, c], ArrowLeft: [r, c - 1], ArrowRight: [r, c + 1], Home: [e.ctrlKey ? 0 : r, 0], End: [e.ctrlKey ? all.skills.length - 1 : r, end] }[e.key];
    if (!next) return;
    e.preventDefault();
    grid.querySelector(`[data-at="${next.join('-')}"]`)?.focus();
  }
</script>

{#snippet bad(says)}{#if says}<p class="bad" role="alert">{says}</p>{/if}{/snippet}

{#snippet number(id)}
  {@const n = all.life?.find((one) => one.id === id)}
  {#if n}{#if may && !project}<input class="n" class:set={n.set} type="number" inputmode="numeric" min={n.least} max={n.most} step="1" value={n.is} title={s.numbers[id]} aria-label={n.set ? `${s.numbers[id]}, ${s.changed}` : s.numbers[id]} onchange={(e) => setNumber(e, n)} />{:else}<b>{n.is}</b>{/if}{/if}
{/snippet}

{#if !making && !leaves}{@render bad(no)}{/if}
{#if !one}{@render bad(trouble)}{/if}
<div>
  <div class="life" class:short={one} role="group" aria-label={s.life} data-testid="life">
    {#each lives as { state, n } (state)}
      {#if state === 'use'}<span class="step"><span class="only">{s.states.use}:&nbsp;</span>{s.steps.more[0]} {@render number('more')} {s.steps.more[1]}</span>{:else if s.steps[state]}<span class="step why">{s.steps[state]}</span>{/if}
      <span class="chip {state}">{#if n !== null}<b>{n}</b>{' '}{/if}{s.states[state]}</span>
    {/each}
  </div>
  <div class="wide" class:beside={one}>
    <table aria-label={t.tabs.skills} aria-busy={busy} bind:this={grid} data-testid="skills">
      <thead>
        <tr>
          <th scope="col">{s.skill}{#if model}<small>{s.foundBy(called(model))}</small>{/if}</th>
          {#each all.roles as role (role.id)}<th scope="col" title={role.name}>{calledIn(role)}</th>{/each}
        </tr>
      </thead>
      <tbody>
        {#each all.skills as skill, i (skill.id)}
          {@const state = stateOf(skill.id)}
          <tr class:current={skill.id === id}>
            <th scope="row"><a href={to('rules', 'skills', skill.id)} aria-current={skill.id === id ? 'true' : undefined}>{skill.name}{#if state}<small><b class={state}>{s.states[state]}</b>{told(skill.id)}</small>{/if}{#if skill.own}<small>{t.role.own}</small>{/if}</a></th>
            {#each all.roles as role, j (role.id)}
              <td>
                <label>
                  <input type="checkbox" aria-label={t.ofCell(skill.name, role.name)} checked={role.skills.includes(skill.id)} disabled={!may} data-at="{i}-{j}" tabindex={i === r && j === c ? 0 : -1}
                    onfocus={() => { at = [i, j]; }} {onkeydown} onchange={(e) => tick(e, { role: role.id, skill: skill.id, roles: () => all.roles, does })} />
                </label>
                {#if role.set?.[`skills/${skill.id}`]}<i class="dot"></i><span class="heard">{s.changed}</span>{/if}
              </td>
            {/each}
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if fit}
    <div class="measures">
      <div>
        <label><input type="checkbox" checked={fit.checks} disabled={!sets || waits} onchange={byItself} /> {s.byItself}</label>
        <span>{s.after[0]} {@render number('days')} {s.after[1]}</span> <span>{s.cheap[0]} {@render number('cents')} {s.cheap[1]}</span>
      </div>
      {#if model}<Button disabled={waits || runs} onclick={() => act('/skill-fit/measure', 'POST', { program: model.program, model: model.model })}>{runs ? s.measuring : s.measure}</Button>{/if}
    </div>
    <p class={fit.trial?.failed ? 'bad' : 'soft'} role="status">{!model ? s.noModel : !fit.trial ? '' : fit.trial.failed ? s.failed(fit.trial.model_name, fit.trial.failed) : s.trial(fit.trial.model_name, fit.trial.step, fit.trial.of)}</p>
  {/if}
  <Gone all={all.skillsGone} may={makes} {busy} onagain={(skill) => does(`${LIBRARY}/back`, 'POST', { skill })} />
</div>

{#if one}
  {#key id}
    <Side open title={one.name} kicker={text && !text.everybody && model ? called(model) : t.holds('')} onclose={() => go(to('rules', 'skills'))}>
      <div class="one" data-testid="skill">
        {@render bad(trouble)}
        {#if one.own}
          <form onsubmit={save}>
            <Field label={t.role.name}><input value={draft.name} maxlength="60" readonly={!makes} oninput={writes('name')} /></Field>
            <Field label={s.what}><textarea rows="2" value={draft.what} maxlength="160" readonly={!makes} oninput={writes('what')}></textarea></Field>
            <Field label={s.text}><textarea rows="9" value={draft.text} maxlength="12000" readonly={!makes} oninput={writes('text')}></textarea></Field>
            <p class="soft">{t.by(one.by, clockOf(one.at))}</p>
            {#if makes}<div class="do"><Button full={!!edits.length} disabled={!edits.length} {busy} type="submit" onclick={save}>{t.role.save}</Button><Button danger onclick={() => { leaves = true; }}>{t.role.remove}</Button></div>{/if}
          </form>
        {/if}
        {#if text}
          {#if !one.own}<p>{text.asks || text.what}</p>{/if}
          {#if text.everybody}<p class="soft">{s.everybodyWhy}</p>
          {:else if is}
            {#key refused}<Switch label={s.told(one.name, model.model_name)} options={LEVELS.filter((level) => level.id !== 'light' || text.light)} value={is.level} disabled={!sets || waits} onchange={tells} />{/key}
            <p class="soft">{why()}{#if is.by === 'person' && sets}{' '}<Button quiet disabled={waits} onclick={() => tells('')}>{s.back}</Button>{/if}</p>
            {#if is.counts}
              <table>
                <thead><tr>{#each s.table as head (head)}<th scope="col">{head}</th>{/each}</tr></thead>
                <tbody>{#each LEVELS as level (level.id)}{@const count = is.counts[level.id]}{#if count}<tr><td>{level.label}</td><td>{s.found(count.found, count.of)}</td><td>{s.wrong(count.wrong, count.tried)}</td></tr>{/if}{/each}</tbody>
              </table>
              <p class="soft">{s.shortest}</p>
            {/if}
          {:else}<p class="soft">{s.noModel}</p>{/if}
          {#if text.light}<h3>{s.levels.light}</h3><pre>{text.light}</pre>{/if}
          {#if !one.own}<h3>{s.levels.full}</h3><pre>{text.full}</pre>{/if}
          {#if one.theirs}<p class="soft">{t.by(one.by, clockOf(one.at))} {#if makes}<Button quiet {busy} onclick={() => does(`${LIBRARY}/back`, 'POST', { skill: id })}>{t.text.back.shipped}</Button>{/if}</p>{/if}
        {/if}
      </div>
    </Side>
  {/key}
{/if}

{#if making}
  {#snippet foot()}<Button full {busy} disabled={!making.name.trim()} onclick={make}>{t.role.make}</Button>{/snippet}
  <Sheet title={s.new} fixed onclose={() => { making = null; }} actions={foot}>
    <form onsubmit={make} data-testid="new-skill">
      {@render bad(no)}
      <Field label={t.role.name}><input bind:value={making.name} maxlength="60" /></Field>
      <Field label={s.what}><textarea rows="2" bind:value={making.what} maxlength="160"></textarea></Field>
      <Field label={s.text}><textarea rows="8" bind:value={making.text} maxlength="12000"></textarea></Field>
      <fieldset>
        <legend>{s.for}</legend>
        {#each all.roles as role (role.id)}<label><input type="checkbox" value={role.id} bind:group={making.to} /> {role.name}</label>{/each}
      </fieldset>
    </form>
  </Sheet>
{/if}

{#if leaves && one}
  {#snippet foot()}<Button danger {busy} onclick={remove}>{t.role.remove}</Button><Button onclick={() => { leaves = false; }}>{t.role.keep}</Button>{/snippet}
  <Sheet small title={`${t.role.removes(one.name)}?`} onclose={() => { leaves = false; }} actions={foot}>{@render bad(no)}<p>{s.leaves(carriers(id))}</p></Sheet>
{/if}

<script module>
  /** What a new skill begins with. `to` are the roles that it comes with. */
  export const noSkill = () => ({ name: '', what: '', text: '', to: [] });
</script>

<style>
  p { margin: 0; }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  .soft, small { color: var(--soft); font-size: var(--small); }
  small { display: block; font-weight: var(--w-text); }
  .wide { position: relative; width: fit-content; max-width: 100%; overflow-x: auto; scroll-padding-inline-start: var(--first); --first: 17rem; }
  .beside { --first: 14rem; }
  .wide table { border-collapse: separate; border-spacing: 0; }
  .wide th, .wide td { padding: 0; border-block-end: 1px solid var(--line); text-align: center; }
  .wide th:first-child { position: sticky; inset-inline-start: 0; z-index: 1; box-sizing: border-box; width: var(--first); min-width: var(--first); padding-inline-end: var(--s3); background: var(--ground); text-align: start; }
  .wide thead th { vertical-align: bottom; padding-block-end: var(--s2); font-size: var(--small); font-weight: var(--w-strong); line-height: 1.2; }
  .wide thead th:not(:first-child) { min-width: 4.35rem; max-width: 8rem; padding-inline: 3px; overflow-wrap: break-word; }
  .wide .current > *, .wide .current > th:first-child { background: var(--tint); }
  @media (hover: hover) { .wide tbody tr:hover > *, .wide tbody tr:hover > th:first-child { background: var(--tint); } }
  a { display: grid; align-content: center; min-height: var(--size-tap); padding-block: var(--s1); color: inherit; font-weight: var(--w-strong); text-decoration: none; overflow-wrap: anywhere; }
  a:focus-visible { outline-offset: -2px; }
  td { position: relative; }
  td label { display: grid; place-items: center; min-width: var(--size-tap); min-height: var(--size-tap); cursor: pointer; }
  input[type='checkbox'] { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .dot { position: absolute; inset-block-start: 8px; inset-inline-end: 8px; width: 8px; height: 8px; border-radius: 50%; background: var(--warn); pointer-events: none; }
  .measures { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2) var(--s4); margin-block: var(--s3) var(--s2); }
  .measures > div { display: flex; flex: 1 1 18rem; flex-wrap: wrap; align-items: center; column-gap: .35em; }
  .measures label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  .life { display: flex; align-items: center; gap: var(--s2) var(--s3); margin-block-end: var(--s3); }
  .chip { padding: var(--s1) var(--s3); border-radius: 8px; background: var(--tint); font-weight: var(--w-strong); white-space: nowrap; }
  .chip.use { background: var(--good-wash); }
  small .use, .chip.use { color: var(--good); }
  small .tried, .chip.tried { color: var(--warn); }
  small b { font-weight: var(--w-strong); }
  .step { color: var(--soft); font-size: var(--small); white-space: nowrap; }
  .short .why, .only { display: none; }
  .n { box-sizing: border-box; width: 3rem; height: 2.125rem; margin: 0; padding: 0; border: 1px solid var(--soft); border-radius: 8px; background: none; color: var(--ink); font: inherit; font-size: 1rem; font-weight: var(--w-strong); text-align: center; appearance: textfield; }
  .n::-webkit-inner-spin-button, .n::-webkit-outer-spin-button { margin: 0; appearance: none; }
  @media (max-width: 719px), (pointer: coarse) { .n { height: var(--size-tap); } }
  .n.set { border-color: var(--warn); }
  .one { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); }
  .one table { border-collapse: collapse; }
  .one th, .one td { padding: var(--s1) var(--s3) var(--s1) 0; font-weight: var(--w-text); text-align: start; }
  .one th { color: var(--soft); font-size: var(--small); }
  .one :is(th, td):not(:first-child) { text-align: end; font-variant-numeric: tabular-nums; }
  h3 { margin: 0; font-size: 1.0625rem; }
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); }
  form > :global(.field) { margin-block-start: 0; }
  fieldset { display: grid; grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr)); gap: 0 var(--s3); margin: 0; padding: 0; border: 0; }
  legend { padding: 0; font-weight: var(--w-strong); }
  fieldset label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  .do { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); }
  pre { margin: 0; padding: var(--s3); font: inherit; white-space: pre-wrap; overflow-wrap: anywhere; background: var(--tint); }
  @media (max-width: 959px) { .wide, .beside { --first: 9.5rem; } .wide thead th:not(:first-child) { min-width: 4.25rem; } }
  @media (max-width: 1199px) { .why { display: none; } }
  @media (max-width: 719px) {
    .only { display: inline; }
    .life { flex-wrap: wrap; justify-content: space-between; gap: var(--s2) var(--s1); }
    .chip { padding-inline: var(--s2); font-size: var(--small); }
    .step { order: 1; flex: 1 0 100%; }
  }
</style>
