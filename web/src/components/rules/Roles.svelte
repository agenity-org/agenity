<!--
  Roles (docs/adr/0079): what an agent can be given to answer for. Each one opens beside the list, and there a person changes what it is called, what it
  answers for, what its agents are told, what it thinks with (docs/adr/0080) and which skills come with it. They make one of their own, also as a copy, and
  take one away: its agents and its part in the work go to who takes over. What was taken away stands below the list and comes back as it was.

    all       as the daemon says it (GET /api/v1/rules/roles)
    project   '' for all of them. In a project the names of who has a role stand with it, and no role is made, called otherwise or taken away
    id        the one that is open
    may       this person may change it
    busy      a change is on its way
    no        why the last one was not taken
    does(path, method, body)   gives the new state, or null. A body that is a function is asked when its turn comes
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Side from '../../parts/Side.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { go, to } from '../../lib/here.svelte.js';
  import { w } from '../../words/index.js';
  import { clockOf } from '../team/times.js';
  import { modelSays } from './called.js';
  import Gone from './Gone.svelte';
  import { tick } from './tick.js';
  let { all, project = '', id = '', may = false, busy = false, no = '', does, making = $bindable(null) } = $props();
  const t = w.rules, r = t.role, AT = '/rules/roles', FIELDS = ['name', 'what', 'text'];
  const one = $derived(all.roles.find((x) => x.id === id)), makes = $derived(may && all.mayAll && !project);
  const skillOf = $derived(Object.fromEntries(all.skills.map((s) => [s.id, s.name])));
  const names = (ids) => all.skills.filter((s) => ids.includes(s.id)).map((s) => s.name);
  const shut = () => go(to('rules', 'roles'));

  // What is written and not saved yet stays while the page is open, also when another role is looked at meanwhile.
  let drafts = $state({}), leaves = $state.raw(null);
  const key = $derived(`${project}/${id}`), draft = $derived({ ...one, ...drafts[key] }), edits = $derived(one ? FIELDS.filter((f) => draft[f].trim() !== one[f]) : []);
  const writes = (field) => (e) => { drafts[key] = { ...drafts[key], [field]: e.currentTarget.value }; };
  async function save(e) {
    e.preventDefault();
    const mine = key;
    if (edits.length && !busy && await does(AT, 'PUT', { role: id, ...Object.fromEntries(edits.map((f) => [f, draft[f].trim()])) })) delete drafts[mine];
  }
  async function back(field = '') {
    const mine = key;
    if (!await does(`${AT}/back`, 'POST', { role: id, field })) return;
    if (!field) delete drafts[mine]; else if (drafts[mine]) delete drafts[mine][field];
  }

  /** What it thinks with holds at once, as a tick does. */
  async function thinks(e) {
    const box = e.currentTarget, was = one.model;
    if (!await does(AT, 'PUT', { role: id, model: box.value })) box.value = was;
  }

  /** The new one begins as this one is. What was written already stays. */
  function like(from) {
    const was = all.roles.find((x) => x.id === making.from), next = all.roles.find((x) => x.id === from);
    for (const f of ['what', 'text']) if (!making[f] || making[f] === was?.[f]) making[f] = next?.[f] ?? '';
    if (!making.skills.length || making.skills.join() === was?.skills.join()) making.skills = [...(next?.skills ?? [])];
    if (making.model === (was?.model ?? SIZE)) making.model = next?.model ?? SIZE;
    making.from = from;
  }
  async function make(e) {
    e.preventDefault();
    if (busy || !making.name.trim()) return;
    const got = await does(AT, 'POST', { ...$state.snapshot(making) });
    if (got) { making = null; go(to('rules', 'roles', got.made)); }
  }
  async function remove() {
    if (await does(`${AT}/remove`, 'POST', { role: leaves.id, heir: leaves.heir })) { leaves = null; shut(); }
  }
</script>

