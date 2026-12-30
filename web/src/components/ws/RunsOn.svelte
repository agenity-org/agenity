<!--
  RunsOn: on which program, model and account a new agent works. All three have defaults, which
  stand in one line; a person who wants others opens them. Without any account it asks for one.

  Props:
    who                      the name of the agent in the labels
    says, what               the words of the line: "Your lead is", "the lead"
    register, readRegister   what there is, and how to read it again after an account was added
    program, model, account  $bindable, the choice
    ready                    $bindable, whether it can start with them
    settled                  $bindable, whether that is known yet
    chooses                  of several subscriptions it takes the roomiest one, and does not ask first
-->
<script>
  import Stage4AgentTypes from '../v09/Stage4AgentTypes.svelte';
  import Stage4Accounts from '../v09/Stage4Accounts.svelte';
  import { accountKinds, leadOn, loginOf, modelName } from '../../lib/register.js';

  let {
    who, says, what, register, readRegister, chooses = false,
    program = $bindable(''), model = $bindable(''), account = $bindable(''), ready = $bindable(false), settled = $bindable(false),
  } = $props();

  // svelte-ignore state_referenced_locally
  const ME = who; // it stays the same as long as this stands on the page
  const agents = [{ label: ME }];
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
  const runs = $derived(register.programs.find((p) => p.id === types[ME]));
  // Another program, or a model of another source, needs another account: then the accounts are
  // looked through again.
  const kinds = $derived(accountKinds(register, types[ME], models[ME]).join(' '));
  let looked = $state(false); // for the first time
  $effect(() => { if (runs && !settling) looked = true; });
  let ended = $state(false);  // the sign-in of the chosen account has ended
  const connected = $derived(accounts[ME] ? !ended : !!loginOf(register, types[ME]));
  $effect(() => {
    program = types[ME] ?? '';
    model = models[ME] ?? '';
    account = accounts[ME] ?? '';
    settled = !!runs && !settling;
    ready = settled && connected;
  });
</script>

{#if runs}
  <div class="part" hidden={!looked || (connected && !options)}>
    {#if !connected && !ended}<h2>First connect your account. You need to do that only once.</h2>{/if}
    <div onchange={() => (chose = true)} hidden={!options}>
      <Stage4AgentTypes {register} {agents} bind:agentTypeOverrides={types} bind:agentModelOverrides={models} />
    </div>
    {#key `${types[ME]} ${kinds}`}
      <Stage4Accounts bare {chooses} {register} changed={readRegister} {agents} agentTypeOverrides={types} agentModelOverrides={models} bind:accounts bind:loading={settling} bind:ended />
    {/key}
  </div>
  <p class="runs">
    {says} {runs.name}{models[ME] ? ` with ${modelName(register, types[ME], models[ME])}` : ''}.
    <button class="link" type="button" aria-expanded={options} aria-label={options ? `Done with ${what}` : `Change ${what}`} onclick={() => (options = !options)}>{options ? 'Done' : 'Change'}</button>
  </p>
{/if}

<style>
  h2 { margin: 0 0 0.4rem; font-size: 0.95rem; }
  .part { margin: 0 0 1rem; padding: 0.8rem 0.9rem; border: 1px solid var(--calm-border); border-radius: 10px; }
  .part[hidden] { display: none; }
  /* The steps of the wizard stand here without their headings. */
  .part :global(:is(.stage4, .stage4at)) { padding: 0; }
  .part :global(:is(.stage4, .stage4at) > :is(h2, .lead, .head)) { display: none; }
  .part :global(::placeholder) { color: var(--fg-muted, #888); opacity: 1; }
  .runs { margin: 0 0 1rem; color: var(--calm-fg-muted); font-size: 0.9rem; overflow-wrap: anywhere; }
  .link { padding: 0.35rem 0.2rem; border: 0; background: none; color: var(--accent-2); font: inherit; font-size: 0.9rem; text-decoration: underline; cursor: pointer; }
  .link:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
</style>
