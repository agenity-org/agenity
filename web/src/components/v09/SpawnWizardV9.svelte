<!--
  SpawnWizardV9 — 6-stage v0.9 wizard (#237 — operator-driven restructure
  2026-05-30 inserting Agent Types & Models between Skills and Accounts).

  Stages (filename stable; the number is metadata in this composer):
    1 Shape         — Stage1Shape      template gallery
    2 Repo          — Stage2Repo       where the code lives
    3 Skills        — Stage3Skills     per-team role × skill matrix override
    4 Agent Types   — Stage4AgentTypes per-agent agent_type + model picker (NEW #237)
    5 Accounts      — Stage4Accounts   per-agent-type vault picker + Connect-Claude
                                       (file name stable; stage number bumped 4 → 5)
    6 Launch        — Stage5Launch     spawn (file name stable; stage number 5 → 6)

  State threaded between stages:
    templateId / template / repo / teamName  (1+2)
    agents     — the slot roster (label/role_id) carried through
    skillOverrides[roleID] → string[] of skill IDs (set in Stage 3)
                  empty for a role = use that role's global default_skills
    agentTypeOverrides[agentLabel] → agent type slug (Stage 4 — NEW)
    agentModelOverrides[agentLabel] → model name (Stage 4 — NEW)
    accounts[agentLabel] → vault entry id  (set in Stage 5 Accounts)

  Hard rules:
    - Per-team override semantics: Stage 3 edits NEVER mutate the global
      role catalog. Only the dashboard 🎮 roles widget does that.
    - Launch is blocked until every agent has a resolvable account.
    - A choice holds only while it fits the steps before it (#770). Another
      shape starts Stages 3 to 5 afresh. Another type or model in Stage 4
      drops an account that cannot drive it: Stage 5 checks each account
      when it opens, and "Next" waits for that.

  Props:
    onclose(): close handler from Workspace
-->
<script>
  import WizardStepper from './WizardStepper.svelte';
  import Stage1Shape from './Stage1Shape.svelte';
  import Stage2Repo from './Stage2Repo.svelte';
  import Stage3Skills, { agentsOf } from './Stage3Skills.svelte';
  import Stage4AgentTypes from './Stage4AgentTypes.svelte';
  import Stage4Accounts from './Stage4Accounts.svelte';
  import { EMPTY, bestAt, loadRegister, loginOf } from '../../lib/register.js';
  import Stage5Launch from './Stage5Launch.svelte';

  let { onclose, team = '' } = $props();   // team: the agents join this one

  let current = $state(1);
  let templateId = $state('');
  let template = $state(null);
  let goal = $state(''); // what a lead has to reach
  let repo = $state(null);
  let repoNeed = $state(''); // what Stage 2 still waits for
  let agents = $state([]);
  let teamName = $state(team);
  let saveAsRecipe = $state(false);

  // Stage 3 output. Map of roleID → skillIDs[]. Absent key means
  // "use the role's global default_skills at Launch time".
  let skillOverrides = $state({});

  // Stage 4 (NEW #237) output. Per-agent override of agent_type +
  // model. Both default to template values; operator can override
  // per-agent in Stage 4.
  let agentTypeOverrides = $state({});
  let agentModelOverrides = $state({});

  // Stage 5 Accounts output: agent label → vault entry id.
  let accounts = $state({});
  let accountsLoading = $state(false);

  // Stage 6 choices, kept here so that going back does not lose them.
  let graphifyEnabled = $state(true);
  let names = $state({}); // agent label → the name that the person wrote

  // A lead has no skills to choose: its briefing says how to lead.
  const skip = $derived(template?.asks_goal ? 3 : 0);
  function next() { if (current < 6) current += current + 1 === skip ? 2 : 1; }
  function back() { if (current > 1) current -= current - 1 === skip ? 2 : 1; }
  function jumpTo(step) { if (step >= 1 && step < current) current = step; }

  // #237 — `agentTypeFor` honors Stage 4's per-agent override before
  // falling back to the template's `agent_type`. Used by Stage 5
  // Accounts to filter vault entries by the right type, and by
  // Stage 6 Launch to populate the spawn POST body.
  function agentTypeFor(a) {
    return agentTypeOverrides[a.label] || a.agent_type || 'claude-code';
  }

  // The daemon says what an agent can be made of; both steps below choose from it. The
  // accounts are read again after one was added.
  let register = $state(EMPTY);
  let registerError = $state('');
  async function readRegister() {
    try { register = await loadRegister(); registerError = ''; } catch (e) { registerError = e?.message || String(e); }
  }
  $effect(() => { readRegister(); });
  // A lead begins with the model that did best at leading.
  $effect(() => {
    const best = template?.asks_goal && bestAt(register, 'lead');
    const label = agents[0]?.label;
    if (!best || !label || agentTypeOverrides[label]) return;
    agentTypeOverrides = { [label]: best.program };
    agentModelOverrides = { [label]: best.model };
  });

  const allAgentsHaveAccount = $derived.by(() =>
    agents.length > 0 &&
    agents.every(a => !!accounts[a.label] || !!loginOf(register, agentTypeFor(a)))
  );

  const canAdvance = $derived.by(() => {
    switch (current) {
      case 1: return !!templateId && (!template?.asks_goal || !!goal.trim());
      case 2: return !!repo;
      case 3: return agents.length > 0 && !!teamName;
      case 4: return agents.length > 0 && register.programs.length > 0;
      case 5: return !accountsLoading && allAgentsHaveAccount;    // block Launch until all accounts set
      case 6: return true;
      default: return false;
    }
  });

  const defaultTeamName = (t) => (t?.name || '').toLowerCase().replace(/\s+/g, '-');

  function selectTemplate(id, t) {
    const before = template;
    templateId = id;
    template = t;
    if (before?.id === id) return;
    agents = t?.asks_goal ? agentsOf(t) : []; // for the others Stage 3 fills it
    skillOverrides = {};
    agentTypeOverrides = {};
    agentModelOverrides = {};
    accounts = {};
    names = {};
    if (!teamName || teamName === defaultTeamName(before)) teamName = defaultTeamName(t); // a name that the person wrote stays
  }

  function launchedThenClose(first) { onclose?.(first); }

  let body = $state(null);
  // Every step begins at its top.
  $effect(() => { current; if (body) body.scrollTop = 0; });
  // The keyboard of a phone takes half of the screen: the field one writes in stays in sight.
  $effect(() => {
    if (!body) return;
    const watch = new ResizeObserver(() => {
      const field = document.activeElement;
      if (body?.contains(field) && field.matches('input, textarea')) field.scrollIntoView({ block: 'center' });
    });
    watch.observe(body);
    return () => watch.disconnect();
  });

  // #252 — Launch primary CTA hoisted from Stage 6's body into the
  // outer wizard footer so it's always visible regardless of stage
  // body scroll. Stage5Launch writes into this controller via
  // bind:controller; the footer's onclick invokes controller.launch().
  let launchController = $state({
    label: '⚡ Launch',
    canLaunch: false,
    launching: false,
    launch: () => {},
  });

  const stepLabels = [
    { label: 'Team' },
    { label: 'Repo' },
    { label: 'Skills' },
    { label: 'Agents' },
    { label: 'Accounts' },
    { label: 'Launch' },
  ];

  // Esc closes the wizard. Operator request 2026-05-29.
  $effect(() => {
    function onKey(e) { if (e.key === 'Escape') onclose?.(); }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
</script>

<div class="wiz">
  <header class="head">
    <h1>{team ? `+ Add an agent to ${team}` : '+ Spawn workspace'}</h1>
    <button class="x" onclick={() => onclose?.()} aria-label="close">×</button>
  </header>

  <WizardStepper steps={stepLabels} current={current} {skip} locked={current === 6 && launchController.launching} onnavigate={jumpTo} />

  <div class="body" bind:this={body}>
    {#if current === 1}
      <Stage1Shape bind:selectedId={templateId} bind:goal onselect={selectTemplate} />
    {:else if current === 2}
      <Stage2Repo bind:selectedRepo={repo} bind:need={repoNeed} />
    {:else if current === 3}
      <Stage3Skills
        template={template}
        bind:agents
        bind:teamName
        bind:skillOverrides
      />
    {:else if current === 4}
      <Stage4AgentTypes
        {register} error={registerError} again={readRegister}
        agents={agents}
        bind:agentTypeOverrides
        bind:agentModelOverrides
      />
    {:else if current === 5}
      <Stage4Accounts
        {register} changed={readRegister}
        agents={agents}
        agentTypeOverrides={agentTypeOverrides}
        agentModelOverrides={agentModelOverrides}
        bind:accounts
        bind:loading={accountsLoading}
      />
    {:else if current === 6}
      <Stage5Launch
        selection={{ template, goal: template?.asks_goal ? goal.trim() : '', repo, members: agents, teamName, skillOverrides, agentTypeOverrides, agentModelOverrides, accounts }}
        ready={allAgentsHaveAccount}
        bind:saveAsRecipe
        bind:graphifyEnabled
        bind:names
        bind:controller={launchController}
        onlaunch={launchedThenClose}
      />
    {/if}
  </div>

  <footer class="foot">
    <button type="button" class="back" onclick={back} disabled={current === 1}>← Back</button>
    <button type="button" class="cancel" onclick={() => onclose?.()}>Cancel</button>
    {#if current < 6}
      {#if current === 1 && !canAdvance && template?.asks_goal}<span class="why-not">Say what should be done</span>{/if}
      {#if current === 2 && !canAdvance && repoNeed}<span class="why-not">{repoNeed}</span>{/if}
      <button type="button" class="next" onclick={next} disabled={!canAdvance}>Next →</button>
    {:else}
      <!-- #252 — Launch CTA hoisted into outer footer, always visible regardless of stage body scroll. -->
      <button type="button" class="next launch" onclick={() => launchController.launch()} disabled={!launchController.canLaunch}>
        {launchController.label}
      </button>
    {/if}
  </footer>
</div>

<style>
  /* The steps take their colours from here. The theme's accent and its three
     signal colours are made for marks; as text they need a darker shade in the
     light theme, and the faintest grey is too pale in both. */
  .wiz {
    --accent-2: var(--calm-accent-2-text, #87ceeb);
    --success: var(--calm-ok-text, #5fd75f);
    --warn: var(--calm-warn-text, #ffa500);
    --danger: var(--calm-danger-text, #e74c3c);
    --fg-faint: var(--fg-muted, #888);
    background: var(--bg, #0a0a0a);
    color: var(--fg, #f5f5f5);
    border: 1px solid var(--border, #2a2a2a);
    border-radius: 10px;
    overflow: hidden;
    width: 820px;
    max-width: 96vw;
    max-height: 92vh;
    display: flex; flex-direction: column;
  }
  .wiz :global(::placeholder) { color: var(--fg-muted, #888); opacity: 1; }
  .head { display: flex; align-items: center; padding: 0.65rem 1rem; border-bottom: 1px solid var(--border, #2a2a2a); }
  .head h1 { flex: 1; font-size: 1rem; margin: 0; }
  .x { background: transparent; border: 0; color: var(--fg-muted, #888); font-size: 1.2rem; cursor: pointer; padding: 0 0.4rem; }
  .x:hover { color: var(--danger, #e74c3c); }
  .body { flex: 1; overflow-y: auto; }
  .foot { display: flex; gap: 0.5rem; padding: 0.85rem 1rem; border-top: 1px solid var(--border, #2a2a2a); }
  .back, .cancel, .next {
    padding: 0.5rem 1rem; border-radius: 6px; font-weight: 600; cursor: pointer; font: inherit; border: 0;
  }
  .back { background: transparent; color: var(--accent-2, #87ceeb); border: 1px solid var(--border, #2a2a2a); }
  .cancel { background: transparent; color: var(--fg-muted, #888); }
  .next { background: var(--accent-2, #87ceeb); color: var(--bg-elevated, #0a0a0a); margin-left: auto; }
  .why-not { margin-left: auto; align-self: center; font-size: 0.82rem; color: var(--fg-muted, #888); }
  .why-not + .next { margin-left: 0; }
  .back:disabled, .next:disabled { background: var(--border, #2a2a2a); color: var(--fg-muted, #888); cursor: not-allowed; }

  /* A phone: the buttons stay on one line, and what the step waits for has a line of its own. */
  @media (max-width: 719px) {
    .foot { flex-wrap: wrap; gap: 0.35rem; padding: 0.6rem; }
    .back, .cancel, .next { padding: 0.5rem 0.65rem; white-space: nowrap; min-height: 40px; }
    .cancel { padding: 0.5rem 0.3rem; }
    .why-not { order: -1; flex: 0 0 100%; margin: 0; }
    .why-not + .next { margin-left: auto; }
    /* Safari enlarges the whole page when one taps into a field with smaller letters. */
    .wiz :global(:is(input:not([type='checkbox']), select, textarea)) { font-size: 16px !important; }
  }
  /* Little height is left above the keyboard of a phone: it belongs to the field. */
  @container wizard (max-height: 420px) {
    .head, .wiz :global(.stepper) { display: none; }
  }
</style>
