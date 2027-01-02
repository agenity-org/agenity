<!--
  ProjectPicker: the project for a piece of work. It is a repository that one of the connected
  accounts sees, or a new one on an account.

  Props:
    git        accounts and default, as GET /api/v1/setup says them
    recent     the projects of earlier work, the last one first
    choice     $bindable: { create, account, name, private } for a new one, else
               { account, name, full_name, clone_url } (repositoriesOf in lib/git.js)
    suggested  the name of a new one, until the person writes another
    onaccounts() the Git accounts are others now
    there      only one that is there already, no new one
-->
<script>
  import { untrack } from 'svelte';
  import RepoByAddress from './RepoByAddress.svelte';
  import SetupGit from './SetupGit.svelte';
  import { ask } from '../../lib/setup.js';
  import { EMBEDDED, hostOf, repositoriesOf, sameProject } from '../../lib/git.js';
  import './setup.css';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import words from '../../words/setup.js';

  let { git, recent = [], choice = $bindable(null), suggested = '', onaccounts = () => {}, there = false } = $props();

  const w = words.project;
  const MOST = 50; // rows; for more of them there is the search
  let found = $state([]);
  let refused = $state([]); // { name, why } of the accounts that do not answer
  let looking = $state(0);
  let turn = 0;
  async function look(accounts) {
    const mine = ++turn;
    looking = accounts.length;
    found = refused = [];
    await Promise.all(accounts.map(async (a) => {
      try {
        const more = await repositoriesOf(a);
        if (mine === turn) found = [...found, ...more];
      } catch (e) {
        if (mine === turn) refused = [...refused, { name: a.name, why: e?.message || String(e) }];
      }
      if (mine === turn) looking -= 1;
    }));
  }
  $effect(() => { const accounts = git.accounts; untrack(() => look(accounts)); });

  let query = $state('');
  const fits = (p) => { const q = query.trim().toLowerCase(); return !q || p.full_name.toLowerCase().includes(q); };
  const last = $derived(recent.filter(fits));
  const others = $derived(found.filter((p) => fits(p) && !recent.some((r) => sameProject(r, p))).sort((a, b) => a.full_name.localeCompare(b.full_name)));
  const several = $derived(git.accounts.length > 1);
  const madeThere = $derived(choice?.create && git.accounts.find((a) => a.app && a.id === choice.account)); // Agenity makes none there
  async function lookThere() { // the person has just made it, and let Agenity in
    looking = 1;
    try { await ask('/git-apps/look', 'POST', { wanted: true }); } catch { /* the list says why */ }
    look(git.accounts);
  }

  let byAddress = $state(false);
  let typed = $state(null);
  $effect(() => {
    if (!byAddress) return;
    const t = typed;
    untrack(() => { if (t?.token_id) choice = { account: t.token_id, on: git.accounts.find((a) => a.id === t.token_id)?.name ?? '', name: t.full_name.split('/').at(-1), full_name: t.full_name, clone_url: t.clone_url }; });
  });
  let accounts = $state(false);

  function create() { choice = { create: true, account: git.default, name: '', private: true }; }
</script>

{#snippet row(p)}
  <label class="tick row">
    <input type="radio" name="project" checked={!choice?.create && sameProject(choice, p)} onchange={() => (choice = { ...p })} />
    <span><b>{p.full_name}</b>{#if several}<small>{p.on}</small>{/if}</span>
  </label>
{/snippet}

<fieldset class="setup" data-testid="project-picker">
  <legend>{w.title}</legend>
  {#if !there}<label class="tick row"><input type="radio" name="project" checked={!!choice?.create} onchange={create} /> <b>{w.create}</b></label>{/if}
  {#if choice?.create}
    <div class="new">
      <Field label={w.name}><input type="text" bind:value={choice.name} placeholder={suggested} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
      {#if several}
        <Field label={w.account}><select bind:value={choice.account}>{#each git.accounts as a (a.id)}<option value={a.id}>{a.name}</option>{/each}</select></Field>
      {/if}
      {#if madeThere}
        <p>{words.git.app.makeWhy(git.services.find((s) => s.kind === madeThere.kind)?.name ?? hostOf(madeThere.address))}</p>
        {#if madeThere.new}<Button href="{madeThere.new}{madeThere.new.includes('?') ? '&' : '?'}name={encodeURIComponent(choice.name || suggested)}" target="_blank" rel="noopener noreferrer">{words.git.app.make(hostOf(madeThere.address))}</Button>{/if}
        <Button quiet onclick={lookThere}>{words.git.app.look}</Button>
      {:else if choice.account !== EMBEDDED}
        <label class="tick"><input type="checkbox" bind:checked={choice.private} /> {w.private}</label>
      {/if}
    </div>
  {/if}

  <Field label={w.search}><input type="search" bind:value={query} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
  <div class="list">
    {#if last.length}
      <h3>{w.last}</h3>
      {#each last as p (p.account + ' ' + p.full_name)}{@render row(p)}{/each}
    {/if}
    {#if others.length}
      <h3>{last.length ? w.others : w.yours}</h3>
      {#each others.slice(0, MOST) as p (p.account + ' ' + p.full_name)}{@render row(p)}{/each}
      {#if others.length > MOST}<p>{w.more(others.length - MOST)}</p>{/if}
    {/if}
    <p role="status">{looking ? w.asking : last.length + others.length ? '' : query.trim() ? w.noneOfName : w.none}</p>
    {#each refused as r (r.name)}<p class="bad">{r.name}: {r.why}</p>{/each}
  </div>

  <div class="buttons">
    <Button quiet aria-expanded={byAddress} onclick={() => { byAddress = !byAddress; typed = null; }}>{w.byAddress}</Button>
    <Button quiet aria-expanded={accounts} onclick={() => (accounts = !accounts)}>{w.accounts}</Button>
  </div>
  {#if byAddress}<div class="more"><RepoByAddress bind:selectedRepo={typed} needsAccount /></div>{/if}
  {#if accounts}<div class="more"><SetupGit onchange={onaccounts} /></div>{/if}
</fieldset>

<style>
  fieldset { min-width: 0; margin: var(--s1) 0 var(--s4); padding: var(--s4); border: 0; background: var(--tint); }
  legend { float: left; width: 100%; padding: 0; margin-bottom: var(--s2); font-weight: var(--w-strong); }
  legend + * { clear: both; }
  h3 { margin: var(--s3) 0 var(--s1); font-size: var(--small); color: var(--soft); }
  .row small { display: block; color: var(--soft); }
  .new { margin: 0 0 var(--s4) 32px; }
  .more { margin-top: var(--s3); padding: var(--s4); background: var(--ground); }
  .list { max-height: 17rem; margin: var(--s2) 0; overflow-y: auto; overscroll-behavior: contain; }
</style>
