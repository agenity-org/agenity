<!--
  Groups: each one with where it comes from, kept here or named by the sign-in, and which role it has. One of them opens beside the list: who is in it,
  what is given to it and what comes out of that.

    all       as the daemon says it (GET /api/v1/access)
    id        the one that is open
    word      a word that has to stand in it
    changes   one may change the users here now
    making    a new one is being made
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Face from '../../parts/Face.svelte';
  import Field from '../../parts/Field.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Side from '../../parts/Side.svelte';
  import { go, to } from '../../lib/here.svelte.js';
  import { needsLink, people } from '../../lib/people.svelte.js';
  import { w } from '../../words/index.js';
  import Comes from './Comes.svelte';
  import { givenTo, rolesIn } from './given.js';
  import Given from './Given.svelte';
  import Icon from '../Icon.svelte';
  import Wrong from './Wrong.svelte';
  let { all, id = '', word = '', changes = false, may = false, busy = false, no = null, does, making = $bindable(false) } = $props();
  const t = w.users, AT = '/access/groups';
  const one = $derived(all.groups.find((group) => group.id === id)), at = $derived(`${AT}/${encodeURIComponent(id)}`), own = $derived(one?.source === 'here');
  const shown = $derived(all.groups.filter((group) => group.name.toLowerCase().includes(word.trim().toLowerCase())));
  const person = (who) => people().people.find((p) => p.id === who), users = $derived(people().people.filter((p) => !p.out));
  const from = (group) => (group.source === 'here' ? t.here : group.away ? t.signInAway : t.signIn), roles = (group) => rolesIn(all, givenTo(all, 'group', group.id));
  const members = $derived(one?.members ?? []), others = $derived(users.filter((p) => !members.some((m) => m.person === p.id) && !p.me));

  let name = $state(''), chosen = $state([]), written = $state({}), leaves = $state(false), adds = $state();
  const title = $derived(written[id] ?? one?.name ?? '');
  async function make(e) {
    e.preventDefault();
    if (busy || !name.trim()) return;
    const got = await does(AT, 'POST', { name: name.trim(), members: [...chosen] }, 'new');
    if (got) { making = false; name = ''; chosen = []; go(to('users', 'groups', got.id)); }
  }
  async function rename(e) { e.preventDefault(); if (title.trim() && title.trim() !== one.name && await does(at, 'PATCH', { name: title.trim() }, 'group')) delete written[id]; }
  async function add(e) { const list = e.currentTarget, who = list.value; list.value = ''; await does(at, 'PATCH', { in: [who] }, 'members'); }
  async function out(who) { if (await does(at, 'PATCH', { out: [who] }, 'members')) tick().then(() => { if (document.activeElement === document.body) adds?.focus({ preventScroll: true }); }); }
  async function remove() { if (await does(at, 'DELETE', undefined, 'out')) { leaves = false; go(to('users', 'groups')); } }
</script>

