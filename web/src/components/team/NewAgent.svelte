<!--
  NewAgent: somebody new. First of what kind: one that stays in the team, one that comes by the clock or with an event, or one of others. Then what
  that kind needs and no more. The same form changes one that is there already.

    kind      'scheduled', 'events', 'elsewhere': at once the form of this kind. '' asks for the kind first
    project   the project one is in, '' for none in particular
    of        the automation that is changed
    from      what is known of a new one already: { at, every, days, does, name }
    onclose   (id)  the ID of what was made
-->
<script>
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Switch from '../../parts/Switch.svelte';
  import Tile from '../../parts/Tile.svelte';
  import Tiles from '../../parts/Tiles.svelte';
  import { project as projects, projectName } from '../../lib/project.svelte.js';
  import { addAgent } from '../../frame/does.svelte.js';
  import { w } from '../../words/index.js';
  import { automations, tabOf, tells } from './team.svelte.js';
  import { begins } from './times.js';
  let { kind = '', project = '', of = undefined, from = {}, onclose = () => {} } = $props();
  const m = w.team.make, DAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'], HOURS = [1, 2, 3, 4, 6, 8, 12];
  const SIGNS = { agent: 'agents', scheduled: 'calendar', events: 'event', elsewhere: 'plug' };
  const here = Intl.DateTimeFormat().resolvedOptions().timeZone;

  // svelte-ignore state_referenced_locally
  let is = $state(of ? tabOf(of) : kind), was = $state.snapshot(of) ?? {}, limits = was.limits ?? automations.choices?.limits ?? {};
  // svelte-ignore state_referenced_locally
  let team = $state(project || (projects.now === 'default' ? '' : projects.now) || ''), name = $state(was.name ?? from.name ?? ''), does = $state(was.does ?? from.does ?? '');
  let starts = $state(was.when?.event ? 'event' : was.when?.call ? 'call' : is === 'events' ? 'event' : 'clock');
  // svelte-ignore state_referenced_locally
  let at = $state(was.when?.clock?.at ?? from.at ?? '08:00'), every = $state(was.when?.clock?.every ?? from.every ?? 0), days = $state(was.when?.clock?.days ?? from.days ?? (of ? DAYS : DAYS.slice(0, 5)));
  let event = $state(was.when?.event ?? 'ticket.merged'), may = $state(was.may ?? ['lead']);
  let on = $state(was.on?.model ? `${was.on.program} ${was.on.model}` : ''), card = $state(was.on?.agent?.card ?? ''), chosen = $state(), key = $state('');
  let minutes = $state(limits.minutes), tokens = $state(limits.tokens), dayTokens = $state(limits.day_tokens);
  let wrong = $state({}), trouble = $state(''), busy = $state(false);
  const all = $derived(projects.all.filter((p) => p && p !== 'default')), choices = $derived(automations.choices ?? {});
  const models = $derived((choices.models ?? []).map((x) => ({ id: `${x.program} ${x.model}`, label: [x.name, x.runs].filter(Boolean).join(', ') })));
  // An agent of others is one of a connector, or '' for any other by the address of its card.
  const agents = $derived(choices.agents ?? []), theirs = $derived(chosen ?? (agents.some((x) => x.card === card) || !card ? agents.find((x) => x.card === card)?.card ?? agents[0]?.card ?? '' : ''));
  const kinds = $derived(is === 'scheduled' ? ['clock'] : is === 'events' ? ['event', 'call'] : ['clock', 'event', 'call']);

  function choose(what) {
    if (what === 'agent') { onclose(); addAgent(project || projects.now); return; }
    is = what; starts = what === 'events' ? 'event' : 'clock';
  }
  const toggle = (list, one, yes) => (yes ? [...list, one] : list.filter((x) => x !== one));
  async function save(e) {
    e?.preventDefault();
    if (busy) return;
    const address = theirs || card.trim(), called = theirs ? agents.find((x) => x.card === theirs).name : was.on?.agent?.card === address && was.on.agent.name;
    wrong = { name: name.trim() ? '' : m.needs.Name, does: does.trim() ? '' : m.needs.Does, card: is === 'elsewhere' && !address ? m.needs.card : '' };
    if (Object.values(wrong).some(Boolean)) return;
    busy = true; trouble = '';
    const [program, model] = on.split(' ');
    const body = {
      ...(of ? { project: of.project } : { team: team || all[0] }), name: name.trim(), does: does.trim(), active: of ? of.active : true, may,
      when: { zone: was.when?.zone || here, ...(starts === 'clock' ? { clock: { at, ...(every && { every }), days: days.length === 7 ? [] : days } } : starts === 'event' ? { event } : { call: true }) },
      on: is === 'elsewhere' ? { agent: { card: address, ...(called && { name: called }) } } : model ? { program, model, ...(was.on?.model === model && was.on.account && { account: was.on.account }) } : {},
      limits: { ...limits, minutes: Number(minutes) || 0, tokens: Number(tokens) || 0, day_tokens: Number(dayTokens) || 0 },
      ...(is === 'elsewhere' && !theirs && key && { agent_key: key }),
    };
    try { const got = await tells(of?.id ?? '', '', of ? 'PUT' : 'POST', body); onclose(got.id ?? of?.id ?? ''); } catch (why) { trouble = why.message; }
    busy = false;
  }
</script>

