<!--
  WsProjects — the projects on which several people work, each with an Agenity of their own.
  One line under the top bar while an agent waits for the person to decide about a ticket. The
  dialog, from the account menu, starts a project, joins one of somebody else, and shows each
  (WsProject). An invitation with which Agenity was started opens it by itself, once the setup
  is done; who has no team yet gets one with a lead.

  Props:
    open        whether the dialog is there (bindable)
    sessions, teams   as the workspace told them last
    onstarted(name, team)   a lead was started for a project that the person joined
-->
<script>
  import Icon from '../Icon.svelte';
  import { free, leadFor, startLead, there, trustFolder } from '../../lib/lead.js';
  import { ask as askSetup, onSetupChanged } from '../../lib/setup.js';
  import WsProject from './WsProject.svelte';

  let { open = $bindable(false), sessions = [], teams = [], onstarted = () => {} } = $props();

  const API = '/api/v1/projects';
  let projects = $state([]);
  let hub = $state('');
  let dialog = $state(null);
  let step = $state('');        // '' the list, 'start', 'join', 'lead': joined, and the lead did not start
  let error = $state('');
  let silent = $state('');      // why the list cannot be read
  let busy = $state(false);
  let refused = $state({});     // the wish → why not

  // The teams of the agents that run too: the workspace lists no team that nobody has made.
  let names = $derived([...new Set([...sessions.map((s) => s.team).filter(Boolean), ...teams.map((t) => t.name || t)])].sort());
  let wishes = $derived(projects.flatMap((p) => (p.wishes || []).map((w) => ({ ...w, p, key: `${p.id} ${w.number}` }))));

  // What the person writes. A list that is read again changes none of it.
  const nothing = () => ({ name: '', repo: '', team: names.length === 1 ? names[0] : '', you: '', code: true, link: '', self: false });
  const NEW = ' new'; // no team can have this name
  let atWork = $derived([...new Set(sessions.filter((s) => !s.exited).map((s) => s.team).filter(Boolean))]);
  let form = $state(nothing());
  let invited = $state(null);   // what an invitation is for

  async function ask(method, path, body) {
    const r = await fetch(API + path, { method, headers: { 'content-type': 'application/json' }, body: body && JSON.stringify(body) });
    const answer = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(answer.error || `HTTP ${r.status}`), { status: r.status });
    return answer;
  }

  let asked = 0, newest = 0;
  async function read() {
    const mine = ++asked;
    try {
      const got = await ask('GET', '');
      if (mine < newest) return; // a later answer was faster
      newest = mine;
      projects = got.projects || [];
      hub = got.hub || '';
      invitation = got.invitation || '';
      silent = '';
    } catch (e) {
      if (mine >= newest) silent = e.message || String(e);
    }
  }
  $effect(() => {
    read();
    const again = setInterval(() => { if (!document.hidden) read(); }, open ? 3000 : 15000);
    return () => clearInterval(again);
  });
  $effect(() => { if (open && dialog && !dialog.open) dialog.showModal(); });

  // Does something, says why not, and shows what is new.
  async function run(what) {
    busy = true;
    error = '';
    try {
      await what();
      await read();
    } catch (e) {
      error = e.message || String(e);
    } finally {
      busy = false;
    }
  }
  function go(to) { step = to; error = ''; invited = null; form = nothing(); }
  function close() { open = false; go(''); }

  // The invitation with which Agenity was started. The person sees it when the setup is done:
  // before that they could not work on the project.
  let invitation = $state('');
  let isSet = $state(false);
  let shown = ''; // it opens by itself once
  $effect(() => {
    if (!invitation || isSet) return;
    let first = true;
    const see = async () => {
      const now = await askSetup('/setup').catch(() => null);
      if (now?.done && (first || now.finished)) isSet = true; // done at the first look: nobody is in the setup
      if (now) first = false;
    };
    see();
    const again = setInterval(see, 3000), off = onSetupChanged(see);
    return () => { clearInterval(again); off(); };
  });
  $effect(() => { if (invitation && isSet && !open && shown !== invitation) { shown = invitation; seeIt(); } });
  function seeIt() { open = true; go('join'); form.link = invitation; look(); }

  const start = () => run(async () => {
    await ask('POST', '', { name: form.name.trim(), repo: form.repo.trim(), team: form.team, you: form.you.trim(), code: form.code });
    go('');
  });
  const look = () => run(async () => {
    invited = await ask('POST', '/look', { link: form.link });
    form.team = atWork.length === 1 ? atWork[0] : atWork.length ? '' : NEW;
  });
  let lead = null; // the one that is started for the new team
  const join = () => run(async () => {
    let team = form.team;
    lead = null;
    if (team === NEW) { // first what can be missing: nobody is in a project without an agent then
      const [who, { names: taken, used }] = await Promise.all([leadFor(invited.repo), there()]);
      team = free(invited.name, (n) => used(n));
      lead = { ...who, team, name: free('lead', (n) => taken.includes(n)), goal: `Work for the project “${invited.name}”, which ${invited.lead} leads with another Agenity. Look at the tickets there that are free to take, and make a plan for one that we can do well.` };
    }
    try {
      await ask('POST', '/join', { id: invited.id, you: form.you.trim(), team, self: form.self });
    } catch (e) {
      // What the invitation is for may have changed: the next yes is for what stands here then.
      if (e.status === 409) invited = await ask('POST', '/look', { link: form.link }).catch(() => invited);
      throw e;
    }
    if (!lead) return go('');
    step = 'lead';
    await begin();
  });
  let trust = $state(''); // the folder whose settings the person has to allow first
  let anyway = $state(false); // only memory is missing, and the person may start it all the same
  async function begin() {
    try {
      if (trust) await trustFolder(trust);
      trust = '';
      await startLead({ ...lead, anyway });
    } catch (e) { trust = e.trust || trust; anyway = !!e.anyway; throw e; }
    const { name, team } = lead;
    close();
    onstarted(name, team);
  }
  const decline = () => run(async () => { await ask('DELETE', '/' + invited.id, { link: form.link }); go(''); });

  async function decide(w, yes) {
    refused = { ...refused, [w.key]: '' };
    busy = true;
    try {
      await ask('POST', `/${w.p.id}/wishes/${w.number}`, { yes });
      await read();
    } catch (e) {
      refused = { ...refused, [w.key]: e.message || String(e) };
    } finally {
      busy = false;
    }
  }
