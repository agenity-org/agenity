<!--
  User: one user beside the list: who they are, what is given to them, what comes out of it and where they are signed in. What one changes here holds
  at once. Somebody who has not come in yet has the same page, and nothing of it holds until then.

    all       as the daemon says it (GET /api/v1/access)
    user      one of the list, see Users.svelte
    how       how somebody signs in here: 'link' or 'company'
    changes   one may change the users here now
    may       one may change something here now
    link      the link for them that is on the screen, or null
    onlink    makes one
    onleaves  ('block' or 'remove')
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { needsLink, people } from '../../lib/people.svelte.js';
  import { w } from '../../words/index.js';
  import { clockOf } from '../team/times.js';
  import Comes from './Comes.svelte';
  import { dayOf, groupsOf } from './given.js';
  import Given from './Given.svelte';
  import LinkBox from './LinkBox.svelte';
  import Wrong from './Wrong.svelte';
  let { all, user, how, changes = false, may = false, busy = false, no = null, does, link = null, onlink, onunlink, onleaves } = $props();
  const t = w.users, p = w.people;
  const at = $derived(`/people/${encodeURIComponent(user.id)}`), person = $derived(user.kind === 'person');
  // By what they come in themselves: with a service connected beside the links, each of them by one of both.
  const by = $derived(user.person?.there ? 'service' : how), service = $derived(people().service);

  // What is written and not saved yet stays while the page looks again.
  let draft = $state({});
  const name = $derived(draft.name ?? user.person?.name ?? ''), mail = $derived(draft.mail ?? user.person?.mail ?? '');
  const edits = $derived(Object.entries(draft).filter(([field, text]) => text.trim() !== (user.person?.[field] ?? '')).map(([field]) => field));
  const writes = (field) => (e) => { draft[field] = e.currentTarget.value; };
  const describes = $derived(person && by === 'link' && changes && (!user.first || user.me));
  async function save(e) {
    e.preventDefault();
    if (edits.length && await does(at, 'PATCH', Object.fromEntries(edits.map((field) => [field, draft[field].trim()])), 'user')) draft = {};
  }

  const theirs = $derived(person ? groupsOf(all, user.id) : []), groups = $derived(!person ? [] : changes && !user.me ? all.groups.filter((group) => group.source === 'here' || theirs.includes(group)) : theirs);
  const waiting = $derived(link ? null : people().links.find((one) => one.for === user.id && !one.stale)), needs = $derived(!link && needsLink(user.person));
  async function joins(e, group) {
    const box = e.currentTarget, is = box.checked;
    if (!await does(`/access/groups/${encodeURIComponent(group.id)}`, 'PATCH', { [is ? 'in' : 'out']: [user.id] }, 'groups')) box.checked = !is;
  }
</script>

<div class="user" data-testid="user">
  {#if user.state === 'blocked'}
    <div class="note" role="status"><p>{t.isBlocked(user.until && dayOf(user.until))}</p>{#if changes}<Button {busy} onclick={() => does(`${at}/back`, 'POST', {}, 'user')}>{t.unblock}</Button>{/if}</div>
  {:else if needs}<div class="note" role="status"><p>{t.linkOver}</p><Button {busy} onclick={onlink}>{t.newLink}</Button></div>
  {:else if user.state === 'waits'}<p class="note" role="status">{by === 'service' ? t.preparedThere(service) : person ? t.prepared : t.preparedMail}</p>{/if}
  {#if link}<LinkBox {link} {busy} onback={() => onunlink(link.id)} onclose={() => onunlink()} />
  {:else if waiting && changes}<div class="waiting"><p>{t.waitingLink(clockOf(waiting.until))}</p><Button quiet {busy} onclick={() => onunlink(waiting.id)}>{p.takeItBack}</Button></div>{/if}
  <Wrong {no} at="link" />

  {#if describes}
    <form onsubmit={save}>
      <Field label={t.name}><input value={name} maxlength="80" autocomplete="off" oninput={writes('name')} /></Field>
      <Field label={t.mail}><input type="email" value={mail} maxlength="254" autocomplete="off" oninput={writes('mail')} /></Field>
      {#if edits.length}<Button full {busy} disabled={!name.trim()} type="submit" onclick={save}>{t.save}</Button>{/if}
    </form>
  {:else if by === 'service'}<p class="soft" data-testid="comes-from">{t.fromService(service)}</p>{/if}
  <Wrong {no} at="user" />

  <Given {all} kind={user.kind} who={user.id} self={user.me} first={user.first} {may} {busy} {no} {does} />

  {#if groups.length}
    <fieldset>
      <legend>{t.inGroups}</legend>
      {#each groups as group (group.id)}
        {@const own = group.source === 'here'}
        {#if own && changes && !user.me}<label><input type="checkbox" checked={theirs.includes(group)} onchange={(e) => joins(e, group)} /> <span>{group.name}</span></label>
        {:else if theirs.includes(group)}<p><a href={to('users', 'groups', group.id)}>{group.name}</a>{#if !own}<small>{t.groupOfSignIn}</small>{/if}</p>{/if}
      {/each}
      <Wrong {no} at="groups" />
    </fieldset>
  {/if}

  {#if changes || user.me}<Comes {all} kind={user.kind} who={user.id} />{/if}

  {#if changes && !user.me && !user.first}
    <div class="acts">
      {#if person && by === 'link' && user.state !== 'blocked' && !link && !needs}<Button {busy} onclick={onlink}>{t.newLink}</Button>{/if}
      {#if user.state === 'here'}<Button onclick={() => onleaves('block')}>{t.block}</Button>{/if}
      <Button danger onclick={() => onleaves('remove')}>{t.remove}</Button>
    </div>
  {/if}
  {#if person && t.from[by]}<p class="soft">{t.from[by]}</p>{/if}
</div>

<style>
  .user { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s4); }
  p { margin: 0; }
  .note { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2) var(--s3); padding: var(--s3) var(--s4); border-radius: var(--round); background: var(--tint); }
  .note p { flex: 1 1 14rem; }
  .waiting { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s3); color: var(--soft); font-size: var(--small); }
  form { display: grid; grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr)); align-items: end; gap: var(--s3); }
  form > :global(.field.field) { margin-block-start: 0; }
  form > :global(.button) { justify-self: start; }
  fieldset { display: grid; gap: 0; margin: 0; padding: 0; border: 0; }
  legend { padding: 0; font-size: 1.0625rem; font-weight: var(--w-head); }
  label, fieldset p { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); overflow-wrap: anywhere; }
  label { cursor: pointer; }
  input[type='checkbox'] { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: inherit; text-underline-offset: 3px; }
  small, .soft { color: var(--soft); font-size: var(--small); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
</style>
