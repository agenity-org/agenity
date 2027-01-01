<!--
  Rules (docs/adr/0075, 0079, 0080): by what the agents work, and who may change it does so here. What stands on this page is what they are told, and what
  Agenity goes by where it decides itself. Each tab is one answer of the daemon, /api/v1/rules/<its path>: GET reads it, whatever changes it answers with
  how it is now, and /back takes changes back.

    project   '' for all of them: then what is changed holds for each project that has nothing of its own there
    tab, id   what is shown, and the one thing in it that is open
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Page from '../../parts/Page.svelte';
  import Popover from '../../parts/Popover.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { keep, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { clockOf } from '../team/times.js';
  import { w } from '../../words/index.js';
  import { calledIn, limitSays, modelSays } from './called.js';
  import Keys from './Keys.svelte';
  import Limits from './Limits.svelte';
  import Roles, { blank } from './Roles.svelte';
  import Skills, { noSkill } from './Skills.svelte';
  import Texts from './Texts.svelte';
  import { LISTS } from './Twice.svelte';
  import WhoDoesWhat from './WhoDoesWhat.svelte';
  let { project = '', tab = 'who', id = '' } = $props();
  const t = w.rules, r = t.role;
  // For each tab where it is read, what was changed there, and what a change has made other than it was: for who does not see it.
  const TABS = {
    who: {
      path: '/rules/who-does-what',
      changes: (all) => [
        ...all.rows.flatMap((row) => all.columns.filter((c) => row.cells[c.id]?.set).map((c) => ({ ...row.cells[c.id], name: t.ofCell(row.name, calledIn(c)), is: t.parts[row.cells[c.id].part], was: t.parts[row.cells[c.id].base], back: { work: row.id, who: c.id } }))),
        ...(all.costly ?? []).filter((one) => one.set).map((one) => ({ ...one, name: t.ofCell(all.rows.find((row) => row.id === 'read')?.name, t.twice[one.id]), is: one.is.join(', ') || t.twice.none, was: one.base.join(', ') || t.twice.none, back: { list: one.id, entries: one.base } })),
      ],
      /** Whoever gets the last word takes it from somebody. */
      news: (before, now) => now.rows.flatMap((row) => now.columns.map((c) => [row, c, row.cells[c.id]?.part ?? '', before.rows.find((x) => x.id === row.id)?.cells[c.id]?.part ?? '']))
        .filter(([, , is, was]) => is !== was).map(([row, c, is]) => t.cell(row.name, calledIn(c), t.parts[is])).join('. ') || r.saved,
    },
    roles: {
      path: '/rules/roles',
      changes: (all) => [
        ...all.roles.flatMap((role) => Object.entries(role.set ?? {}).map(([field, set]) => {
          const skill = field.startsWith('skills/') && field.slice(7), says = (value) => (field === 'model' ? modelSays(all, value, role.stays) : value);
          return { ...set, name: t.ofCell(role.name, skill ? all.skills.find((s) => s.id === skill)?.name ?? skill : r[field]), is: skill ? r.comes[role.skills.includes(skill)] : says(role[field]), was: skill ? r.comes[set.base === 'yes'] : says(set.base), back: { role: role.id, field } };
        })),
        ...(all.gone ?? []).map((one) => ({ ...one, is: r.goneTo(one.heir), was: '', back: { role: one.id, field: 'removed' } })),
      ],
      news: () => r.saved,
    },
  };
  // The skills are a part of the roles, seen from the other side: there only they are counted, and only they go back.
  TABS.skills = {
    ...TABS.roles,
    changes: (all) => [
      ...(all.life ?? []).filter((n) => n.set).map((n) => ({ ...n.set, name: t.skill.numbers[n.id], is: String(n.is), was: n.set.base, back: { field: `life/${n.id}` } })),
      ...TABS.roles.changes(all).filter((one) => one.back.field.startsWith('skills/')),
    ],
    all: { field: 'skills' },
  };
  const limitIn = (all, id) => all.limits.find((one) => one.id === id);
  TABS.limits = {
    path: '/rules/limits',
    changes: (all) => all.limits.filter((one) => one.set).map((one) => ({ ...one.set, name: one.name, is: limitSays(one, one.is), was: limitSays(one, Number(one.set.base)), back: { limit: one.id } })),
    news: (before, now) => now.limits.filter((one) => one.is !== limitIn(before, one.id)?.is).map((one) => t.is(one.name, limitSays(one, one.is))).join('. '),
  };
  TABS.texts = {
    path: '/rules/texts',
    changes: (all) => all.texts.filter((one) => one.set).map((one) => ({ ...one.set, name: one.name, is: one.is, was: one.set.base, back: { text: one.id } })),
    news: () => r.saved,
  };
  TABS.keys = { path: '/rules/keys', changes: () => [], news: () => '' }; // steps, each with what a person has said about it: it changes them itself
  const is = $derived(TABS[tab] ?? TABS.who), shows = $derived(TABS[tab] ? tab : 'who'), at = $derived(is.path + (project ? `?project=${encodeURIComponent(project)}` : ''));

  // What was read, with its address: one tab never shows the answer of another one.
  let has = $state.raw({ at: '', is: null }), trouble = $state(''), no = $state(''), said = $state(''), waits = $state(0), lists = $state.raw(null), making = $state(null);
  let turn = 0, shown = '', line = Promise.resolve();
  const all = $derived(has.at === at ? has.is : known(at)?.value ?? null), busy = $derived(waits > 0);
  async function read() {
    const mine = ++turn, from = at;
    try { const got = await ask(from); if (mine === turn) { has = { at: from, is: got }; trouble = ''; } } catch (why) { if (mine === turn) trouble = why.message; }
  }
  // Again on another tab, and when an agent of the project comes, goes or gets another role.
  const signs = $derived(project ? live.sessions.filter((s) => s.team === project).map((s) => [s.name, s.exited, ...(s.carries || [])].join()).join('|') : '');
  $effect(() => {
    void signs; void shows;
    const now = at;
    untrack(() => {
      if (now !== shown) { trouble = no = said = ''; lists = making = null; shown = now; }
      read();
    });
  });
  $effect(() => onBack(read));
  $effect(() => { void id; void tab; no = ''; });
  $effect(() => { void tab; lists = making = null; said = ''; });
  const may = $derived(!!all?.may && !isPast());

  /** One change after the other. Gives how it is now, or null where it was not taken: then `no` says why. What lets something loose is asked once more,
   *  with what it means: onloose(means, to) hears that, and nothing was changed then. */
  function does(path, method, body, onloose) {
    const from = at, of = project, kind = is;
    waits++;
    return (line = line.then(async () => {
      if (from !== at && typeof body === 'function') return null; // what it was about is not there any more
      const before = all, asked = Date.now();
      no = said = '';
      try {
        const got = await ask(path, method, { project: of, ...(typeof body === 'function' ? body() : body) });
        keep(from, got, asked);
        if (from === at) { turn++; has = { at: from, is: got }; said = kind.news(before, got); }
        return got;
      } catch (why) {
        if (from !== at) return null;
        if (onloose && why.answer?.loose !== undefined) { onloose(why.message, why.answer.loose); return null; }
        no = why.message;
        read();
        return null;
      }
    }).finally(() => { waits--; }));
  }
  const give = (work, who, part, last = '') => busy || does(is.path, 'PUT', { work, who, part, last });
  let sure = $state.raw(null); // what goes back in the list and lets something loose: it waits for a word
  function back(what = {}) {
    if (busy) return;
    sure = null;
    if (what.list) does(LISTS, 'PUT', what);
    else does(`${is.path}/back`, 'POST', what, (means, to) => { sure = { what, means, to }; });
  }

  const changes = $derived(all ? is.changes(all) : []), changed = $derived(shows === 'skills' ? changes.length : all?.changed);
  function list(e) { const b = e.currentTarget.getBoundingClientRect(); lists = { x: b.right, y: b.bottom + 6 }; sure = null; }
  const file = $derived(all?.file), lies = $derived(!file ? '' : file.why ? t.notInGit(file.path, file.why) : file.waits ? t.soonInGit(file.path) : file.at && changes.length ? t.inGit(file.path, clockOf(file.at)) : '');
