<!--
  SetupGit: the Git accounts, and a way to add one. An account is a person on a Git server, not
  a project: two on the same server stand side by side. The one that is ticked is offered first
  for a new project.

  Props:
    onchange(words)  an account came or went; without words another one is offered first now
    within       { use, rows, label, oncancel }: it stands in the page of one connector, which has the heading (label is its ID) and the button. `use` says
                 what these accounts are for, `rows` are the other accounts of the same list
    adding       the form of a new account is open
    only         { kinds, others }: only the servers of these kinds, as on the page of one connector; others are the IDs of accounts that stand elsewhere
-->
<script>
  import { tick } from 'svelte';
  import Entry from './Entry.svelte';
  import GitAccountForm from './GitAccountForm.svelte';
  import GitApp from './GitApp.svelte';
  import { ask } from '../../lib/setup.js';
  import { APP_AGAIN, EMBEDDED, hostOf, howItWas, signInAt } from '../../lib/git.js';
  import './setup.css';
  import Button from '../../parts/Button.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import w from '../../words/setup.js';

  let { onchange = () => {}, only = null, within = null, adding: open = $bindable(false) } = $props();

  const g = w.git;
  const may = (kind) => !only || only.kinds.includes(kind);
  let git = $state(null);
  // What each Git service says of itself; one that was taken away says nothing any more.
  const serviceOf = (kind) => git?.services.find((s) => s.kind === kind);
  const KINDS = $derived((git?.services ?? []).filter((s) => may(s.kind)));
  const accounts = $derived((git?.accounts ?? []).filter((a) => may(a.kind) && !only?.others.includes(a.id))), servers = $derived((git?.servers ?? []).filter((s) => may(s.kind)));
  let error = $state('');
  const back = howItWas(); // from a sign-in at a Git server
  let news = $state(back?.good ? back.words : '');
  let trouble = $state(back && !back.good ? back.words : '');
  async function load() {
    error = '';
    try {
      git = (await ask('/setup')).git;
      if (!what && (trouble || !accounts.length)) what = brought();
      if (trouble && what) open = true;
      if (accounts.some((a) => a.app) && !looking) look(false);
    } catch (e) { error = e?.message || String(e); }
  }
  // What the service says of the Apps: first what is known here, then what it answers.
  let apps = $state([]);
  let looking = $state(false);
  const appOf = (a) => apps.find((one) => one.id === a.id);
  async function look(wanted) {
    looking = true;
    try {
      if (!apps.length) apps = (await ask('/git-apps')).apps;
      const now = (await ask('/git-apps/look', 'POST', { wanted: wanted || back?.how === 'app' && !news })).apps;
      if (back?.how === 'app' && !news) news = g.app.done(now);
      apps = now;
    } catch (e) { error = e?.message || String(e); } finally { looking = false; }
  }
  // Once, beside a token that sees everything at a service which has Apps: there is something better.
  const better = (kind) => `agenity-${kind}-better`;
  let saidNo = $state([]);
  const wants = (kind) => { try { return !saidNo.includes(kind) && !localStorage.getItem(better(kind)); } catch { return false; } };
  const old = $derived(open ? null : serviceOf(accounts.find((a) => !a.app && !a.installation && serviceOf(a.kind)?.app && wants(a.kind) && !git.accounts.some((b) => b.app && hostOf(b.address) === hostOf(a.address)))?.kind));
  function notNow() {
    const { kind } = old;
    saidNo = [...saidNo, kind];
    try { localStorage.setItem(better(kind), 'no'); } catch { /* then it says it again */ }
    adder?.focus();
  }
  let words = $state(null);
  $effect(() => { load().then(tick).then(() => { if (back) words?.focus(); }); }); // it can be far down in the settings

  let what = $state(null); // { kind, address, signIn } of the account to connect
  // The server that the installation brings is chosen already, until there is an account on it.
  const brought = () => {
    const s = servers.find((s) => !git.accounts.some((a) => hostOf(a.address) === hostOf(s.address)));
    return s ? of(s) : servers.length + KINDS.length === 1 ? (servers.length ? of(servers[0]) : { kind: KINDS[0].kind, address: '' }) : null;
  };
  const of = (s) => ({ kind: s.kind, address: s.address, signIn: s.sign_in ? s.id : '' });
  // Where the person of an account signs in again, for an account that began so.
  const door = (a) => a.sign_in && git.servers.find((s) => s.sign_in && s.kind === a.kind && hostOf(s.address) === hostOf(a.address));
  async function again(server) {
    news = trouble = '';
    try { await signInAt(server.id); } catch (e) { trouble = e?.message || String(e); }
  }
  const shows = $derived(open || (!within && !!git && !accounts.length));
  // The page of the connector opens the form and closes it.
  $effect(() => { if (within && git) { if (!open) what = null; else what ??= brought(); } });
  let adder = $state(null);

  async function changed(words) {
    open = false;
    what = null;
    trouble = '';
    news = words;
    await load();
    onchange(words);
    await tick();
    adder?.focus();
  }
  async function first(id) {
    error = '';
    try {
      git = (await ask('/setup', 'PUT', { git_account: id })).git;
      onchange();
    } catch (e) {
      error = e?.message || String(e);
      git = { ...git }; // the tick goes back
    }
  }
  const remove = (a) => async () => {
    await ask(`/git-providers/?id=${encodeURIComponent(a.id)}`, 'DELETE');
    await changed(g.removed(a.name));
  };