{#if shown.length}
  <Rows label={t.tabs.groups} data-testid="groups">
    {#each shown as group (group.id)}
      {@const has = roles(group)}
      {#snippet lead()}<span class="sign"><Icon name="person" size={22} /></span>{/snippet}
      {#snippet tail()}{#if has.length}<span class="tag">{t.role(has[0])}</span>{#if has.length > 1}<span class="soft">{t.more(has.length - 1)}</span>{/if}{:else}<span class="none">{t.noRole}</span>{/if}{/snippet}
      <Row title={group.name} more={`${t.many(group.count)} · ${from(group)}`} clip href={to('users', 'groups', group.id)} current={group.id === id} {lead} {tail} />
    {/each}
  </Rows>
{:else if all.groups.length}<Empty title={t.nobody}>{t.nobodyWhy}</Empty>
{:else}<Empty title={t.noGroups}>{t.noGroupsWhy}</Empty>{/if}

<Side open={!!one} title={one?.name} kicker={one && from(one)} onclose={() => go(to('users', 'groups'))}>
  {#if one}
    <div class="group" data-testid="group">
      {#if !own}<p class="note">{one.away ? t.signInAwayWhy : t.signInWhy}</p>{/if}
      {#if own && changes}
        <form onsubmit={rename}><Field label={t.name}><input value={title} maxlength="60" autocomplete="off" oninput={(e) => { written[id] = e.currentTarget.value; }} /></Field>{#if title.trim() !== one.name}<Button full {busy} disabled={!title.trim()} type="submit" onclick={rename}>{t.save}</Button>{/if}</form>
      {/if}
      <Wrong {no} at="group" />
      <section aria-labelledby="members">
        <h3 id="members">{t.members}</h3>
        {#if members.length}
          <Rows label={t.members}>
            {#each members as member (member.person)}
              {@const who = person(member.person)}
              {#snippet lead()}<Face person name={who?.shown ?? ''} size={28} />{/snippet}
              {#snippet tail()}{#if own && changes}<Button sign="close" label={t.out(who?.shown ?? '')} {busy} onclick={() => out(member.person)} />{/if}{/snippet}
              <Row title={who?.me ? t.you(who.shown) : who?.shown ?? ''} more={needsLink(who) ? t.linkOver : undefined} href={to('users', 'users', member.person)} {lead} {tail} />
            {/each}
          </Rows>
        {:else}<p class="soft">{one.count ? t.many(one.count) : t.noMembers}</p>{/if}
        {#if own && changes && others.length}<Field label={t.add}><select bind:this={adds} onchange={add}><option value="" selected disabled>{t.choose}</option>{#each others as p (p.id)}<option value={p.id}>{p.shown}</option>{/each}</select></Field>{/if}
        <Wrong {no} at="members" />
      </section>
      <Given {all} kind="group" who={one.id} {may} {busy} {no} {does} />
      {#if changes || one.mine}<Comes {all} kind="group" who={one.id} />{/if}
      {#if own && changes}<div><Button danger onclick={() => { leaves = true; }}>{t.remove}</Button></div>{/if}
    </div>
  {/if}
</Side>

{#if making}
  {#snippet foot()}<Button full {busy} disabled={!name.trim()} onclick={make}>{t.make}</Button><Button onclick={() => { making = false; }}>{t.keep}</Button>{/snippet}
  <Sheet title={t.newGroup} fixed onclose={() => { making = false; }} actions={foot} data-testid="new-group">
    <form class="new" onsubmit={make}>
      <Field label={t.name} why={t.noGroupsWhy}><input bind:value={name} maxlength="60" autocomplete="off" /></Field>
      <fieldset>
        <legend>{t.members}</legend>
        {#each users.filter((p) => !p.me) as p (p.id)}<label><input type="checkbox" value={p.id} bind:group={chosen} /> <span>{p.shown}</span></label>{/each}
      </fieldset>
      <Wrong {no} at="new" />
    </form>
  </Sheet>
{/if}
{#if leaves && one}
  {#snippet foot()}<Button danger {busy} onclick={remove}>{t.remove}</Button><Button onclick={() => { leaves = false; }}>{t.keep}</Button>{/snippet}
  <Sheet small title={t.removesGroup(one.name)} onclose={() => { leaves = false; }} actions={foot}><p>{t.removeGroupWhy}</p><Wrong {no} at="out" /></Sheet>
{/if}

<style>
  .group { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  p { margin: 0; }
  h3 { margin: 0 0 var(--s1); font-size: 1.0625rem; }
  .note { padding: var(--s3) var(--s4); border-radius: var(--round); background: var(--tint); }
  form { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: end; gap: var(--s3); }
  .new { grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  form > :global(.field.field) { margin-block-start: 0; }
  fieldset { min-width: 0; margin: 0; padding: 0; border: 0; }
  legend { padding: 0; font-weight: var(--w-strong); }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  input[type='checkbox'] { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .sign { display: grid; place-items: center; width: 36px; height: 36px; border-radius: var(--round-s); background: var(--tint); }
  .tag { padding: 3px 10px; border-radius: 999px; background: var(--sun-wash); font-size: var(--small); font-weight: var(--w-strong); }
  .soft { color: var(--soft); font-size: var(--small); }
  .none { color: var(--warn); font-size: var(--small); font-weight: var(--w-strong); }
</style>
