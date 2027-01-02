<!--
  Roles: a row for each right, a column for each role, a switch where they meet; it holds at once for everybody who has the role. What a right needs is
  switched on with it. The roles that Agenity brings stay as they are: a copy of them is somebody's own. The arrow keys go through the switches.

    all       as the daemon says it (GET /api/v1/access)
    id        the one that is open beside them
    changes   one may change the users here now
    making    a new one is being made
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Side from '../../parts/Side.svelte';
  import { go, to } from '../../lib/here.svelte.js';
  import { people } from '../../lib/people.svelte.js';
  import { w } from '../../words/index.js';
  import { roleOf, saysRight, ticks } from './given.js';
  import Wrong from './Wrong.svelte';
  let { all, id = '', changes = false, busy = false, no = null, does, making = $bindable(false) } = $props();
  const t = w.users, AT = '/access/roles', at = (role) => `${AT}/${encodeURIComponent(role.id)}`;
  const one = $derived(roleOf(all, id)), parts = $derived([
    { id: 'project', label: t.inProject, rights: all.permissions.filter((p) => !p.here) },
    { id: 'all', label: t.inAll, why: t.inAllWhy, rights: all.permissions.filter((p) => p.here) },
  ]);
  const own = (role) => changes && !role.built_in;
  // The column of the one that is open is in sight, once: whoever goes through the table then is not pulled back.
  const opens = $derived(!!one);
  $effect(() => { if (opens && id) grid?.querySelector('th.open')?.scrollIntoView({ block: 'nearest', inline: 'nearest' }); });

  // One stop of the Tab key for the whole table.
  let grid = $state(), stop = $state([0, 0]);
  const rows = $derived(parts.flatMap((part) => part.rights)), r = $derived(Math.min(stop[0], rows.length - 1)), c = $derived(Math.min(stop[1], all.roles.length - 1));
  function onkeydown(e) {
    const next = { ArrowUp: [r - 1, c], ArrowDown: [r + 1, c], ArrowLeft: [r, c - 1], ArrowRight: [r, c + 1], Home: [e.ctrlKey ? 0 : r, 0], End: [e.ctrlKey ? rows.length - 1 : r, all.roles.length - 1] }[e.key];
    if (!next) return;
    e.preventDefault();
    grid.querySelector(`[data-at="${next.join('-')}"]`)?.focus();
  }
  /** One that stays as it is can be reached by the keys and heard all the same, so it is not switched off for them. */
  async function turn(e, role, right) {
    const box = e.currentTarget, on = box.checked;
    if (!own(role) || !await does(at(role), 'PATCH', { can: ticks(all, role.can, right, on) }, 'roles')) box.checked = !on;
  }

  // The one that is open: its name, who has it, a copy of it, and its end.
  const grants = $derived(all.grants.filter((grant) => grant.role === id));
  const names = $derived(new Map([...people().people.map((p) => [p.id, p.shown]), ...all.groups.map((g) => [g.id, g.name])]));
  let written = $state({}), leaves = $state(false), instead = $state('');
  const title = $derived(written[id] ?? one?.name ?? '');
  async function rename(e) { e.preventDefault(); if (title.trim() && title.trim() !== one.name && await does(at(one), 'PATCH', { name: title.trim() }, 'role')) delete written[id]; }
  async function remove() { if (await does(at(one), 'DELETE', { instead }, 'out')) { leaves = false; go(to('users', 'roles')); } }

  // A new one
  let name = $state(''), from = $state(''), can = $state.raw([]);
  const starts = (role) => { from = role?.id ?? ''; can = role ? all.permissions.map((p) => p.id).filter((right) => role.can.includes(right)) : []; };
  function copy() { starts(one); name = t.copyOf(t.role(one)); making = true; }
  const ends = () => { making = false; name = ''; starts(); };
  async function make(e) {
    e.preventDefault();
    if (busy || !name.trim() || !can.length) return;
    const got = await does(AT, 'POST', { name: name.trim(), can }, 'new');
    if (got) { ends(); go(to('users', 'roles', got.id)); }
  }
</script>