</script>

{#snippet actions()}
  {#if changed}<Button sign="reply" aria-haspopup="dialog" onclick={list}>{t.changed(changed)}</Button>{/if}
  <Button sign="records" label={t.log} href={to('records', '', '', { kind: 'settings' })} />
  {#if shows === 'roles' && may && all.mayAll && !project}<Button sun onclick={() => { no = ''; making = blank(); }}>{r.new}</Button>{/if}
  {#if shows === 'skills' && may && all.mayAll && !project}<Button sun onclick={() => { no = ''; making = noSkill(); }}>{t.skill.new}</Button>{/if}
  {#if shows === 'keys' && all?.projects.length && !all.off && !isPast()}<Button sun sign="plus" href={to('rules', 'keys', 'new')}>{t.key.new}</Button>{/if}
{/snippet}

<Page title={t.title} tabs={Object.entries(t.tabs).map(([id, label]) => ({ id, label, href: to('rules', id) }))} tab={shows} {actions} wide data-testid="rules">
  {#if isPast()}<p class="soft">{t.now}</p>{/if}
  {#if no && shows === 'who'}<p class="trouble" role="alert">{no}</p>{/if}
  {#if all}
    {#if shows === 'roles'}<Roles {all} {project} {id} {may} {busy} {no} {does} bind:making />
    {:else if shows === 'skills'}<Skills {all} {project} {id} {may} {busy} {no} {does} bind:making />
    {:else if shows === 'limits'}{#key at}<Limits {all} {project} at={id} {may} {busy} {no} {does} />{/key}
    {:else if shows === 'texts'}<Texts {all} {project} {id} {may} {busy} {no} {does} />
    {:else if shows === 'keys'}<Keys {all} {project} {id} past={isPast()} onread={read} />
    {:else}<WhoDoesWhat table={all} {project} {may} {busy} {no} {does} ongive={give} onback={(work, who) => back({ work, who })} />{/if}
    {#if lies}<p class="soft" class:trouble={!!file.why} data-testid="rules-file">{lies}</p>{/if}
  {:else if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else}<Waiting what={t.the} rows={8} />{/if}
  <div class="heard" role="status">{said}</div>
</Page>

{#if lists && changes.length}
  <Popover label={t.whatChanged} at={lists} end onclose={() => { lists = null; }} data-testid="rules-changed">
    <ul>
      {#each changes as one (one.name)}
        <li>
          <div><strong>{one.name}</strong><span class="clip">{one.is}</span>{#if one.was}<small class="clip">{t.was(one.was)}</small>{/if}<small>{t.by(one.by, one.at && clockOf(one.at))}</small></div>
          {#if may}<Button sign="reply" label={`${t.back}: ${one.name}`} {busy} onclick={() => back(one.back)} />{/if}
        </li>
      {/each}
    </ul>
    {#if sure}
      <div class="sure" role="alert"><p>{sure.means}</p><Button sun {busy} onclick={() => back({ ...sure.what, known: true })}>{sure.to ? t.limit.setTo(sure.to) : t.allBack}</Button> <Button onclick={() => { sure = null; }}>{t.limit.leave}</Button></div>
    {:else if may}<Button {busy} onclick={() => back(is.all)}>{t.allBack}</Button>{/if}
  </Popover>
{/if}

<style>
  p { margin-block: 0 var(--s3); }
  .soft { margin-block-start: var(--s3); color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  .trouble { color: var(--red); font-weight: var(--w-strong); }
  ul { margin: 0 0 var(--s2); padding: 0; list-style: none; }
  li { display: flex; align-items: center; justify-content: space-between; gap: var(--s2); padding: var(--s2); border-block-end: 1px solid var(--line); }
  li div { display: grid; min-width: 0; overflow-wrap: anywhere; }
  .clip { display: -webkit-box; overflow: hidden; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; }
  small { color: var(--soft); font-size: var(--small); }
  .sure { padding: var(--s2); border-radius: var(--round-s); background: var(--warn-wash); }
  .sure p { color: var(--warn); font-weight: var(--w-strong); }
</style>
