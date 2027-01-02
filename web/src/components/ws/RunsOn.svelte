<!--
  RunsOn: on which program, model and account a new agent works. All three have defaults, which stand in one line; a person who
  wants others opens them. Without any account it asks for one. What the fields show is what the agent starts with, there is no
  other source.

  Props:
    who                      the name of the agent in the labels
    says, what               the words of the line: "Your lead is", "the lead"
    register, readRegister   what there is, and how to read it again after an account was added
    program, model, account  $bindable, the choice
    ready                    $bindable, whether it can start with them
    settled                  $bindable, whether that is known yet
    first                    { program, model } that a person has chosen for its role, null for none. Without it: that of a lead
    chooses                  of several subscriptions it takes the roomiest one, and does not ask first
-->
<script>
  import { untrack } from 'svelte';
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { accountKinds, keySource, leadOn, loginOf, modelName, models, offered, ofInstallation } from '../../lib/register.js';
  import { ask } from '../../lib/setup.js';
  import { SIGN_INS, signInOf } from '../../lib/signIn.js';
  import { w } from '../../words/index.js';

  let {
    who, says, what, register, readRegister, first = undefined, chooses = false,
    program = $bindable(''), model = $bindable(''), account = $bindable(''), ready = $bindable(false), settled = $bindable(false),
  } = $props();
  const r = w.begin.runs;

  let settling = $state(true); // which accounts there are is not known yet
  let looked = $state(false); // it was known once
  let options = $state(false);

  // The program and the model: the best there is until the person takes another one. Each program begins with its first model.
  // What was chosen here before, and this went away in between for a project that has a lead, is still their choice.
  let chose = $state(untrack(() => register.programs.some((p) => p.id === program)));
  const best = $derived(leadOn(register, first));
  $effect(() => { if (best && !chose) { program = best.program; model = best.model; } });
  const runs = $derived(register.programs.find((p) => p.id === program));
  const all = $derived(models(register, program));
  $effect(() => { if (program && !model && all.length) model = all[0].value; });

  // The accounts that work for them, looked up again for another program and for a model of another source.
  let there = $state([]); // { id, label, provider, provider_label, used }
  let ended = $state([]); // the ids of those whose sign-in has ended
  let picked = $state(untrack(() => account || undefined)); // '' is a choice too: the sign-in of the computer
  const kinds = $derived(accountKinds(register, program, model).join(' '));
  const fit = $derived([...there, ...ofInstallation(register)].filter((a) => kinds.split(' ').includes(a.provider))); // one that a person added goes before
  const login = $derived(loginOf(register, program));
  let turn = 0;
  async function look() {
    const mine = ++turn;
    settling = true;
    const [vault, signed] = await Promise.all([ask('/vault'), ask('/claude-accounts')].map((p) => p.catch(() => ({}))));
    if (mine !== turn) return;
    const own = (signed.accounts || []).filter((a) => !a.maker || a.sign_in); // the others are in the vault
    there = [...(Array.isArray(vault) ? vault : vault.entries || []), ...own.map((a) => (a.sign_in
      ? { id: a.id, label: a.label, provider: register.providers.find((p) => p.id === a.maker)?.account, provider_label: a.plan }
      : { id: a.id, label: a.label, provider: 'claude-oauth', provider_label: a.plan ? `${a.plan} plan` : 'Claude', used: Math.max(a.five_hours?.used ?? 0, a.week?.used ?? 0) + (a.use === 'itself' ? 1000 : 0) }))]
      .filter((a) => !(a.owner || signed.owners?.[a.id])); // what somebody else has connected is theirs alone
    ended = own.filter((a) => a.ended).map((a) => a.id);
    settle();
    settling = false;
    looked = true;
  }
  $effect(() => { if (program && kinds !== undefined) untrack(look); });

  // A choice that no longer fits goes. Without one it takes the only account there is, or the first of the source that the model
  // names; of several subscriptions the one with the most room, as Agenity does for the others.
  function settle() {
    if (picked === '' && login) return;
    const works = fit.filter((a) => !ended.includes(a.id)), added = works.filter((a) => a.id !== 'host'); // before the sign-in found on the computer
    const some = [added, works, fit].find((l) => l.length) ?? [];
    picked = (fit.find((a) => a.id === picked) ?? (some.length === 1 || chooses || model.includes('/') ? some.reduce((a, b) => (a && (a.used ?? 0) <= (b.used ?? 0) ? a : b), undefined) : undefined))?.id;
  }

  const over = $derived(!!picked && ended.includes(picked)); // its sign-in has ended
  const connected = $derived(picked ? !over : !!login);
  $effect(() => {
    account = picked ?? '';
    settled = !!runs && !settling;
    ready = settled && connected;
  });

  // A new account, by a sign-in or by a key. Who signs in to an earlier one again changes no choice.
  const signsInto = $derived(accountKinds(register, program).find((kind) => SIGN_INS[kind]));
  const maker = $derived(signsInto && signInOf(signsInto).maker);
  let signs = $state(null); // the account that is signed in to: '' a new one, null none
  async function onConnected(id) {
    const again = !!signs;
    signs = null;
    await Promise.all([look(), readRegister()]);
    if (!again) picked = id;
  }
  const source = $derived(keySource(register, program, model));
  let asks = $state(false), key = $state(''), saving = $state(false), refused = $state('');
  async function saveKey() {
    if (!key.trim() || saving) return;
    saving = true;
    refused = '';
    try {
      await ask('/vault', 'POST', { provider: source.account, label: source.name, value: key.trim() });
      key = '';
      asks = false;
      await readRegister();
      await look();
    } catch (e) { refused = e?.message || String(e); } finally { saving = false; }
  }