{#snippet acts()}
  {#if !of && !kind}<Button onclick={() => (is = '')}>{m.back}</Button>{:else}<Button onclick={() => onclose()}>{m.cancel}</Button>{/if}{#if of || all.length}<Button full {busy} onclick={save}>{of ? m.save : m.create}</Button>{/if}
{/snippet}
<Sheet title={of ? m.edit(of.name) : m.title} kicker={is && !of ? m.kinds[is][0] : ''} small={!is} fixed={!!is} onclose={() => onclose()} actions={is ? acts : undefined} data-testid="new-agent">
  {#if !is}
    <Tiles label={m.title}>
      {#each Object.entries(m.kinds) as [id, [title, more]] (id)}<Tile {title} {more} onclick={() => choose(id)} data-kind={id}>{#snippet mark()}<Icon name={SIGNS[id]} size={24} />{/snippet}</Tile>{/each}
    </Tiles>
  {:else if !of && !all.length}<Empty title={m.noProject}>{m.noProjectWhy}</Empty>
  {:else}
    <form id="new-agent" onsubmit={save}>
      <Field label={m.name} trouble={wrong.name}><input bind:value={name} placeholder={m.nameLike} maxlength="80" /></Field>
      {#if !of && all.length > 1}<Field label={m.project}><select bind:value={team}>{#each all as p (p)}<option value={p}>{projectName(p)}</option>{/each}</select></Field>{/if}
      {#if is === 'elsewhere'}
        {#if agents.length}<Field label={m.which}><select value={theirs} onchange={(e) => (chosen = e.currentTarget.value)}>{#each agents as x (x.card)}<option value={x.card}>{x.name}</option>{/each}<option value="">{m.another}</option></select></Field>{/if}
        {#if !theirs}
          <Field label={m.card} why={m.cardWhy} trouble={wrong.card} code><input type="url" bind:value={card} autocomplete="off" spellcheck="false" /></Field>
          <Field label={m.key} why={was.agent_key ? m.keyStays : m.keyWhy} code><input type="password" bind:value={key} autocomplete="off" /></Field>
        {/if}
      {/if}
      {#if kinds.length > 1}<div class="part"><b>{m.starts}</b><Switch label={m.starts} options={kinds.map((id) => ({ id, label: m[id] }))} bind:value={starts} /></div>{/if}
      {#if starts === 'clock'}
        <div class="two">
          <Field label={m.often}><select bind:value={every}><option value={0}>{m.once}</option>{#each HOURS as h (h)}<option value={h}>{h === 1 ? m.hourly : m.every(h)}</option>{/each}</select></Field>
          <Field label={m.time} why={m.zone(was.when?.zone || here)}><input type="time" bind:value={at} required /></Field>
        </div>
        <fieldset><legend>{m.days}</legend><div class="days">{#each DAYS as d (d)}<label><input type="checkbox" checked={days.includes(d)} disabled={days.length === 1 && days.includes(d)} onchange={(e) => (days = DAYS.filter((x) => (x === d ? e.currentTarget.checked : days.includes(x))))} />{m.dayNames[d]}</label>{/each}</div></fieldset>
      {:else if starts === 'event'}
        <Field label={m.happens}><select bind:value={event}>{#each choices.events ?? [] as e (e.event)}<option value={e.event}>{begins(e.words)}</option>{/each}</select></Field>
      {:else}<p class="soft">{m.callWhy}</p>{/if}
      <Field label={m.does} trouble={wrong.does}><textarea rows="4" bind:value={does} placeholder={m.doesLike} maxlength="8000"></textarea></Field>
      {#if is !== 'elsewhere'}
        <Field label={m.on} why={m.onWhy}><select bind:value={on}><option value="">{w.team.auto.usual}</option>{#each models as x (x.id)}<option value={x.id}>{x.label}</option>{/each}{#if on && !models.some((x) => x.id === on)}<option value={on}>{was.on.model}</option>{/if}</select></Field>
      {/if}
      <fieldset><legend>{m.may}</legend>{#each choices.may ?? Object.keys(m.mays) as x (x)}<label><input type="checkbox" checked={may.includes(x)} onchange={(e) => (may = toggle(may, x, e.currentTarget.checked))} />{m.mays[x] ?? x}</label>{/each}<p class="soft">{m.mayWhy}</p></fieldset>
      <details><summary>{m.limits}</summary>
        <Field label={m.minutes}><input type="number" min="1" max="60" bind:value={minutes} /></Field>
        <Field label={m.tokens}><input type="number" min="1000" step="1000" bind:value={tokens} /></Field>
        <Field label={m.dayTokens}><input type="number" min="1000" step="1000" bind:value={dayTokens} /></Field>
      </details>
      <button type="submit" hidden aria-hidden="true" tabindex="-1">{m.save}</button>
    </form>
  {/if}
  {#if trouble}<p class="wrong" role="alert">{trouble}</p>{/if}
</Sheet>

<style>
  form { display: grid; gap: var(--s4); }
  form :global(.field + .field) { margin-top: 0; }
  .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr)); gap: var(--s4); }
  .part { display: grid; gap: var(--s1); justify-items: start; }
  fieldset { margin: 0; padding: 0; border: 0; }
  legend { padding: 0; margin-block-end: var(--s1); font-weight: var(--w-strong); }
  fieldset label { display: flex; align-items: center; gap: var(--s2); min-height: var(--size-tap); }
  .days { display: flex; flex-wrap: wrap; gap: 0 var(--s4); }
  input[type='checkbox'] { width: 20px; height: 20px; margin: 0; accent-color: var(--sun); }
  summary { min-height: var(--size-tap); display: list-item; align-content: center; font-weight: var(--w-strong); cursor: pointer; }
  details[open] { display: grid; gap: var(--s3); }
  p { margin: 0; }
  .soft { color: var(--soft); font-size: var(--small); }
  .wrong { margin-block-start: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