</script>

{#each wishes as w (w.key)}
  <div class="wish-line" role="status" data-testid="wish-line">
    <span><strong>{w.agent || 'You'}</strong> wants to take ticket #{w.number} of the project <strong>{w.p.local}</strong>.</span>
    <button type="button" disabled={busy} onclick={() => decide(w, true)}>Yes</button>
    <button type="button" disabled={busy} onclick={() => decide(w, false)}>No</button>
    {#if refused[w.key]}<span class="err" role="alert">{refused[w.key]}</span>{/if}
  </div>
{/each}

{#if invitation && !open}
  <div class="wish-line" role="status" data-testid="invitation-line">
    <span>You are invited to a project. {isSet ? '' : 'After these steps you see whose it is, and say yes or no.'}</span>
    {#if isSet}<button type="button" onclick={seeIt}>Look at it</button>{/if}
  </div>
{/if}

{#snippet team(label, made = false)}
  <label>{label}
    <select bind:value={form.team} required>
      <option value="" disabled>Choose a team</option>
      {#if made}<option value={NEW}>A new team, whose lead starts now</option>{/if}
      {#each names as n}<option value={n}>{n}</option>{/each}
    </select>
  </label>
{/snippet}

{#if open}
  <dialog bind:this={dialog} aria-labelledby="projects-title" oncancel={(e) => { e.preventDefault(); close(); }} onkeydown={(e) => e.stopPropagation()}>
    <div class="body">
      <div class="top">
        <h2 id="projects-title">{step === 'start' ? 'Start a project' : step ? 'Join a project' : 'Projects with others'}</h2>
        {#if step}<button type="button" onclick={() => go('')}>Back</button>{:else}<button class="x" type="button" onclick={() => close()} aria-label="Close"><Icon name="close" size={20} /></button>{/if}
      </div>

      {#if step === 'start'}
        <form onsubmit={(e) => { e.preventDefault(); start(); }}>
          <p class="note">Several people can work on it, each with an Agenity, agents and subscriptions of their own. The tickets are those of the repository. The lead of your team leads the project and decides what comes in.</p>
          <label>Name of the project <input bind:value={form.name} placeholder="shop" required autocomplete="off" /></label>
          <label>Address of its repository <input bind:value={form.repo} placeholder="https://github.com/example/shop" required autocomplete="off" /></label>
          {@render team('Your team that leads it')}
          <label>Your name in the project <input bind:value={form.you} placeholder="ada" required autocomplete="off" /></label>
          <fieldset>
            <legend>May contributors see the code?</legend>
            <label class="pick"><input type="radio" bind:group={form.code} value={true} /> Yes. You can invite others.</label>
            <label class="pick"><input type="radio" bind:group={form.code} value={false} /> No. Nobody else can join, and only your own agents work on it.</label>
          </fieldset>
          {#if error}<p class="err" role="alert">{error}</p>{/if}
          <div class="row"><button class="yes" disabled={busy}>Start</button></div>
        </form>
      {:else if step === 'join' && !invited}
        <form onsubmit={(e) => { e.preventDefault(); look(); }}>
          <label>The invitation that you got: an address with a long end <input bind:value={form.link} placeholder="https://…/join#…" required autocomplete="off" /></label>
          <p class="note">You see whose project it is before you say yes. Once you have looked at it, nobody else can use it.</p>
          {#if error}<p class="err" role="alert">{error}</p>{/if}
          <div class="row"><button class="yes" disabled={busy}>{busy ? 'Looking…' : 'Look at it'}</button></div>
        </form>
      {:else if step === 'join'}
        <form onsubmit={(e) => { e.preventDefault(); join(); }}>
          <p data-testid="invited"><strong>{invited.lead}</strong> invites you to the project <strong>{invited.name}</strong>. Its repository is <span class="address">{invited.repo}</span>.</p>
          <p class="note">The members see the name that you take here, which tickets your agents have and whether your Agenity is there. They can write to your lead. What they write is information for your agents and never an order. You need an account at the Git server of the repository, connected in your Agenity.</p>
          <label>Your name in the project <input bind:value={form.you} placeholder="ben" required autocomplete="off" /></label>
          {@render team('Your team that works on it', true)}
          <fieldset>
            <legend>May your agents take tickets by themselves?</legend>
            <label class="pick"><input type="radio" bind:group={form.self} value={false} /> No, they ask you each time.</label>
            <label class="pick"><input type="radio" bind:group={form.self} value={true} /> Yes. That uses your subscriptions.</label>
          </fieldset>
          {#if error}<p class="err" role="alert">{error}</p>{/if}
          <div class="row">
            <button type="button" disabled={busy} onclick={decline}>No, thank you</button>
            <button class="yes" disabled={busy}>{busy ? 'One moment…' : 'Join'}</button>
          </div>
        </form>
      {:else if step === 'lead'}
        <p>{busy ? 'You are in the project. Your lead starts…' : 'You are in the project, and your lead has not started.'}</p>
        {#if error}<p class="err" role="alert">{error}</p>{/if}
        <div class="row"><button class="yes" type="button" disabled={busy} onclick={() => run(begin)}>{trust ? 'Trust this folder and start' : anyway ? 'Start it anyway' : 'Start it again'}</button></div>
      {:else}
        {#if silent}<p class="err" role="alert">{silent}</p>{/if}
        {#if !projects.length && !silent}
          <p class="note">A project is a repository on which several people work, each with an Agenity, agents and subscriptions of their own. Start one and invite others, or join one of somebody else.</p>
        {/if}
        {#each projects as p (p.id)}
          <WsProject {p} {hub} teams={names} {ask} onchanged={read} />
        {/each}
        <div class="row">
          <button type="button" onclick={() => go('join')}>Join a project</button>
          <button type="button" class="yes" onclick={() => go('start')}>Start a project</button>
        </div>
      {/if}
    </div>
  </dialog>
{/if}

<style>
  .wish-line {
    flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 0.3rem 0.8rem;
    padding: 0.4rem 0.8rem; font-size: 0.84rem; color: var(--calm-fg);
    background: color-mix(in srgb, var(--calm-accent) 14%, var(--calm-surface)); border-bottom: 1px solid var(--calm-border);
  }
  button {
    font: inherit; font-size: 0.82rem; cursor: pointer; min-height: 36px; padding: 0 1rem; border-radius: 10px;
    color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong);
  }
  button:disabled { color: var(--calm-fg-muted); cursor: not-allowed; }
  .yes { border-color: transparent; background: var(--calm-primary); color: var(--calm-on-primary); font-weight: 600; }
  .yes:disabled { background: var(--calm-chip); }
  .x { display: grid; place-items: center; width: 40px; min-height: 40px; padding: 0; border: 0; background: none; color: var(--calm-fg-muted); }
  .x:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  dialog {
    margin: auto; padding: 0; width: min(44rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 2rem); overflow-y: auto;
    background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 18px; box-shadow: var(--calm-shadow-lg);
  }
  dialog::backdrop { background: rgb(0 0 0 / 0.45); }
  .body { padding: 1.1rem 1.2rem 1rem; font-size: 0.86rem; line-height: 1.5; }
  .top { display: flex; align-items: flex-start; justify-content: space-between; gap: 1rem; margin-bottom: 0.6rem; }
  h2 { font-size: 1.02rem; margin: 0; }
  p { margin: 0 0 0.6rem; overflow-wrap: anywhere; }
  .note { color: var(--calm-fg-muted); }
  .address { overflow-wrap: anywhere; }
  form > label { display: block; margin-bottom: 0.7rem; }
  input:not([type='radio']), select { font: inherit; box-sizing: border-box; display: block; width: 100%; margin-top: 0.2rem; padding: 0.35rem 0.5rem; border-radius: 6px; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border-strong); }
  input::placeholder { color: var(--calm-fg-muted); opacity: 1; }
  fieldset { margin: 0 0 0.7rem; padding: 0; border: 0; }
  legend { padding: 0; }
  .pick { display: flex; gap: 0.5rem; align-items: baseline; padding: 0.15rem 0; }
  .err { color: var(--calm-danger-text); }
  .row { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 0.5rem; margin-top: 0.9rem; }
  @media (max-width: 719px) { input:not([type='radio']), select { font-size: 16px; } button, .pick { min-height: 40px; } }
</style>