</script>

{#if runs}
  <p class="runs">
    <span>{r.line(says, runs.name, model && modelName(register, program, model))}</span>
    <Button quiet aria-expanded={options} label={options ? r.doneWith(what) : r.changeOf(what)} onclick={() => (options = !options)}>{options ? w.begin.done : w.begin.change}</Button>
  </p>
  <div class="part" hidden={!looked || (connected && !options)}>
    {#if !connected && !over}<h3>{r.first}</h3>{/if}
    {#if options}
      <Field label={r.program} why={offered(register).map((p) => p.waits).filter(Boolean).join(' ')}>
        <select aria-label={r.programOf(who)} value={program} onchange={(e) => { chose = true; program = e.currentTarget.value; model = ''; }}>
          {#each offered(register) as p (p.id)}<option value={p.id} title={p.about} disabled={!!p.waits}>{p.name}</option>{/each}
        </select>
      </Field>
      <Field label={r.model}>
        <select aria-label={r.modelOf(who)} value={model} disabled={all.length < 2} onchange={(e) => { chose = true; model = e.currentTarget.value; }}>
          {#each all as m (m.value)}<option value={m.value}>{m.label}</option>{:else}<option value="">{r.itsOwn}</option>{/each}
        </select>
      </Field>
    {/if}
    {#if fit.length}
      <Field label={r.account}>
        <select aria-label={r.accountOf(who)} value={picked ?? ''} onchange={(e) => (picked = e.currentTarget.value)}>
          <option value="">{login ? r.ofComputer : r.pick}</option>
          {#each fit as a (a.id)}<option value={a.id}>{ended.includes(a.id) ? r.ended(a.label || a.id) : `${a.label || a.id} (${a.provider_label || a.provider})`}</option>{/each}
        </select>
      </Field>
    {/if}
    <div class="some">
      {#if signsInto}
        {#if over}<Button full onclick={() => (signs = picked)}>{r.signInAgain(maker)}</Button>{/if}
        <Button full={!connected && !over} sign="plus" onclick={() => (signs = '')}>{r.connect(maker)}</Button>
      {:else if source && !asks}
        <Button full={!connected} sign="plus" onclick={() => { asks = true; refused = ''; }}>{r.addKey}</Button>
      {/if}
    </div>
    {#if asks && source && !signsInto}
      <form onsubmit={(e) => { e.preventDefault(); saveKey(); }}>
        <Field label={r.keyFor(source.name)} trouble={refused}><input type="password" bind:value={key} autocomplete="off" /></Field>
        <div class="some">
          <Button full type="submit" busy={saving} disabled={!key.trim()}>{saving ? r.saving : r.saveKey}</Button>
          <Button onclick={() => (asks = false)}>{w.parts.cancel}</Button>
          {#if source.get_key}<Button quiet href={source.get_key} target="_blank" rel="noreferrer">{r.getKey}</Button>{/if}
        </div>
      </form>
    {/if}
    {#if login}<p class="login">{r.login[0]} <code>{login}</code> {r.login[1]}</p>{/if}
  </div>
{/if}
{#if signs !== null}<ClaudeAccountConnect kind={signsInto} account={signs} oncomplete={onConnected} oncancel={() => (signs = null)} />{/if}

<style>
  .runs { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); min-height: 52px; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
  .runs > :global(.button) { flex: 0 0 auto; margin: 0; }
  .part { margin-bottom: var(--s4); padding: var(--s4); background: var(--tint); }
  .part[hidden] { display: none; }
  h3 { font-size: 1rem; }
  .some { display: flex; flex-wrap: wrap; gap: var(--s2) var(--s4); }
  .some:empty { display: none; }
  .some:not(:first-child), form { margin-top: var(--s4); }
  form .some:not(:first-child) { margin-top: var(--s3); }
  .login { margin-top: var(--s3); color: var(--soft); font-size: var(--small); }
</style>
