<!--
  Users (docs/adr/0076): who uses this Agenity, in which groups they are, and which roles there are. One of them opens beside the list, and what is
  changed there holds at once. With a project chosen the list tells who is in that one. The daemon says what whoever looks may see and change: the page
  offers nothing else, and the daemon decides all the same.

    project   the one that is chosen, or ''
    tab, id   what is shown, and the user, group or role that is open
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Face from '../../parts/Face.svelte';
  import Page from '../../parts/Page.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Side from '../../parts/Side.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { offers } from '../../lib/filter.svelte.js';
  import { go, here, to } from '../../lib/here.svelte.js';
  import { known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { live, refresh } from '../../lib/live.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { linkFor, loadPeople, people, several } from '../../lib/people.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Elsewhere from '../project/Elsewhere.svelte';
  import InProject from '../project/People.svelte';
  import { clockOf } from '../team/times.js';
  import { dayOf, groupsOf, hasAll, roleOf, rolesIn } from './given.js';
  import Groups from './Groups.svelte';
  import NewUser from './NewUser.svelte';
  import Out from './Out.svelte';
  import Roles from './Roles.svelte';
  import User from './User.svelte';
  import Wrong from './Wrong.svelte';
  let { project = '', tab = 'users', id = '' } = $props();
  const t = w.users, EVERY = 5000, same = (is) => JSON.stringify({ ...is, now: 0 });

  let all = $state.raw(known('/access')?.value ?? null), trouble = $state(''), no = $state.raw(null), waits = $state(0), making = $state(false), leaves = $state(''), link = $state.raw(null);
  let turn = 0, line = Promise.resolve();
  const busy = $derived(waits > 0);
  async function read() {
    const mine = ++turn, had = link?.id; // an answer that was on its way before a link was made knows nothing of it
    try {
      const [got] = await Promise.all([ask('/access'), loadPeople()]);
      if (mine !== turn) return;
      if (!all || same(got) !== same(all)) all = got;
      if (had && link?.id === had && !people().links.some((one) => one.id === had && !one.stale)) link = null; // somebody has used it, or it lets nobody in any more
      trouble = '';
    } catch (why) { if (mine === turn) trouble = why.message; }
  }
  $effect(() => { untrack(read); const again = setInterval(() => { if (!waits) read(); }, EVERY); return () => clearInterval(again); });
  $effect(() => onBack(read));
  $effect(() => { void tab; void id; no = null; leaves = ''; });
  $effect(() => { void tab; making = false; });

  /** One change after the other. Gives what the daemon answers, or null where it was not taken: then `no` says why, at the place where it was made. */
  function does(path, method, body, at = 'page') {
    waits++;
    return (line = line.then(async () => {
      no = null;
      try { const got = (await ask(path, method, body)) ?? {}; await read(); refresh(); return got; } catch (why) { no = { at, text: why.message }; read(); return null; }
    }).finally(() => { waits--; }));
  }

  const now = $derived(people()), how = $derived(now.how), alone = $derived(how === 'alone');
  const may = $derived(!!all && !isPast()), changes = $derived(may && all.can.includes('users.change'));
  const inside = $derived(tab === 'users' && project && several() && live.rights?.[project] ? project : '');

  const stateOf = (one) => (one.blocked ? 'blocked' : one.awaited ? 'waits' : one.out ? 'gone' : 'here');
  const users = $derived(!all ? [] : [
    ...now.people.filter((one) => stateOf(one) !== 'gone').map((one) => ({ kind: 'person', id: one.id, name: one.shown, mail: one.mail === one.shown ? '' : one.mail, me: one.me, first: one.first, state: stateOf(one), until: one.until, person: one })),
    ...[...new Set(all.grants.filter((one) => one.kind === 'mail').map((one) => one.who))].sort().map((mail) => ({ kind: 'mail', id: mail, name: mail, state: 'waits' })),
  ].map((one) => {
    const given = hasAll(all, one.kind, one.id), roles = rolesIn(all, given), owner = roleOf(all, 'owns');
    return { ...one, given, roles: one.first ? [owner, ...roles.filter((role) => role !== owner)] : roles, hidden: all.elsewhere?.[one.id] ?? 0 };
  }));
  const gone = $derived(now.people.filter((one) => stateOf(one) === 'gone')), old = $derived(now.links.filter((one) => !one.for));
  const user = $derived(tab === 'users' ? users.find((one) => one.id === id) : undefined);

  const role = $derived(here.asks.role ?? ''), state = $derived(here.asks.state ?? ''), word = $derived(here.asks.q ?? '');
  const open = $derived(users.filter((one) => (!role || one.roles.some((is) => is.id === role)) && (!state || (state === 'none' ? !one.roles.length && !one.hidden : one.state === state))
    && [one.name, one.mail, ...(one.kind === 'person' ? groupsOf(all, one.id).map((group) => group.name) : [])].join(' ').toLowerCase().includes(word.trim().toLowerCase())));
  const find = { id: 'q', label: t.filter.find, word: true };
  offers(() => (!all || alone || inside || tab === 'roles' ? [] : tab === 'groups' ? [find] : [
    { id: 'role', label: t.filter.role, every: t.filter.everyRole, options: all.roles.map((one) => ({ id: one.id, label: t.role(one), count: users.filter((is) => is.roles.includes(one)).length })) },
    { id: 'state', label: t.filter.state, every: t.filter.everyState, options: Object.entries(t.states).map(([id, label]) => ({ id, label })) },
    find,
  ]));
  const says = (one) => [one.mail, one.state === 'blocked' ? t.blocked(one.until && dayOf(one.until)) : one.state === 'waits' ? t.waits : !one.me && one.person?.seen && t.lastHere(clockOf(one.person.seen)), one.hidden && one.roles.length && t.elsewhere(one.hidden)].filter(Boolean).join(' · ');
  // Who may not change users sees only what they are in together with somebody: that the others have nothing would be said without knowing it.
  const unknown = (one) => !changes && !one.me;

  const makes = (one, code, is) => { link = { id: is.id, until: is.until, name: one.name, for: one.id, ...linkFor(code, one.what) }; };
  async function newLink(one, what) {
    link = null;
    const got = await does('/people/links', 'POST', { for: one.id }, 'link');
    if (got) makes({ id: one.id, name: one.name, what }, got.code, got);
  }
  async function unlink(one) { if (!one) { link = null; return; } if (await does(`/people/links/${encodeURIComponent(one)}`, 'DELETE', undefined, 'link') && link?.id === one) link = null; }
  /** All ways in that they had are gone, so they get a new one. */
  async function letBack(one) {
    if (!await does(`/people/${encodeURIComponent(one.id)}/back`, 'POST', {})) return;
    go(to('users', 'users', one.id));
    if (how === 'link') newLink({ id: one.id, name: one.shown }, 'mine');
  }
  function made(got, name) {
    making = false;
    if (got.code) makes({ id: got.id, name, what: 'awaited' }, got.code, { id: got.link, until: got.until });
    go(to('users', 'users', got.id));
  }
  const news = { users: t.newUser, groups: t.newGroup, roles: t.newRole };
</script>

{#snippet actions()}
  <Button sign="records" label={t.log} href={to('records', '', '', { kind: 'people' })} />
  {#if changes && !alone}<Button sun onclick={() => { no = null; making = true; }}>{news[tab]}</Button>{/if}
{/snippet}

{#snippet row(one)}
  {#snippet lead()}<Face person name={one.name} size={36} />{/snippet}
  {#snippet tail()}
    {#if one.roles.length}<span class="tag">{t.role(one.roles[0])}</span>{#if one.roles.length > 1}<span class="soft" title={one.roles.slice(1).map(t.role).join(', ')}>{t.more(one.roles.length - 1)}</span>{/if}
    {:else if one.hidden}<span class="soft">{t.elsewhere(one.hidden)}</span>
    {:else if !unknown(one)}<span class="none">{t.noRole}</span>{/if}
  {/snippet}
  <Row title={one.me ? t.you(one.name) : one.name} more={says(one)} href={to('users', 'users', one.id)} current={one.id === id} {lead} {tail} />
{/snippet}

<Page title={t.title} tabs={Object.entries(t.tabs).map(([id, label]) => ({ id, label, href: to('users', id) }))} {tab} {actions} data-testid="users" style="--size-beside: min(34rem, 42vw)">
  {#if isPast()}<p class="soft">{t.now}</p>{/if}
  {#if tab !== 'users' || !inside}<Wrong {no} at="page" />{/if}
  {#if all && alone}<Empty title={t.alone}>{t.aloneWhy}</Empty>
  {:else if all && how}
    {#if tab === 'groups'}<Groups {all} {id} {word} {changes} {may} {busy} {no} {does} bind:making />
    {:else if tab === 'roles'}<Roles {all} {id} {changes} {busy} {no} {does} bind:making />
    {:else}
      <div>
      {#if inside}
        {#key inside}<InProject team={inside} />{/key}
        {@const waiting = users.filter((one) => one.kind === 'mail' && one.given.some((is) => is.scope === 'all' || is.project === inside))}
        {#if waiting.length}<Rows label={t.states.waits} data-testid="users-wait">{#each waiting as one (one.id)}{@render row(one)}{/each}</Rows>{/if}
        <p class="all"><Button quiet href={to('users', '', '', { project: '' })}>{t.everybody}</Button></p>
      {:else}
        {#if open.length}
          <Rows label={t.title} data-testid="users-list">
            {#each open as one (one.id)}
              {@render row(one)}
            {/each}
          </Rows>
        {:else}<Empty title={t.nobody}>{t.nobodyWhy}</Empty>{/if}
        {#if !role && !state && !word}<Elsewhere nobodys />{/if}
        {#if old.length && changes}
          <h2>{t.oldLinks}</h2>
          <Rows label={t.oldLinks}>{#each old as one (one.id)}{#snippet back()}<Button {busy} onclick={() => unlink(one.id)}>{w.people.takeItBack}</Button>{/snippet}<Row title={w.people.linkForNew} more={w.people.until(clockOf(one.until))} tail={back} />{/each}</Rows>
          <Wrong {no} at="link" />
        {/if}
        {#if gone.length && !role && !state && !word}
          <h2>{t.gone}</h2>
          <Rows label={t.gone}>
            {#each gone as one (one.id)}
              {#snippet lead()}<Face person name={one.shown} size={36} />{/snippet}
              {#snippet back()}<Button {busy} label={t.backOf(one.shown)} onclick={() => letBack(one)}>{t.back}</Button>{/snippet}
              <Row title={one.shown} more={one.mail !== one.shown ? one.mail : ''} {lead} tail={changes ? back : undefined} />
            {/each}
          </Rows>
        {/if}
      {/if}
      </div>
      <Side open={!!user} title={user && (user.me ? t.you(user.name) : user.name)} kicker={user?.mail} onclose={() => go(to('users', 'users'))}>
        {#if user}{#key user.id}<User {all} {user} {how} {changes} {may} {busy} {no} {does} link={link?.for === user.id ? link : null} onlink={() => newLink(user, user.state === 'waits' ? 'awaited' : 'mine')} onunlink={unlink} onleaves={(what) => { no = null; leaves = what; }} />{/key}{/if}
      </Side>
    {/if}
  {:else if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else}<Waiting what={t.the} rows={6} />{/if}
</Page>

{#if making && tab === 'users' && all}<NewUser {all} {how} {busy} {no} {does} onclose={() => { making = false; }} onmade={made} />{/if}
{#if leaves && user}<Out {all} {user} what={leaves} {busy} {no} {does} onclose={(done) => { const was = leaves; leaves = ''; if (done && was === 'remove') go(to('users', 'users')); }} />{/if}

<style>
  h2 { margin: var(--s6) 0 var(--s1); font-size: 1.0625rem; }
  .all { margin-block-start: var(--s5); }
  .tag { padding: 3px 10px; border-radius: 999px; background: var(--sun-wash); font-size: var(--small); font-weight: var(--w-strong); }
  .soft { color: var(--soft); font-size: var(--small); }
  .none { color: var(--warn); font-size: var(--small); font-weight: var(--w-strong); }
</style>
