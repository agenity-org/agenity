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
-->
<script>
  import { untrack } from 'svelte';
  import RepoByAddress from '../v09/RepoByAddress.svelte';
  import SetupGit from './SetupGit.svelte';
  import { EMBEDDED, repositoriesOf, sameProject } from '../../lib/git.js';
  import './setup.css';

  let { git, recent = [], choice = $bindable(null), suggested = '', onaccounts = () => {} } = $props();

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
  <legend>Which project is it for?</legend>
  <label class="tick row"><input type="radio" name="project" checked={!!choice?.create} onchange={create} /> <b>A new project</b></label>
  {#if choice?.create}
    <div class="new">
      <label class="field">Name <input type="text" bind:value={choice.name} placeholder={suggested} autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
      {#if several}
        <label class="field">On which account
          <select bind:value={choice.account}>{#each git.accounts as a (a.id)}<option value={a.id}>{a.name}</option>{/each}</select>
        </label>
      {/if}
      {#if choice.account !== EMBEDDED}
        <label class="tick"><input type="checkbox" bind:checked={choice.private} /> Private. Only you and those you invite can see it.</label>
      {/if}
    </div>
  {/if}

  <label class="field">Search your projects <input type="search" bind:value={query} autocomplete="off" autocapitalize="off" spellcheck="false" /></label>
  <div class="list">
    {#if last.length}
      <h3>Last used</h3>
      {#each last as p (p.account + ' ' + p.full_name)}{@render row(p)}{/each}
    {/if}
    {#if others.length}
      <h3>{last.length ? 'All others' : 'Your projects'}</h3>
      {#each others.slice(0, MOST) as p (p.account + ' ' + p.full_name)}{@render row(p)}{/each}
      {#if others.length > MOST}<p>{others.length - MOST} more. Type a part of the name.</p>{/if}
    {/if}
    <p role="status">{looking ? 'Asking your Git accounts…' : last.length + others.length ? '' : query.trim() ? 'No project has this name.' : 'There is no project on your accounts yet.'}</p>
    {#each refused as r (r.name)}<p class="bad">{r.name}: {r.why}</p>{/each}
  </div>

  <div class="buttons">
    <button class="link" type="button" aria-expanded={byAddress} onclick={() => { byAddress = !byAddress; typed = null; }}>Another repository, by its address</button>
    <button class="link" type="button" aria-expanded={accounts} onclick={() => (accounts = !accounts)}>Git accounts</button>
  </div>
  {#if byAddress}<div class="more"><RepoByAddress bind:selectedRepo={typed} needsAccount /></div>{/if}
  {#if accounts}<div class="more"><SetupGit onchange={onaccounts} /></div>{/if}
</fieldset>

<style>
  fieldset { margin: 0 0 1rem; padding: 0.7rem 0.9rem; border: 1px solid var(--calm-border); border-radius: 10px; min-width: 0; }
  legend { padding: 0 0.3rem; font-weight: 700; }
  h3 { margin: 0.4rem 0 0.1rem; font-size: 0.8rem; color: var(--calm-fg-muted); }
  .row { padding: 0.35rem 0; color: var(--calm-fg); overflow-wrap: anywhere; }
  .row small { display: block; color: var(--calm-fg-muted); }
  .new, .more { margin: 0 0 0.8rem 1.65rem; }
  .more { margin: 0.6rem 0 0; }
  .list { max-height: 15rem; overflow-y: auto; }
  .list p { margin: 0.2rem 0; }
</style>
