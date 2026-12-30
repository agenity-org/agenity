<!--
  LeadStart: work begins with a conversation. The person writes what they want to one agent,
  the lead. It asks, and starts others when the work needs them (docs/adr/0013, 0014). Without agents it stands in place of the empty panes; later the
  button in the top bar opens it.

  What the lead runs on, its account and the project have defaults. A person sees them in two
  lines and can change them. The project is the one that the page is about, never another one; while there
  is none, the one of their last work. It is a repository on one of the Git accounts, or a new one that is
  made there when the message is sent.

  Props:
    sessions              as the workspace told them last
    onstarted(name, team) the lead runs and has the message
    onclose()             given where it is opened over something else
-->
<script>
  import Icon from '../Icon.svelte';
  import Face from '../chat/Face.svelte';
  import RunsOn from './RunsOn.svelte';
  import { EMPTY, leadOn, loadRegister } from '../../lib/register.js';
  import ProjectPicker from '../setup/ProjectPicker.svelte';
  import { ask, onSetupChanged } from '../../lib/setup.js';
  import { free, startLead, there, trustFolder } from '../../lib/lead.js';
  import { EMBEDDED, choiceOf, pathOf, repositoriesOf } from '../../lib/git.js';
  import { project as standing } from '../../lib/project.svelte.js';
  import { onDestroy, onMount, untrack } from 'svelte';
  import { aloud, askWays, waysNow } from '../../lib/aloud.svelte.js';
  import { spokenLanguage } from '../../lib/talk.js';
  import { listenerSays } from '../../lib/voice.js';
  import MicButton from './MicButton.svelte';

  let { sessions = [], onstarted = () => {}, onclose = null } = $props();

  const ME = 'lead';

  let says = $state('');
  let register = $state(EMPTY);
  let registerError = $state('');
  let read = $state(false);
  async function readRegister() {
    try { register = await loadRegister(); read = true; registerError = ''; } catch (e) { registerError = e?.message || String(e); }
  }
  $effect(() => { readRegister(); });

  let program = $state('');
  let model = $state('');
  let account = $state('');
  let runs = $state(false); // it can start with them
  let settled = $state(false);

  let git = $state(null);     // the accounts, as the setup says them
  let recent = $state([]);    // the projects of earlier work, the last one first
  let project = $state(null); // the choice of the person, see ProjectPicker
  let picks = $state(false);
  let gitError = $state('');
  async function readGit() {
    try {
      const [setup, earlier] = await Promise.all([ask('/setup'), ask('/repositories')]);
      git = setup.git;
      const on = (id) => git.accounts.find((a) => a.id === id);
      recent = (earlier.projects || []).filter((p) => on(p.account)).map((p) => {
        const full_name = pathOf(p.address);
        return { account: p.account, on: on(p.account).name, full_name, name: full_name.split('/').at(-1), clone_url: p.address };
      });
      const its = standing.first, there = standing.now ? its && choiceOf(its.repo_url || its.github_url, recent, git.accounts) : recent[0] && { ...recent[0] };
      if (!project || !on(project.account)) project = there || { create: true, account: git.default, name: '', private: true };
      gitError = '';
    } catch (e) { gitError = e?.message || String(e); }
  }
  onMount(() => { readGit(); return onSetupChanged(() => { readGit(); readRegister(); }); });

  // A phone begins a line with a capital letter, and people write spaces.
  const asName = (typed) => typed.trim().toLowerCase().replace(/[\s_]+/g, '-');
  const NAME = /^[a-z0-9][a-z0-9-]{2,39}$/;
  const newName = $derived(asName(project?.name || '') || nameFor(says));
  const named = $derived(!!project && (!project.create || NAME.test(newName)));
  const ready = $derived(runs && !!says.trim() && named);

  const mine = $derived(sessions.filter((s) => s.plan).sort((a, b) => (b.team === standing.now) - (a.team === standing.now)));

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

  let busy = $state(false);
  let error = $state('');
  let trust = $state(''); // the folder whose settings the person has to allow first
  let anyway = $state(false); // only memory is missing, and the person may start it all the same

  // Who is quicker than the page: what is sent before the accounts and the project are known
  // goes out as soon as they are.
  let waits = $state(false);
  const looks = $derived(!registerError && !gitError && (!read || !project || (!!leadOn(register) && !settled)));
  $effect(() => {
    if (!waits || (looks && !ready)) return;
    waits = false;
    untrack(start); // without an account it does nothing, and the form asks for one
  });

  async function start(all = {}) {
    if (!ready && looks && says.trim()) waits = true;
    if (!ready || busy || writes) return;
    busy = true;
    error = trust = '';
    anyway = false;
    const spoke = !!ear;
    quiet();
    try {
      const { names, used } = await there();
      if (project.create) project = await make(used); // a second try goes on in it
      const team = free(nameFor(project.name), used);
      const name = free(ME, (n) => names.includes(n));
      await startLead({ name, team, goal: says.trim(), project, program, model, account, anyway: all.anyway });
      if (spoke) aloud.start(name, [], `the lead of ${team}`); // the conversation goes on as it began
      onstarted(name, team);
    } catch (e) {
      error = e?.message || String(e);
      trust = e?.trust || '';
      anyway = !!e?.anyway;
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
        const { repo } = await ask('/repositories', 'POST', { account, name, private: closed });
        return { account, on, name, full_name: repo.full_name, clone_url: repo.clone_url };
      } catch (e) {
        if (e.status !== 409 || typed.trim() || n > 8) throw e;
      }
    }
  }

  async function allow() {
    try { await trustFolder(trust); } catch (e) { error = e.message; return; }
    return start();
  }

  // Speaking instead of typing. The words stand in the field, and the person sends them.
  let ear = $state(null);
  let hearing = $state(''); // what the service of this installation does with the sound: listens, hears or writes
  let listener = $state('');
  let deafWhy = $state('');
  const ways = $derived(waysNow());
  onMount(() => { askWays(); });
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
    {#if onclose}<button class="x" type="button" onclick={() => onclose()} aria-label="close"><Icon name="close" size={20} /></button>{/if}
    <h1 id="ws-start-title">What do you want to get done?</h1>
    <p>Your lead asks what it needs to know and begins. It starts more agents when the work needs them.</p>

    {#each mine as s (s.name)}
      <button class="on" type="button" onclick={() => onstarted(s.name, s.team)}><Face chat={{ ...s, lead: true }} size={28} /><span>Go on with <b>{s.name}</b> in {s.team}</span></button>
    {/each}

    <textarea rows="4" aria-labelledby="ws-start-title" bind:value={says} {onkeydown} disabled={busy || waits}
      placeholder="For example: a website for my coffee shop, with the menu and the opening hours"></textarea>

    {#if canSpeak}
      <p class="speak">
        <MicButton label={ear ? 'Stop listening' : 'Speak instead of typing'} pressed={!!ear} onclick={speak} disabled={busy} />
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
    {:else}
      <RunsOn chooses who={ME} says="Your lead is" what="the lead" {register} {readRegister} bind:program bind:model bind:account bind:ready={runs} bind:settled />
    {/if}

    {#if error}
      <p class="bad" role="alert">{error}{#if trust} <button class="link" type="button" onclick={allow} disabled={busy}>Trust this folder and start</button>{/if}{#if anyway} <button class="link" type="button" onclick={() => start({ anyway: true })} disabled={busy}>Start it anyway</button>{/if}</p>
    {/if}
    <div class="foot">
      <button class="go" type="button" onclick={start} disabled={!ready || busy || writes}>{busy || waits ? 'Your lead is starting…' : 'Send'}</button>
    </div>
  </div>
</section>

<style>
  .start {
    --accent-2: var(--calm-accent-text); --success: var(--calm-ok-text, #5fd75f); --warn: var(--calm-warn-text, #ffa500); --danger: var(--calm-danger-text, #e74c3c); --fg-faint: var(--fg-muted, #888);
    flex: 1 1 auto; min-height: 0; max-height: 100%; overflow: auto; display: flex; padding: 1.5rem 1rem; box-sizing: border-box;
  }
  .card { position: relative; box-sizing: border-box; margin: auto; width: 100%; max-width: 42rem; padding: 1.75rem 2rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 18px; color: var(--calm-fg); line-height: 1.55; }
  h1 { margin: 0 1.5rem 0.6rem 0; font-size: 1.45rem; font-weight: 700; letter-spacing: -0.01em; }
  p { margin: 0 0 1rem; color: var(--calm-fg-muted); }
  textarea { display: block; box-sizing: border-box; width: 100%; padding: 0.7rem 0.8rem; resize: vertical; font: inherit; color: var(--calm-fg); background: var(--calm-input); border: 1px solid var(--calm-border-strong); border-radius: 14px; }
  textarea::placeholder { color: var(--calm-fg-muted); opacity: 1; }
  textarea:focus-visible, .go:focus-visible, .link:focus-visible, .on:focus-visible, .x:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  .speak { display: flex; align-items: center; gap: 0 0.8rem; margin: 0.4rem 0 0; font-size: 0.85rem; }
  .project { margin: 0.7rem 0 0; font-size: 0.9rem; overflow-wrap: anywhere; }
  .bad { color: var(--danger); }
  .link { padding: 0.35rem 0.2rem; border: 0; background: none; color: var(--accent-2); font: inherit; font-size: 0.9rem; text-decoration: underline; cursor: pointer; }
  .on { display: flex; align-items: center; gap: 0.7rem; width: 100%; min-height: 48px; margin: 0 0 0.6rem; padding: 0.4rem 0.8rem; text-align: left; font: inherit; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 14px; cursor: pointer; }
  .on:hover { background: var(--calm-chip-hover); }
  .foot { display: flex; align-items: center; justify-content: space-between; gap: 1rem; flex-wrap: wrap; }
  .go { min-height: 44px; padding: 0 1.6rem; border: 0; border-radius: 12px; background: var(--calm-primary); color: var(--calm-on-primary); font: inherit; font-weight: 700; cursor: pointer; }
  .go:disabled { background: var(--calm-border); color: var(--calm-fg-muted); cursor: not-allowed; }
  .x { position: absolute; top: 0.8rem; right: 0.9rem; display: grid; place-items: center; width: 40px; height: 40px; padding: 0; border: 0; border-radius: 10px; background: none; color: var(--calm-fg-muted); cursor: pointer; }
  .x:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  @media (max-width: 480px) {
    .start { padding: 0; background: var(--calm-surface); }
    .card { margin: 0 auto auto; padding: 1.1rem 1rem; border: 0; border-radius: 0; }
    .go { width: 100%; }
    /* Safari enlarges the whole page when one taps into a field with smaller letters. */
    .start :global(:is(input:not([type='checkbox']), select, textarea)) { font-size: 16px !important; }
  }
</style>
