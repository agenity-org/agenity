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
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { EMPTY, loadRegister } from '../../lib/register.js';
  import { besideIn, free, nameFault, startAgent, there, trustFolder } from '../../lib/lead.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import '../setup/setup.css';

  let { team, sessions = [], onclose = () => {} } = $props();
  const b = w.begin.add;

  let register = $state(EMPTY);
  let roles = $state(null);
  let taken = $state([]); // the names of all agents, the ones that do not run too
  let broken = $state(''); // what there is could not be read
  async function readRegister() { register = await loadRegister(team); }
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
  // What a person has chosen for the first of its roles that has a model of its own.
  const first = $derived(chosen.map((id) => register.roles?.find((r) => r.id === id)?.runs_on).find(Boolean) ?? null);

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
  let anyway = $state(false); // what goes out when the person starts it all the same, false when they cannot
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
      anyway = e?.anyway || false;
    } finally {
      busy = false;
    }
  }
  async function allow() {
    try { await trustFolder(trust); } catch (e) { error = e.message; return; }
    return start();
  }
</script>

<Sheet title={w.frame.addAgentTo(team)} fixed onclose={() => onclose()} data-testid="add-agent">
  <div class="setup">
    {#if broken}
      <Trouble title={w.begin.notSaid('')} why={broken} onagain={read} />
    {:else if !beside}
      <p role="status">{b.nobody}</p>
    {:else if roles}
      <p>{b.beside(beside.name, !!beside.plan)}</p>
      <fieldset>
        <legend>{b.forWhat}</legend>
        <div class="roles">
          {#each roles as r (r.id)}
            <label class="tick" title={r.description}><input type="checkbox" checked={chosen.includes(r.id)} onchange={(e) => (chosen = e.currentTarget.checked ? [...chosen, r.id] : chosen.filter((id) => id !== r.id))} disabled={busy} /> {r.name}</label>
          {/each}
        </div>
      </fieldset>
      <Field label={b.name} trouble={fault}>
        <input type="text" value={typed ?? usual} oninput={(e) => (typed = e.currentTarget.value)} onkeydown={(e) => { if (e.key === 'Enter' && !e.isComposing) start(); }} spellcheck="false" autocomplete="off" autocapitalize="off" autocorrect="off" />
      </Field>
      <div class="runs-on"><RunsOn who={b.who} says={b.is} what={b.what} {register} {readRegister} {first} bind:program bind:model bind:account bind:ready={runs} /></div>
      {#if error}
        <p class="bad" role="alert">{error}{#if trust} <Button quiet onclick={allow} disabled={busy}>{w.begin.trust}</Button>{/if}{#if anyway} <Button quiet onclick={() => start({ anyway })} disabled={busy}>{w.begin.anyway}</Button>{/if}</p>
      {/if}
    {:else}
      <Waiting what={b.roles} rows={4} />
    {/if}
  </div>
  {#snippet actions()}
    {#if roles && beside && !broken}
      <Button full onclick={() => start()} disabled={!ready} {busy}>{busy ? b.starting : b.start}</Button>
      {#if !chosen.length}<span class="why">{b.first}</span>{/if}
    {:else}<Button onclick={() => onclose()}>{w.parts.close}</Button>{/if}
  {/snippet}
</Sheet>

<style>
  fieldset { margin: 0 0 var(--s4); padding: 0; border: 0; }
  legend { padding: 0; margin: 0 0 var(--s1); font-weight: var(--w-strong); }
  .roles { display: grid; grid-template-columns: repeat(auto-fill, minmax(12.5rem, 1fr)); gap: 0 var(--s4); }
  .runs-on { margin-top: var(--s4); }
  .why { align-self: center; color: var(--soft); font-size: var(--small); }
</style>