</script>

<div class="setup" data-testid="setup-git">
  {#if error}
    <p class="bad" role="alert">{error} <Button quiet onclick={load}>{w.again}</Button></p>
  {:else if !git}
    <Waiting what={w.git.waits} rows={2} />
  {:else if !within && !only && !git.accounts.length}
    <p>{g.none}</p>
  {/if}

  {#if accounts.length || within?.rows}
    <ul class="entries" aria-label={within ? undefined : g.list} aria-labelledby={within?.label}>
      {#each accounts as a (a.id)}
        <Entry name={a.name} about={a.id === EMBEDDED ? '' : [within?.use, a.app ? g.app.is : g.at(serviceOf(a.kind)?.name ?? a.kind, a.name.includes(hostOf(a.address)) ? '' : hostOf(a.address))].filter(Boolean).join(', ')} says={a.trouble ? g.down : a.rests ? g.rests : a.ended ? g.ended : ''} lines={[a.trouble || a.rests].filter(Boolean)} wrong={!!a.trouble || !!a.rests || a.ended} installation={a.installation} remove={remove(a)}>
          {#if git.accounts.length > 1}
            <label class="tick"><input type="radio" name="first-git-account" checked={git.default === a.id} onchange={() => first(a.id)} aria-label={g.forNewOn(a.name)} /> {g.forNew}</label>
          {/if}
          {#if appOf(a)}
            <GitApp app={appOf(a)} {looking} onlook={() => look(true)} onchanged={(now) => (apps = now)} />
          {/if}
          {#if a.app}
            {#if appOf(a)?.trouble?.some((t) => t.kind === 'gone')}
              <Button quiet aria-label={g.app.againFor(appOf(a).owner)} onclick={() => { open = true; news = ''; what = { kind: a.kind, address: a.address, owner: appOf(a).organization ? appOf(a).owner : '' }; }}>{g.app.again}</Button>
            {/if}
          {:else if door(a)}
            <Button quiet aria-label={g.signInFor(a.name)} onclick={() => again(door(a))}>{g.signIn}</Button>
          {:else if !a.installation && serviceOf(a.kind)}
            <Button quiet aria-label={g.newTokenFor(a.name)} onclick={() => { open = true; news = ''; what = { kind: a.kind, address: a.address, token: true }; }}>{g.newToken}</Button>
          {/if}
        </Entry>
      {/each}
      {@render within?.rows?.()}
    </ul>
  {/if}
  <div class="told" bind:this={words} tabindex="-1">
    <p role="status" hidden={!news}>{news}</p>
    {#if trouble}<p class="bad" role="alert">{trouble} {#if ['silent', 'other'].includes(back?.how)}<Button quiet href={APP_AGAIN}>{w.again}</Button>{/if}</p>{/if}
  </div>
  {#if old}
    <div class="better">
      <p>{g.app.better(old.name)}</p>
      <Button onclick={() => { what = { kind: old.kind, address: '' }; open = true; news = ''; }}>{g.app.change}</Button>
      <Button quiet onclick={notNow}>{g.app.notNow}</Button>
    </div>
  {/if}

  {#if !within && accounts.length && servers.length + KINDS.length}
    <p><Button bind:element={adder} quiet aria-expanded={shows} onclick={() => { open = !open; what = open ? brought() : null; news = ''; }}>{shows ? w.close : g.add}</Button></p>
  {/if}
  {#if git && shows}
    {#if servers.length + KINDS.length > 1}<div class="choices" role="group" aria-label={g.where}>
      {#each servers as s (s.id)}
        <button class="choice" type="button" aria-pressed={!!what && what.address === s.address} onclick={() => (what = of(s))}>{s.name} <small>{w.fromInstallation}</small></button>
      {/each}
      {#each KINDS as k (k.kind)}
        <button class="choice" type="button" aria-pressed={what?.kind === k.kind && !what.address} onclick={() => (what = { kind: k.kind, address: '' })}>{k.name} <small>{g.server(hostOf(k.address ?? ''), k.others)}</small></button>
      {/each}
    </div>{/if}
    {#if what}
      {#key what}
        <GitAccountForm service={serviceOf(what.kind) ?? { kind: what.kind, name: what.kind }} beside={git.beside} address={what.address} signIn={what.signIn} owner={what.owner} token={what.token} oncancel={within?.oncancel} onstale={load} onconnected={(a) => (a.left ? load().then(onchange) : changed(w.isConnected(a.name)))} />
      {/key}
    {:else if within?.oncancel}<p><Button quiet onclick={within.oncancel}>{w.cancel}</Button></p>{/if}
  {/if}
</div>

<style>
  .told:has(p:not([hidden])) { margin-block: var(--s2) var(--s4); } /* the ring of the keyboard lies around it, and not over the button below */
  .better { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); margin-block: var(--s3); }
  .better p { flex: 1 1 20rem; } /* what it offers stands at the end of its row, where there is room */
</style>