<Wrong {no} at="roles" />
<div class="wide" class:less={one}>
  <table role="grid" aria-label={t.tabs.roles} aria-busy={busy} bind:this={grid} data-testid="roles">
    <thead><tr><th scope="col">{t.rights}</th>{#each all.roles as role (role.id)}<th scope="col" class:open={role.id === id}><a href={to('users', 'roles', role.id)} aria-current={role.id === id ? 'true' : undefined}>{t.role(role)}</a></th>{/each}</tr></thead>
    {#each parts as part, i (part.id)}
      <tbody>
        <tr class="part"><th scope="rowgroup" colspan={all.roles.length + 1}><div><strong>{part.label}</strong>{#if part.why}<small>{part.why}</small>{/if}</div></th></tr>
        {#each part.rights as right, k (right.id)}
          {@const row = k + (i ? parts[0].rights.length : 0)}
          <tr>
            <th scope="row" title={t.rightWhy(right.id)}>{t.right(right.id)}<small>{t.rightWhy(right.id)}</small></th>
            {#each all.roles as role, j (role.id)}
              <td class:open={role.id === id}><input type="checkbox" role="switch" checked={role.can.includes(right.id)} aria-label={t.cell(t.role(role), t.right(right.id))} aria-disabled={!own(role)} data-at="{row}-{j}" tabindex={row === r && j === c ? 0 : -1} onfocus={() => { stop = [row, j]; }} {onkeydown} onchange={(e) => turn(e, role, right.id)} /></td>
            {/each}
          </tr>
        {/each}
      </tbody>
    {/each}
  </table>
</div>

<Side open={!!one} title={one && t.role(one)} kicker={one && (one.built_in ? t.builtIn : t.madeBy(one.by))} onclose={() => go(to('users', 'roles'))}>
  {#if one}
    <div class="role" data-testid="role">
      {#if one.built_in}<p class="soft">{t.builtInWhy}</p>
      {:else if changes}
        <form onsubmit={rename}><Field label={t.name}><input value={title} maxlength="60" autocomplete="off" oninput={(e) => { written[id] = e.currentTarget.value; }} /></Field>{#if title.trim() !== one.name}<Button full {busy} disabled={!title.trim()} type="submit" onclick={rename}>{t.save}</Button>{/if}</form>
        <Wrong {no} at="role" />
      {/if}
      <section aria-labelledby="has">
        <h3 id="has">{t.has}</h3>
        {#if grants.length}
          <Rows label={t.has}>{#each grants as grant (grant.id)}<Row title={names.get(grant.who) ?? grant.who} more={saysRight(all, grant)} href={to('users', grant.kind === 'group' ? 'groups' : 'users', grant.who)} />{/each}</Rows>
        {:else if !(one.has > 0)}<p class="soft">{t.hasNobody}</p>{/if}
        {#if one.has > grants.length}<p class="soft">{t.hasMore(one.has - grants.length)}</p>{/if}
      </section>
      {#if changes}<div class="acts"><Button onclick={copy}>{t.copy}</Button>{#if !one.built_in}<Button danger onclick={() => { instead = ''; leaves = true; }}>{t.remove}</Button>{/if}</div>{/if}
    </div>
  {/if}
</Side>

{#if making}
  {#snippet foot()}<Button full {busy} disabled={!name.trim() || !can.length} onclick={make}>{t.make}</Button><Button onclick={ends}>{t.keep}</Button>{/snippet}
  <Sheet title={t.newRole} fixed onclose={ends} actions={foot} data-testid="new-role">
    <form class="new" onsubmit={make}>
      <Field label={t.name}><input bind:value={name} maxlength="60" autocomplete="off" /></Field>
      <Field label={t.begins}><select value={from} onchange={(e) => starts(roleOf(all, e.currentTarget.value))}><option value="">{t.empty}</option>{#each all.roles as role (role.id)}<option value={role.id}>{t.asRole(t.role(role))}</option>{/each}</select></Field>
      {#each parts as part (part.id)}
        <fieldset>
          <legend>{part.label}</legend>
          {#if part.why}<p class="soft">{part.why}</p>{/if}
          {#each part.rights as right (right.id)}<label><input type="checkbox" checked={can.includes(right.id)} onchange={(e) => { can = ticks(all, can, right.id, e.currentTarget.checked); }} /> <span>{t.right(right.id)}<small>{t.rightWhy(right.id)}</small></span></label>{/each}
        </fieldset>
      {/each}
      <Wrong {no} at="new" />
    </form>
  </Sheet>
{/if}
{#if leaves && one}
  {#snippet foot()}<Button danger {busy} disabled={one.has > 0 && !instead} onclick={remove}>{t.remove}</Button><Button onclick={() => { leaves = false; }}>{t.keep}</Button>{/snippet}
  <Sheet small title={t.removesRole(one.name)} onclose={() => { leaves = false; }} actions={foot}>
    {#if one.has > 0}<Field label={t.instead} why={t.insteadWhy(one.has)}><select bind:value={instead}><option value="" disabled>{t.choose}</option>{#each all.roles.filter((role) => role.id !== id) as role (role.id)}<option value={role.id}>{t.role(role)}</option>{/each}</select></Field>
    {:else}<p>{t.notHad}</p>{/if}
    <Wrong {no} at="out" />
  </Sheet>
{/if}

<style>
  .wide { position: relative; max-width: 100%; overflow-x: auto; scroll-padding-inline-start: var(--first); --first: 26rem; }
  table { border-collapse: separate; border-spacing: 0; }
  th, td { padding: 0; border-block-end: 1px solid var(--line); text-align: center; }
  th:first-child { position: sticky; inset-inline-start: 0; z-index: 1; box-sizing: border-box; width: var(--first); min-width: var(--first); padding-inline-end: var(--s3); background: var(--ground); text-align: start; }
  thead th { vertical-align: bottom; font-size: var(--small); font-weight: var(--w-strong); line-height: 1.2; }
  thead th:not(:first-child) { min-width: 6rem; max-width: 9rem; }
  thead a { display: grid; place-items: center; min-height: var(--size-tap); padding-inline: var(--s1); color: inherit; text-decoration-color: var(--edge); text-underline-offset: 4px; overflow-wrap: anywhere; }
  tbody th { padding-block: 0; font-weight: var(--w-strong); }
  tbody th[scope="row"] { max-width: var(--first); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  tbody th[scope="row"] small { overflow: hidden; text-overflow: ellipsis; }
  .part th { position: static; padding-block: var(--s4) var(--s1); }
  .part div { position: sticky; inset-inline-start: 0; display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--s3); max-width: calc(100vw - 2 * var(--s4)); width: fit-content; }
  .part strong { font-size: 1.0625rem; }
  small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .open { background: var(--tint); }
  td { height: 52px; }
  input[role="switch"] { appearance: none; position: relative; box-sizing: border-box; width: 52px; height: 30px; margin: 0; border: var(--size-stroke) solid var(--ink); border-radius: 15px; background: var(--ground); vertical-align: middle; cursor: pointer; transition: background var(--quick); }
  input[role="switch"]::after { content: ""; position: absolute; top: 4px; inset-inline-start: 4px; width: 18px; height: 18px; border-radius: 50%; background: var(--ink); transition: inset-inline-start var(--quick); }
  input[role="switch"]::before { content: ""; position: absolute; inset: -9px; }
  input[role="switch"]:checked { background: var(--ink); }
  input[role="switch"]:checked::after { inset-inline-start: 26px; background: var(--ground); }
  input[role="switch"][aria-disabled="true"] { border-color: var(--edge); cursor: default; }
  input[role="switch"][aria-disabled="true"]::after { background: var(--edge); }
  input[role="switch"][aria-disabled="true"]:checked { border-color: var(--soft); background: var(--soft); }
  input[role="switch"][aria-disabled="true"]:checked::after { background: var(--ground); }
  input[role="switch"]:focus-visible { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; }
  .role { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  h3 { margin: 0 0 var(--s1); font-size: 1.0625rem; }
  p { margin: 0; }
  .soft { color: var(--soft); font-size: var(--small); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  form { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: end; gap: var(--s3); }
  .new { grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  form > :global(.field.field) { margin-block-start: 0; }
  fieldset { min-width: 0; margin: 0; padding: 0; border: 0; }
  legend { padding: 0; font-weight: var(--w-strong); }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  label input { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  @media (min-width: 960px) { .less { --first: 13rem; } .less thead th:not(:first-child) { min-width: 5.5rem; } }
  @media (max-width: 959px) { .wide { --first: 10.5rem; } thead th:not(:first-child) { min-width: 4.75rem; } tbody th[scope="row"] { white-space: normal; } tbody th small { display: none; } .part small { display: block; } }
</style>
