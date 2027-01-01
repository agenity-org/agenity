<!--
  TeamSettings: what can be set for one team. Each thing is one row that says how it is now, and opens under it; one is open at a time.
    team         { name, topology }
    members      [{ agent_name, role, joined_at }]
    askDelete    it opens at the question whether to delete the team
    onadd        (name) one more agent is wanted in it
    onchanged    something is different now
    onclose
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { inOneLine } from '../../lib/home.svelte.js';
  import { sentence } from '../../lib/lifecycle.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { roleName } from '../../lib/register.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { team: given, members = [], askDelete = false, onadd = () => {}, onchanged = () => {}, onclose = () => {} } = $props();
  const team = untrack(() => given), t = w.settings, at = `/teams/${encodeURIComponent(team.name)}`;
  const why = (e) => sentence((e?.message || String(e)).replace(/^runtime\.\w+: /, ''));

  let open = $state(untrack(() => (askDelete ? 'delete' : 'members')));
  const fold = (id) => ({ open: open === id, onopen: (is) => { open = is ? id : ''; }, 'data-testid': `settings-${id}` });
  let rules = $state(null), busy = $state(false), refused = $state('');
  ask(`${at}/canon`).then((r) => (rules = r.body ?? ''), () => {});

  // ---- Its name, and how its agents talk ----
  let name = $state(team.name), way = $state(team.topology || 'hub');
  async function saves(e) {
    e.preventDefault();
    const change = { ...(name && name !== team.name && { new_name: name }), ...(way !== (team.topology || 'hub') && { topology: way }) };
    if (!Object.keys(change).length) return onclose();
    busy = true; refused = '';
    try { await ask(at, 'PATCH', change); onchanged(); onclose(); } catch (e) { refused = why(e); }
    busy = false;
  }

  // ---- A team goes with its agents, the stopped ones too. One that cannot be deleted keeps the team, and it is said which one and why. ----
  let ends = $state.raw(null), kept = $state(''); // null: not known yet
  let apart = $state(false);   // one of them runs in a container of its own
  let read = $state.raw([]);   // of these the person has read what goes away with them
  $effect(() => { if (open === 'delete') { read = []; lookUp(); } });
  async function lookUp() {
    ends = null;
    try {
      const all = ((await ask('/sessions')).sessions ?? []).filter((s) => s.team === team.name);
      apart = all.some((s) => s.where);
      ends = all.map((s) => s.name).sort();
    } catch (e) { kept = why(e); }
  }
  async function deletes() {
    busy = true; kept = '';
    const had = read;
    read = [];
    const whys = await Promise.all(ends.map((n) => ask(`/sessions/${encodeURIComponent(n)}${had.includes(n) ? '?anyway=true' : ''}`, 'DELETE').then(() => '', (e) => {
      if (e.anyway) read = [...read, n];
      return `${n}: ${why(e)}`;
    })));
    kept = whys.filter(Boolean).join(' ');
    if (!kept) try { await ask(at, 'DELETE'); } catch (e) { kept = why(e); }
    busy = false;
    onchanged();
    if (kept) lookUp(); else onclose();
  }
</script>

<Sheet title={projectName(team.name)} kicker={t.team.kicker(members.length)} fixed onclose={() => onclose()} data-testid="team-settings">
  <Fold title={t.team.members} says={members.map((m) => m.agent_name).join(', ') || t.team.nobody} {...fold('members')}>
    <Rows>
      {#each members as m (m.agent_name)}<Row title={m.agent_name} more={t.team.since(m.role && roleName(m.role), m.joined_at && new Date(m.joined_at).toLocaleString())} />{/each}
    </Rows>
    <div class="does"><Button sign="plus" onclick={() => onadd(team.name)}>{t.team.add}</Button></div>
  </Fold>

  <Fold title={t.rules.ofTeam} says={rules === null ? '' : inOneLine(rules) || t.rules.none} {...fold('rules')}>{#if rules}<pre>{rules}</pre>{/if}<div class="does"><Button href={to('rules', 'texts', 'project', { project: team.name })} onclick={() => onclose()}>{t.rules.change}</Button></div></Fold>

  <Fold title={t.team.self} says={t.team.ways[team.topology || 'hub']} {...fold('self')}>
    <form onsubmit={saves}>
      <Field label={t.team.name} trouble={refused}><input bind:value={name} aria-invalid={!!refused} autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
      <Field label={t.team.talk}><select bind:value={way}>{#each Object.entries(t.team.ways) as [id, word] (id)}<option value={id}>{word}</option>{/each}</select></Field>
      <div class="does"><Button full type="submit" {busy}>{busy ? t.saving : t.save}</Button></div>
    </form>
  </Fold>

  <Fold title={t.team.delete} says={team.name === 'default' ? t.team.stays : ''} {...fold('delete')}>
    {#if team.name === 'default'}<p>{t.team.stays}</p>
    {:else}
      <p data-testid="team-delete-question"><b>{t.team.sure(team.name)}</b> {ends?.length ? t.team.ends(ends) : ends ? t.team.empty : ''} {ends?.length && apart ? t.team.apart : ''} {t.team.room}</p>
      {#if kept}<p class="bad" role="alert">{kept}</p>{/if}
      <div class="does">
        <Button danger disabled={!ends} {busy} onclick={deletes}>{busy ? t.team.deleting : read.length ? t.team.anyway : t.team.yes}</Button>
        <Button disabled={busy} onclick={() => (open = '')}>{w.parts.cancel}</Button>
      </div>
    {/if}
  </Fold>
</Sheet>

<style>
  .does { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s4); }
  pre { max-height: 14rem; margin-top: var(--s2); padding: var(--s3); overflow: auto; background: var(--tint); font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
  .bad { margin-top: var(--s2); color: var(--red); font-weight: var(--w-strong); }
</style>
