<!--
  AddAgent: one more agent in a team, without asking its lead. The person says what it answers
  for. Its name, its program, its model and its account have defaults, and it works on the
  repository of the team.

  Props:
    team            the name of the team
    sessions        as the workspace told them last
    onclose(name)   it is closed; name is the agent that was started, if one was
-->
<script>
  import { onMount } from 'svelte';
  import RunsOn from './RunsOn.svelte';
  import { EMPTY, loadRegister } from '../../lib/register.js';
  import { besideIn, free, nameFault, startAgent, there, trustFolder } from '../../lib/lead.js';
  import { ask } from '../../lib/setup.js';

  let { team, sessions = [], onclose = () => {} } = $props();

  let register = $state(EMPTY);
  let roles = $state(null);
  let taken = $state([]); // the names of all agents, the ones that do not run too
  let broken = $state(''); // what there is could not be read
  async function readRegister() { register = await loadRegister(undefined, team); }
  async function read() {
    broken = '';
    try {
      const [all, now] = await Promise.all([ask('/roles'), there(), readRegister()]);
      roles = (all.roles ?? all).slice().sort((a, b) => (a.sort_order ?? 999) - (b.sort_order ?? 999));
      taken = now.names;
    } catch (e) { broken = e?.message || String(e); }
  }
  onMount(read);

  let chosen = $state([]); // roles, by their IDs, the one that was ticked first before the others
  const beside = $derived(besideIn(sessions, team));

  // The name follows the first role until the person writes one.
  let typed = $state(null);
  const usual = $derived(free((chosen[0] ?? 'agent').replace(/-(developer|engineer|sre)$/, '').replace(/^code-/, ''), (n) => taken.includes(n)));
  const name = $derived((typed ?? usual).trim());
  const fault = $derived(nameFault(name, taken));

  let program = $state('');
  let model = $state('');
  let account = $state('');
  let runs = $state(false);
  const ready = $derived(runs && !!beside && !!chosen.length && !fault);

  let busy = $state(false);
  let error = $state('');
  let trust = $state(''); // the folder whose settings the person has to allow first
  let anyway = $state(false); // only memory is missing, and the person may start it all the same
  async function start(all = {}) {
    if (!ready || busy) return;
    busy = true;
    error = trust = '';
    anyway = false;
    try {
      await startAgent({ name, team, roles: chosen, beside: beside.name, program, model, account, anyway: all.anyway });
      onclose(name);
    } catch (e) {
      error = e?.message || String(e);
      trust = e?.trust || '';
      anyway = !!e?.anyway;
    } finally {
      busy = false;
    }
  }
  async function allow() {
    try { await trustFolder(trust); } catch (e) { error = e.message; return; }
    return start();
  }
</script>

<section class="add" aria-labelledby="ws-add-title" data-testid="add-agent">
  <div class="card setup">
    <button class="x" type="button" onclick={() => onclose()} aria-label="close">×</button>
    <h1 id="ws-add-title">Add an agent to {team}</h1>
    {#if broken}
      <p class="bad" role="alert">{broken} <button class="link" type="button" onclick={read}>Try again</button></p>
    {:else if !beside}
      <p role="status">Nobody works in this team, so it has no project yet. Begin with “New work”: the lead that you get there starts the others.</p>
    {:else if roles}
      <p>It works on the same project as {beside.name}.{beside.plan ? ` You do not have to do this: ${beside.name} starts the agents that the work needs. If you add one yourself, tell ${beside.name} about it.` : ''}</p>
      <fieldset>
        <legend>What does it answer for?</legend>
        <div class="roles">
          {#each roles as r (r.id)}
            <label class="tick" title={r.description}><input type="checkbox" checked={chosen.includes(r.id)} onchange={(e) => (chosen = e.currentTarget.checked ? [...chosen, r.id] : chosen.filter((id) => id !== r.id))} disabled={busy} /> {r.name}</label>
          {/each}
        </div>
      </fieldset>
      <label class="field">Its name
        <input type="text" value={typed ?? usual} oninput={(e) => (typed = e.currentTarget.value)} onkeydown={(e) => { if (e.key === 'Enter' && !e.isComposing) start(); }} aria-invalid={!!fault} spellcheck="false" autocomplete="off" autocapitalize="off" autocorrect="off" />
      </label>
      {#if fault}<p class="bad" role="alert">{fault}</p>{/if}
      <RunsOn who="this agent" says="It is" what="the program and the model" {register} {readRegister} bind:program bind:model bind:account bind:ready={runs} />
      {#if error}
        <p class="bad" role="alert">{error}{#if trust} <button class="link" type="button" onclick={allow} disabled={busy}>Trust this folder and start</button>{/if}{#if anyway} <button class="link" type="button" onclick={() => start({ anyway: true })} disabled={busy}>Start it anyway</button>{/if}</p>
      {/if}
      <div class="buttons">
        <button class="main" type="button" onclick={start} disabled={!ready || busy}>{busy ? 'It is starting…' : 'Start it'}</button>
        {#if !chosen.length}<span class="why">Choose what it answers for first.</span>{/if}
      </div>
    {:else}
      <p role="status">Loading…</p>
    {/if}
  </div>
</section>

<style>
  .add { flex: 1 1 auto; min-height: 0; max-height: 100%; overflow: auto; display: flex; padding: 1.5rem 1rem; box-sizing: border-box; }
  .card { position: relative; box-sizing: border-box; margin: auto; width: 100%; max-width: 42rem; padding: 1.75rem 2rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 18px; }
  h1 { margin: 0 2.5rem 0.6rem 0; font-size: 1.35rem; font-weight: 700; letter-spacing: -0.01em; overflow-wrap: anywhere; }
  fieldset { margin: 0 0 0.9rem; padding: 0; border: 0; }
  legend { padding: 0; margin: 0 0 0.4rem; font-weight: 600; }
  .roles { display: grid; grid-template-columns: repeat(auto-fill, minmax(11.5rem, 1fr)); gap: 0.1rem 1rem; }
  .roles .tick { padding: 0.35rem 0; }
  .why { color: var(--calm-fg-muted); font-size: 0.85rem; }
  .x { position: absolute; top: 0.8rem; right: 0.9rem; display: grid; place-items: center; width: 2.75rem; height: 2.75rem; padding: 0; border: 0; border-radius: 10px; background: none; color: var(--calm-fg-muted); cursor: pointer; }
  .x:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  @media (max-width: 480px) {
    .add { padding: 0.6rem; }
    .card { padding: 1.1rem 1rem; }
    .roles .tick { padding: 0.55rem 0; }
    .main { width: 100%; min-height: 44px; }
  }
</style>
