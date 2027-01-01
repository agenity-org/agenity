<!--
  AgentSettings: what can be set for one agent. Each thing is one row that says how it is now, and opens under it; one is open at a time.
    agent     as it was when the person asked
    teams     all teams
    onclose
-->
<script>
  import { onMount, untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Keys from './Keys.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { inOneLine } from '../../lib/home.svelte.js';
  import { sentence } from '../../lib/lifecycle.js';
  import { EMPTY, loadRegister, models, roleName } from '../../lib/register.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { agent: given, teams = [], onclose = () => {} } = $props();
  const agent = untrack(() => given), t = w.settings, at = `/sessions/${encodeURIComponent(agent.name)}`, sheet = agent.stat_sheet ?? {};
  const why = (e) => sentence(e?.message || String(e));

  let open = $state('');
  const fold = (id) => ({ open: open === id, onopen: (is) => { open = is ? id : ''; }, 'data-testid': `settings-${id}` });
  let busy = $state(''), trouble = $state({}), said = $state({}); // each by the name of its row
  async function does(id, work, says = '') {
    busy = id; trouble = { ...trouble, [id]: '' }; said = { ...said, [id]: '' };
    try { await work(); said = { ...said, [id]: says }; } catch (e) { trouble = { ...trouble, [id]: why(e) }; } finally { busy = ''; }
  }

  // ---- What there is to know about it ----
  let register = $state.raw(EMPTY), library = $state.raw([]), house = $state(''), rules = $state(''), keys = $state(null), member = $state.raw([]);
  const readTeams = async () => { member = (await ask(`/memberships?agent=${encodeURIComponent(agent.name)}`)).memberships ?? []; };
  onMount(() => {
    const quiet = () => {}; // what is not there is not shown; what was asked for says its own trouble
    loadRegister().then((r) => (register = r), quiet);
    ask('/skills').then((all) => (library = Array.isArray(all) ? all : all.skills ?? []), quiet);
    ask('/runtime/global-md').then((r) => (house = r.body ?? ''), quiet);
    ask('/vault').then((all) => (keys = Array.isArray(all) ? all.length : 0), quiet);
    if (agent.team) ask(`/teams/${encodeURIComponent(agent.team)}/canon`).then((r) => (rules = r.body ?? ''), quiet);
    readTeams().catch((e) => (trouble = { ...trouble, teams: t.notRead(e.message) }));
  });
  const skillName = (id) => library.find((s) => s.id === id)?.name || id;

  // ---- Its model. One that is set and that nobody knows stays a choice. ----
  let set = $state({ model_tier: sheet.model_tier || '', token_budget_usd: sheet.token_budget_usd || null });
  const choices = $derived.by(() => { const all = models(register, agent.agent), now = set.model_tier; return now && !all.some((m) => m.value === now) ? [{ value: now, label: agent.model_name || now }, ...all] : all; });
  const modelNow = $derived(agent.model_name || choices.find((m) => m.value === sheet.model_tier)?.label || t.model.byRole);
  const keeps = () => ask(`${at}/stat-sheet`, 'PATCH', { ...(set.model_tier && { model_tier: set.model_tier }), ...((set.token_budget_usd || sheet.token_budget_usd) && { token_budget_usd: set.token_budget_usd || 0 }) });
  const saves = () => does('model', keeps, t.saved);
  const restarts = () => does('restart', async () => { await keeps(); await ask(`${at}/restart`, 'POST'); });

  // ---- What it was told ----
  let told = $state(agent.system_prompt ?? ''), sent = $state(agent.system_prompt ?? '');
  const sends = () => does('told', async () => { await ask(`${at}/poke-prompt`, 'POST', { prompt: told }); sent = told; }, t.told.sent);

  // ---- Its teams ----
  const PARTS = ['worker', 'orchestrator', 'shepherd', 'reviewer', 'tester', 'architect'];
  let team = $state(''), part = $state('worker');
  const others = $derived(teams.map((x) => x.name || x).filter((n) => !member.some((m) => m.team_name === n)));
  const joins = (name, role) => does('teams', async () => { await ask('/memberships', 'POST', { agent: agent.name, team: name, role }); await readTeams(); team = ''; part = 'worker'; });
  const leaves = (name) => does('teams', async () => { await ask(`/memberships?agent=${encodeURIComponent(agent.name)}&team=${encodeURIComponent(name)}`, 'DELETE'); await readTeams(); });

  // ---- Its name ----
  let name = $state(agent.name);
  const renames = (e) => { e.preventDefault(); if (name && name !== agent.name) does('name', async () => { await ask(`${at}/rename`, 'POST', { new_name: name }); onclose(); }); };
</script>

<Sheet title={calledOf(agent.name, true)} kicker={t.of(agent.role && roleName(agent.role), agent.team)} fixed onclose={() => onclose()} data-testid="agent-settings">
  <Fold title={t.model.title} says={modelNow} {...fold('model')}>
    <Field label={t.model.label} why={t.model.why} trouble={trouble.restart}>
      <select bind:value={set.model_tier}>
        {#if !sheet.model_tier}<option value="">{t.model.byRole}</option>{/if}
        {#each choices as m (m.value)}<option value={m.value}>{m.label}</option>{/each}
      </select>
    </Field>
    <Field label={t.model.money} trouble={trouble.model}><input type="number" min="0" step="0.5" inputmode="decimal" placeholder={t.model.noLimit} bind:value={set.token_budget_usd} /></Field>
    <div class="does">
      <Button full busy={busy === 'model'} onclick={saves}>{busy === 'model' ? t.saving : t.save}</Button>
      <Button disabled={!set.model_tier} busy={busy === 'restart'} onclick={restarts}>{busy === 'restart' ? t.model.restarting : t.model.restart}</Button>
      <p role="status">{said.model}</p>
    </div>
  </Fold>

  <Fold title={t.told.title} says={inOneLine(sent) || t.told.nothing} {...fold('told')}>
    <Field label={t.told.label} why={t.told.why} trouble={trouble.told}><textarea rows="10" bind:value={told}></textarea></Field>
    <div class="does"><Button full disabled={!told || told === sent} busy={busy === 'told'} onclick={sends}>{busy === 'told' ? t.told.sending : t.told.send}</Button><p role="status">{said.told}</p></div>
    {#if agent.team}<p class="soft gap">{t.told.alsoRules}</p>{/if}
    {#if house}<h4>{t.told.house}</h4><p class="soft">{t.told.houseWhy}</p><pre>{house}</pre>{/if}
  </Fold>

  <Fold title={t.answers.title} says={agent.roles?.length ? agent.roles.map(roleName).join(', ') : t.answers.nothing} {...fold('answers')}>
    <h4 class="first">{t.answers.skills}</h4>
    <p>{agent.skills?.length ? agent.skills.map(skillName).join(', ') : t.answers.noSkills}</p>
    <p class="soft gap">{t.answers.why}</p>
  </Fold>

  {#if agent.team}<Fold title={t.rules.title} says={inOneLine(rules) || t.rules.none} {...fold('rules')}>{#if rules}<pre>{rules}</pre>{/if}<div class="does"><Button href={to('rules', 'texts', 'project', { project: agent.team })} onclick={() => onclose()}>{t.rules.change}</Button></div></Fold>{/if}

  <Fold title={t.teams.title} says={member.map((m) => m.team_name).join(', ') || t.teams.none} {...fold('teams')}>
    {#if trouble.teams}<p class="bad" role="alert">{trouble.teams}</p>{/if}
    {#each member as m (m.team_name)}
      <div class="member">
        <Field label={t.teams.roleIn(m.team_name)}>
          <select value={m.role} disabled={busy === 'teams'} onchange={(e) => joins(m.team_name, e.currentTarget.value)}>{#each new Set([m.role || 'worker', ...PARTS]) as r (r)}<option value={r}>{roleName(r)}</option>{/each}</select>
        </Field>
        <Button danger aria-label={t.teams.leaveOf(m.team_name)} busy={busy === 'teams'} onclick={() => leaves(m.team_name)}>{t.teams.leave}</Button>
      </div>
    {/each}
    {#if others.length}
      <h4>{t.teams.more}</h4>
      <div class="numbers">
        <Field label={t.teams.choose}><select bind:value={team}><option value=""></option>{#each others as n (n)}<option value={n}>{n}</option>{/each}</select></Field>
        <Field label={t.teams.part}><select bind:value={part}>{#each PARTS as r (r)}<option value={r}>{roleName(r)}</option>{/each}</select></Field>
      </div>
      <div class="does"><Button full disabled={!team} busy={busy === 'teams'} onclick={() => joins(team, part)}>{t.teams.add}</Button></div>
    {/if}
  </Fold>

  <Fold title={t.name.title} says={agent.name} {...fold('name')}>
    <form onsubmit={renames}>
      <Field label={t.name.label} why={t.name.why} trouble={trouble.name}><input bind:value={name} aria-invalid={!!trouble.name} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
      <div class="does"><Button full type="submit" disabled={!name || name === agent.name} busy={busy === 'name'}>{busy === 'name' ? t.name.doing : t.name.does}</Button></div>
    </form>
  </Fold>

  <Fold title={t.keys.title} says={keys === null ? '' : keys ? t.keys.many(keys) : t.keys.none} {...fold('keys')}><Keys onread={(n) => (keys = n)} /></Fold>
</Sheet>

<style>
  h4 { margin: var(--s5) 0 var(--s1); font-size: inherit; }
  .first { margin-top: 0; }
  .soft { color: var(--soft); font-size: var(--small); }
  .gap { margin-top: var(--s4); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); }
  .does { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); margin-top: var(--s4); }
  .does p { color: var(--soft); font-size: var(--small); }
  .numbers { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 14rem), 1fr)); gap: var(--s4); align-items: end; margin-top: var(--s3); }
  .numbers > :global(.field) { margin: 0; }
  .member { display: flex; align-items: flex-end; gap: var(--s3); margin-bottom: var(--s3); }
  .member > :global(.field) { flex: 1; min-width: 0; }
  pre { max-height: 14rem; margin-top: var(--s2); padding: var(--s3); overflow: auto; background: var(--tint); font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
