<!--
  LeadStart: work begins with a conversation. The person writes what they want to one agent,
  the lead. It asks, proposes who does what with which model, and starts the others after
  their yes (docs/adr/0003). Without agents it stands in place of the empty panes; later the
  button in the top bar opens it.

  What the lead runs on, its account and the project have defaults. A person sees them in two
  lines and can change them. The project is a repository on one of the Git accounts, or a new
  one that is made there when the message is sent.

  Props:
    sessions              as the workspace told them last
    onstarted(name, team) the lead runs and has the message
    onteam()              the person puts a team together without a lead
    onclose()             given where it is opened over something else
-->
<script>
  import Stage4AgentTypes from '../v09/Stage4AgentTypes.svelte';
  import Stage4Accounts from '../v09/Stage4Accounts.svelte';
  import { EMPTY, leadOn, loadRegister, loginOf, modelName } from '../../lib/register.js';
  import { NO_ANSWER } from '../../lib/answer.js';
  import ProjectPicker from '../setup/ProjectPicker.svelte';
  import { ask, onSetupChanged } from '../../lib/setup.js';
  import { EMBEDDED, pathOf, repositoriesOf } from '../../lib/git.js';
  import { onDestroy, onMount } from 'svelte';
  import { askService } from '../../lib/speech.js';
  import { aloud } from '../../lib/aloud.svelte.js';
  import { listenerSays, spokenLanguage, waysOf } from '../../lib/voice.js';

  let { sessions = [], onstarted = () => {}, onteam = () => {}, onclose = null } = $props();

  const API = '/api/v1';
  const ME = 'lead';
  const agents = [{ label: ME, role_id: 'tech-lead' }];

  let says = $state('');
  let register = $state(EMPTY);
  let registerError = $state('');
  async function readRegister() {
    try { register = await loadRegister(); registerError = ''; } catch (e) { registerError = e?.message || String(e); }
  }
  $effect(() => { readRegister(); });

  let types = $state({});
  let models = $state({});
  let accounts = $state({});
  let settling = $state(true); // which accounts there are is not known yet
  let chose = $state(false);   // the person changed the program or the model
  let options = $state(false);
  const best = $derived(leadOn(register));
  $effect(() => {
    if (!best || chose) return;
    types = { [ME]: best.program };
    models = { [ME]: best.model };
  });

  const program = $derived(register.programs.find((p) => p.id === types[ME]));
  const known = $derived(!!program && !settling);
  const connected = $derived(!!accounts[ME] || !!loginOf(register, types[ME]));

  let git = $state(null);     // the accounts, as the setup says them
  let recent = $state([]);    // the projects of earlier work, the last one first
  let project = $state(null); // the choice of the person, see ProjectPicker
  let picks = $state(false);
  let gitError = $state('');
  async function readGit() {
    try {
      const [setup, earlier] = await Promise.all([ask('/setup'), ask('/projects')]);
      git = setup.git;
      const on = (id) => git.accounts.find((a) => a.id === id);
      recent = (earlier.projects || []).filter((p) => on(p.account)).map((p) => {
        const full_name = pathOf(p.address);
        return { account: p.account, on: on(p.account).name, full_name, name: full_name.split('/').at(-1), clone_url: p.address };
      });
      if (!project || !on(project.account)) project = recent[0] ? { ...recent[0] } : { create: true, account: git.default, name: '', private: true };
      gitError = '';
    } catch (e) { gitError = e?.message || String(e); }
  }
  onMount(() => { readGit(); return onSetupChanged(() => { readGit(); readRegister(); }); });

  // A phone begins a line with a capital letter, and people write spaces.
  const asName = (typed) => typed.trim().toLowerCase().replace(/[\s_]+/g, '-');
  const NAME = /^[a-z0-9][a-z0-9-]{2,39}$/;
  const newName = $derived(asName(project?.name || '') || nameFor(says));
  const named = $derived(!!project && (!project.create || NAME.test(newName)));
  const ready = $derived(known && connected && !!says.trim() && named);

  const mine = $derived(sessions.filter((s) => s.plan));

  // The name of the new folder and of the team, out of the first words that say something.
  const EMPTY_WORDS = new Set('a an and are as at be can could do for from help i in is it me my of on our please so some that the this to us want we with would you your build create make need new'.split(' '));
  function nameFor(text) {
    const words = text.toLowerCase().normalize('NFKD').replace(/[^a-z0-9\s-]/g, '').split(/[\s-]+/).filter((w) => w && !EMPTY_WORDS.has(w));
    let name = '';
    for (const w of words) {
      if (name && name.length + w.length > 27) break;
      name = (name ? `${name}-${w}` : w).slice(0, 28);
    }
    return name.length < 3 || !/^[a-z]/.test(name) ? 'work' : name;
  }
  const free = (name, taken) => { for (let n = 1; ; n++) { const one = n === 1 ? name : `${name}-${n}`; if (!taken(one)) return one; } };

  let busy = $state(false);
  let error = $state('');
  let trust = $state(''); // the folder whose settings the person has to allow first

  async function read(path) {
    const r = await fetch(API + path);
    if (!r.ok) throw new Error(NO_ANSWER);
    return r.json();
  }
  const reason = (text) => { try { return JSON.parse(text).error || text; } catch { return text; } };

  async function start() {
    if (!ready || busy || writes) return;
    busy = true;
    error = trust = '';
    const spoke = !!ear;
    quiet();
    try {
      const [all, teams] = await Promise.all([read('/sessions'), read('/teams')]);
      const there = all.sessions || [];
      const used = (n) => there.some((s) => s.team === n || s.cwd?.endsWith('/' + n) || s.cwd?.endsWith('embedded-' + n))
        || (teams.teams || []).some((t) => (t.name || t) === n);
      if (project.create) project = await make(used); // a second try goes on in it
      const team = free(nameFor(project.name), used);
      const name = free(ME, (n) => there.some((s) => s.name === n));
      const r = await fetch(`${API}/sessions`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({
          name, team, goal: says.trim(), agent: types[ME], role: 'worker',
          cwd: `/home/chepherd/repos/${project.account === EMBEDDED ? project.name : project.full_name}`,
          provider_id: project.account,
          clone_url: project.account === EMBEDDED ? '' : project.clone_url,
          account_id: accounts[ME] || '', claude_token_id: accounts[ME] || '',
          stat_sheet: models[ME] ? { model_tier: models[ME] } : undefined,
        }),
      });
      if (!r.ok) {
        const text = await r.text();
        try { trust = JSON.parse(text).trust || ''; } catch {}
        throw new Error(reason(text) || `HTTP ${r.status}`);
      }
      if (spoke) aloud.start(team, []); // the conversation goes on as it began
      onstarted(name, team);
    } catch (e) {
      error = e?.message || String(e);
    } finally {
      busy = false;
    }
  }

  /** The new project as a repository. A name that the person wrote is taken as it is; one that
      the page made up gets a number when it is taken. */
  async function make(used) {
    const { account, name: typed, private: closed } = project;
    const on = git.accounts.find((a) => a.id === account).name;
    if (account === EMBEDDED) { // it is made there when the lead starts
      const names = (await repositoriesOf({ id: account, name: on })).map((p) => p.name);
      if (typed.trim() && names.includes(newName)) throw new Error(`There is a project ${newName} already. Choose it in the list, or take another name.`);
      const name = typed.trim() ? newName : free(newName, (n) => names.includes(n) || used(n));
      return { account, on, name, full_name: name, clone_url: '' };
    }
    for (let n = 1; ; n++) {
      const name = n === 1 ? newName : `${newName}-${n}`;
      try {
        const { repo } = await ask('/projects', 'POST', { account, name, private: closed });
        return { account, on, name, full_name: repo.full_name, clone_url: repo.clone_url };
      } catch (e) {
        if (e.status !== 409 || typed.trim() || n > 8) throw e;
      }
    }
  }

  async function allow() {
    const r = await fetch(`${API}/folders/trusted`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ folder: trust }) }).catch(() => null);
    if (r?.ok) return start();
    error = r ? reason(await r.text()) : NO_ANSWER;
  }

  // Speaking instead of typing. The words stand in the field, and the person sends them.
  let ear = $state(null);
  let hearing = $state(''); // what the service of this installation does with the sound: listens, hears or writes
  let listener = $state('');
  let deafWhy = $state('');
  let ways = $state.raw(null);
  onMount(async () => { ways = waysOf(await askService()); });
  const canSpeak = $derived(!!ways?.canListen(spokenLanguage().now));
  function speak() {
    if (ear) return quiet();
    let typed = says.trim();
    const write = (words) => { says = [typed, words].filter(Boolean).join(' '); };
    deafWhy = hearing = '';
    ways.ready();
    ear = ways.listen({ language: spokenLanguage().now, onWords: write, onSaid: (words) => { write(words); typed = says; deafWhy = ''; }, onListener: (name) => { listener = name; }, onState: (s) => { hearing = s; }, onNote: (words) => { hearing = ''; deafWhy = words; }, onQuiet: () => { ear = null; }, onTrouble: (why) => { ear = null; deafWhy = why; } });
  }
  const writes = $derived(!!ear && (hearing === 'hears' || hearing === 'writes')); // words are still to come
  function quiet() { ear?.(); ear = null; }
  onDestroy(quiet);

  function onkeydown(e) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); start(); }
  }