{#snippet trouble()}{#if no}<p class="trouble" role="alert">{no}</p>{/if}{/snippet}
{#snippet wayBack(field, label)}{#if may && one.set?.[field]}<p class="was">{t.by(one.set[field].by, clockOf(one.set[field].at))} <Button quiet label={`${t.back}: ${label}`} {busy} onclick={() => back(field)}>{t.back}</Button></p>{/if}{/snippet}
{#snippet models(lead)}<option value={SIZE}>{modelSays(all, SIZE, lead)}</option>{#each all.models ?? [] as m (m.is)}<option value={m.is}>{modelSays(all, m.is)}</option>{/each}{/snippet}

<div>
  {#if !one && !making && !leaves}{@render trouble()}{/if}
  <table data-testid="roles">
    <thead><tr><th scope="col">{r.role}</th><th scope="col">{r.what}</th><th scope="col">{r.skills}</th></tr></thead>
    <tbody>
      {#each all.roles as role (role.id)}
        {@const has = names(role.skills)}{@const set = Object.keys(role.set ?? {})}
        {@const under = [project ? role.who?.map(calledOf).join(', ') || r.nobody : role.own ? r.own : '', role.model !== SIZE && r.thinks(modelSays(all, role.model))].filter(Boolean).join(' · ')}
        <tr class:current={role.id === id}>
          <th scope="row"><div class="name"><a href={to('rules', 'roles', role.id)} title={role.name} aria-current={role.id === id ? 'true' : undefined}>{role.name}</a>{#if set.length}<i class="dot"></i><span class="heard">{t.changed(set.length)}</span>{/if}</div>{#if under}<small title={under}>{under}</small>{/if}</th>
          <td title={role.what}>{role.what}</td>
          <td class="skills" title={has.join(', ')}>{has.join(', ') || r.noSkill}</td>
        </tr>
      {/each}
    </tbody>
  </table>
  <Gone all={all.gone} says={(was) => r.goneTo(was.heir)} may={makes} {busy} onagain={(was) => does(`${AT}/back`, 'POST', { role: was, field: 'removed' })} />
</div>

{#if one}
  {#key key}
    <Side open title={one.name} kicker={t.holds(project)} onclose={shut}>
      <form onsubmit={save} data-testid="role">
        {#if !making && !leaves}{@render trouble()}{/if}
        {#if !project}<Field label={r.name}><input value={draft.name} maxlength="60" readonly={!may} oninput={writes('name')} /></Field>{@render wayBack('name', r.name)}{/if}
        <Field label={r.what}><textarea rows="2" value={draft.what} maxlength="160" readonly={!may} oninput={writes('what')}></textarea></Field>{@render wayBack('what', r.what)}
        <Field label={r.text}><textarea rows="9" value={draft.text} maxlength="4000" readonly={!may} oninput={writes('text')}></textarea></Field>{@render wayBack('text', r.text)}
        {#if may}<div class="do"><Button full={!!edits.length} disabled={!edits.length} {busy} type="submit" onclick={save}>{r.save}</Button></div>{/if}
        <Field label={r.model} why={one.stays ? r.leadWhy : r.modelWhy}><select value={one.model} disabled={!may} onchange={thinks}>{@render models(one.stays)}</select></Field>{@render wayBack('model', r.model)}
        <fieldset disabled={!may}>
          <legend>{r.skills}</legend>
          {#each all.skills as s (s.id)}
            {@const set = one.set?.[`skills/${s.id}`]}
            <div class="skill">
              <label><input type="checkbox" checked={one.skills.includes(s.id)} onchange={(e) => tick(e, { role: id, skill: s.id, roles: () => all.roles, does })} /> {s.name}</label>
              {#if set && may}<Button sign="reply" label={`${t.back}: ${s.name}`} {busy} onclick={() => back(`skills/${s.id}`)} />{/if}
            </div>
          {/each}
        </fieldset>
        <div class="do">
          <Button quiet href={to('rules')}>{r.works}</Button>
          {#if may && Object.keys(one.set ?? {}).length > 1}<Button sign="reply" {busy} onclick={() => back()}>{t.allBack}</Button>{/if}
          {#if makes}<Button onclick={() => { making = blank(one); }}>{r.copy}</Button>{/if}
          {#if makes && !one.stays}<Button danger onclick={() => { leaves = { id: one.id, heir: '' }; }}>{r.remove}</Button>{/if}
        </div>
      </form>
    </Side>
  {/key}
{/if}

{#if making}
  {#snippet foot()}<Button full {busy} disabled={!making.name.trim()} onclick={make}>{r.make}</Button>{/snippet}
  <Sheet title={r.new} fixed onclose={() => { making = null; }} actions={foot}>
    <form onsubmit={make} data-testid="new-role">
      {@render trouble()}
      <Field label={r.name}><input bind:value={making.name} maxlength="60" /></Field>
      <Field label={r.from}>
        <select value={making.from} onchange={(e) => like(e.currentTarget.value)}><option value="">{r.fromNone}</option>{#each all.roles as x (x.id)}<option value={x.id}>{x.name}</option>{/each}</select>
      </Field>
      <Field label={r.what}><textarea rows="2" bind:value={making.what} maxlength="160"></textarea></Field>
      <Field label={r.text}><textarea rows="6" bind:value={making.text} maxlength="4000"></textarea></Field>
      <Field label={r.model}><select bind:value={making.model}>{@render models(false)}</select></Field>
      <fieldset>
        <legend>{r.skills}</legend>
        {#each all.skills as s (s.id)}<label><input type="checkbox" value={s.id} bind:group={making.skills} /> {s.name}</label>{/each}
      </fieldset>
    </form>
  </Sheet>
{/if}

{#if leaves && one}
  {#snippet foot()}<Button danger {busy} disabled={one.heir && !leaves.heir} onclick={remove}>{r.remove}</Button><Button onclick={() => { leaves = null; }}>{r.keep}</Button>{/snippet}
  <Sheet small title={r.heir} kicker={r.removes(one.name)} onclose={() => { leaves = null; }} actions={foot}>
    {@render trouble()}
    <Field label={r.heirIs} why={one.heir ? r.heirWhy : ''}>
      <select value={leaves.heir} onchange={(e) => { leaves = { ...leaves, heir: e.currentTarget.value }; }}><option value="" disabled={one.heir}>{one.heir ? r.choose : r.heirNone}</option>{#each all.roles.filter((x) => x.id !== one.id) as x (x.id)}<option value={x.id}>{x.name}</option>{/each}</select>
    </Field>
  </Sheet>
{/if}

<script module>
  const SIZE = 'size'; // nobody has chosen
  /** What a new role begins with: nothing, or what another one has. */
  export const blank = (from) => ({ from: from?.id ?? '', name: '', what: from?.what ?? '', text: from?.text ?? '', model: from?.model ?? SIZE, skills: [...(from?.skills ?? [])] });
</script>

<style>
  /* One line for the name, one for what stands under it. What is cut is whole in its title and in what the row opens. */
  table { width: 100%; table-layout: fixed; border-collapse: collapse; }
  th, td { padding: var(--s1) var(--s4) var(--s1) 0; border-block-end: 1px solid var(--line); text-align: start; vertical-align: middle; }
  td, small, a { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  tbody td { height: 44px; }
  thead th { padding-block: 0 var(--s2); color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  tbody tr { position: relative; }
  thead th:first-child { width: 28%; }
  thead th:last-child { width: 32%; }
  tbody th { font-weight: var(--w-strong); }
  .name { display: flex; align-items: center; gap: var(--s2); }
  @media (hover: hover) { tbody tr:hover { background: var(--tint); } }
  .current { background: var(--tint); }
  a { min-width: 0; box-sizing: border-box; min-height: var(--size-tap); padding-block: 10px; margin-block: -10px; color: inherit; text-decoration: none; }
  a::after { content: ''; position: absolute; inset: 0; }
  a:focus-visible { outline: 0; }
  a:focus-visible::after { outline: var(--size-ring) solid var(--ink); outline-offset: -2px; }
  small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .skills { color: var(--soft); }
  .dot { flex: 0 0 auto; width: 8px; height: 8px; border-radius: 50%; background: var(--warn); }
  form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); }
  form > :global(.field) { margin-block-start: 0; }
  .trouble { color: var(--red); font-weight: var(--w-strong); }
  .was { margin: calc(-1 * var(--s2)) 0 0; color: var(--soft); font-size: var(--small); }
  fieldset { display: grid; grid-template-columns: repeat(auto-fill, minmax(11rem, 1fr)); gap: 0 var(--s3); margin: 0; padding: 0; border: 0; }
  legend { padding: 0; font-weight: var(--w-strong); }
  .skill { display: flex; align-items: center; justify-content: space-between; }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  fieldset input { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .do { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); }
  @media (max-width: 719px) {
    thead { position: absolute; clip-path: inset(50%); }
    table, tbody { display: block; }
    tbody tr { display: block; padding-block: var(--s1); border-block-end: 1px solid var(--line); }
    tbody th, tbody td { display: block; height: auto; padding: 0; border: 0; }
    tbody th { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); }
    .name { flex: 0 1 auto; min-width: 50%; }
    tbody td { color: var(--soft); font-size: var(--small); }
    tbody .skills { display: none; } /* they stand in what the row opens */
  }
</style>