</script>

<section class="start" aria-labelledby="ws-start-title" data-testid="ws-start">
  <div class="card">
    {#if onclose}<button class="x" type="button" onclick={() => onclose()} aria-label="close">×</button>{/if}
    <h1 id="ws-start-title">What do you want to get done?</h1>
    <p>Tell your lead. It asks what it needs to know, then proposes who does what, with which model and for how much. It starts others only after your yes.</p>

    {#each mine as s (s.name)}
      <button class="on" type="button" onclick={() => onstarted(s.name, s.team)}>Go on with <b>{s.name}</b> in {s.team}</button>
    {/each}

    <textarea rows="4" aria-labelledby="ws-start-title" bind:value={says} {onkeydown} disabled={busy}
      placeholder="For example: a website for my coffee shop, with the menu and the opening hours"></textarea>

    {#if canSpeak}
      <p class="speak">
        <button class="link" type="button" aria-pressed={!!ear} onclick={speak} disabled={busy}>{ear ? 'Stop listening' : 'Speak instead of typing'}</button>
        <span role="status">{deafWhy} {#if ear}{hearing === 'hears' ? 'You are speaking.' : hearing === 'writes' ? 'Writing down what you said.' : 'Listening.'} {listenerSays(listener)}{/if}</span>
      </p>
    {/if}

    {#if gitError}
      <p class="bad" role="alert">Your Git accounts are not known: {gitError} <button class="link" type="button" onclick={readGit}>Try again</button></p>
    {:else if project}
      <p class="project">
        {#if project.create}
          {#if says.trim() || project.name}A new project, <b>{newName}</b>,{:else}A new project{/if} on {git.accounts.find((a) => a.id === project.account)?.name}.
        {:else}
          Project <b>{project.full_name}</b>{git.accounts.length > 1 ? ` on ${project.on}` : ''}.
        {/if}
        <button class="link" type="button" aria-expanded={picks} aria-label={picks ? 'Done with the project' : 'Change the project'} onclick={() => (picks = !picks)} disabled={busy}>{picks ? 'Done' : 'Change'}</button>
      </p>
      {#if !named}<p class="bad" role="status">The name of a project has 3 to 40 letters, digits or hyphens.</p>{/if}
      {#if picks}<ProjectPicker {git} {recent} bind:choice={project} suggested={nameFor(says)} onaccounts={readGit} />{/if}
    {/if}

    {#if registerError}
      <p class="bad" role="alert">Agenity did not say what is there: {registerError} <button class="link" type="button" onclick={readRegister}>Try again</button></p>
    {:else if program}
      <div class="part" hidden={!known || (connected && !options)}>
        {#if !connected}<h2>First connect your account. You need to do that only once.</h2>{/if}
        <div onchange={() => (chose = true)} hidden={!options}>
          <Stage4AgentTypes {register} {agents} bind:agentTypeOverrides={types} bind:agentModelOverrides={models} />
        </div>
        {#key types[ME]}
          <Stage4Accounts bare {register} changed={readRegister} {agents} agentTypeOverrides={types} agentModelOverrides={models} bind:accounts bind:loading={settling} />
        {/key}
      </div>
      <p class="runs">
        Your lead is {program.name}{models[ME] ? ` with ${modelName(register, types[ME], models[ME])}` : ''}.
        <button class="link" type="button" aria-expanded={options} aria-label={options ? 'Done with the lead' : 'Change the lead'} onclick={() => (options = !options)}>{options ? 'Done' : 'Change'}</button>
      </p>
    {/if}

    {#if error}
      <p class="bad" role="alert">{error}{#if trust} <button class="link" type="button" onclick={allow} disabled={busy}>Trust this folder and start</button>{/if}</p>
    {/if}
    <div class="foot">
      <button class="go" type="button" onclick={start} disabled={!ready || busy || writes}>{busy ? 'Your lead is starting…' : 'Send'}</button>
      <button class="link" type="button" onclick={() => onteam()}>Put a team together yourself</button>
    </div>
  </div>
</section>

<style>
  .start {
    --accent-2: var(--calm-accent-2-text, #87ceeb); --success: var(--calm-ok-text, #5fd75f); --warn: var(--calm-warn-text, #ffa500); --danger: var(--calm-danger-text, #e74c3c); --fg-faint: var(--fg-muted, #888);
    flex: 1 1 auto; min-height: 0; max-height: 100%; overflow: auto; display: flex; padding: 1.5rem 1rem; box-sizing: border-box;
  }
  .card { position: relative; box-sizing: border-box; margin: auto; width: 100%; max-width: 42rem; padding: 1.75rem 2rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 14px; color: var(--calm-fg); line-height: 1.55; }
  h1 { margin: 0 1.5rem 0.6rem 0; font-size: 1.45rem; font-weight: 700; letter-spacing: -0.01em; }
  h2 { margin: 0 0 0.4rem; font-size: 0.95rem; }
  p { margin: 0 0 1rem; color: var(--calm-fg-muted); }
  textarea { display: block; box-sizing: border-box; width: 100%; padding: 0.7rem 0.8rem; resize: vertical; font: inherit; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border); border-radius: 10px; }
  textarea::placeholder { color: var(--calm-fg-muted); opacity: 1; }
  textarea:focus-visible, .go:focus-visible, .link:focus-visible, .on:focus-visible, .x:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  .part { margin: 0 0 1rem; padding: 0.8rem 0.9rem; border: 1px solid var(--calm-border); border-radius: 10px; }
  .part[hidden] { display: none; }
  /* The steps of the wizard stand here without their headings. */
  .part :global(:is(.stage4, .stage4at)) { padding: 0; }
  .part :global(:is(.stage4, .stage4at) > :is(h2, .lead, .head)) { display: none; }
  .part :global(::placeholder) { color: var(--fg-muted, #888); opacity: 1; }
  .speak { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 0.8rem; margin: 0.4rem 0 0; font-size: 0.85rem; }
  .runs, .project { margin-bottom: 1rem; font-size: 0.9rem; overflow-wrap: anywhere; }
  .project { margin: 0.7rem 0 0; }
  .bad { color: var(--danger); }
  .link { padding: 0.35rem 0.2rem; border: 0; background: none; color: var(--accent-2); font: inherit; font-size: 0.9rem; text-decoration: underline; cursor: pointer; }
  .on { display: block; width: 100%; margin: 0 0 0.6rem; padding: 0.6rem 0.8rem; text-align: left; font: inherit; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border); border-radius: 10px; cursor: pointer; }
  .foot { display: flex; align-items: center; justify-content: space-between; gap: 1rem; flex-wrap: wrap; }
  .go { min-height: 44px; padding: 0 1.6rem; border: 0; border-radius: 10px; background: var(--calm-accent) linear-gradient(135deg, var(--calm-accent), color-mix(in srgb, var(--calm-accent-2) 60%, var(--calm-accent))); color: #06121f; font: inherit; font-weight: 700; cursor: pointer; }
  .go:disabled { background: var(--calm-border); color: var(--calm-fg-muted); cursor: not-allowed; }
  .x { position: absolute; top: 0.8rem; right: 0.9rem; width: 2.2rem; height: 2.2rem; border: 0; background: none; color: var(--calm-fg-muted); font-size: 1.3rem; cursor: pointer; }
  @media (max-width: 480px) {
    .start { padding: 0.6rem; }
    .card { padding: 1.1rem 1rem; }
    .go { width: 100%; }
    /* Safari enlarges the whole page when one taps into a field with smaller letters. */
    .start :global(:is(input:not([type='checkbox']), select, textarea)) { font-size: 16px !important; }
  }
</style>
