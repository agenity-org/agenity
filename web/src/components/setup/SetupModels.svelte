<!--
  SetupModels: the subscriptions that agents work with, and a way to add one. It is the first
  step of the setup, and the same part of the settings. ChatGPT is signed in to as Claude is, and
  a plan of another maker comes with a key of its own: the agents of all of them hand over to
  each other. Other
  services that take a key are there for who has one, and stand behind the subscriptions. Which
  sources there are says the register; an address of one's own becomes one (POST /api/v1/setup/models).

  Props:
    onchange()   an account came, went or was connected again
-->
<script>
  import { tick } from 'svelte';
  import ClaudeAccountConnect from './ClaudeAccountConnect.svelte';
  import Entry from './Entry.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { EMPTY, loadRegister, ofInstallation, takesKey } from '../../lib/register.js';
  import { calledBy, several } from '../../lib/people.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { SIGN_INS, signInOf } from '../../lib/signIn.js';
  import { clock } from '../../lib/agentHalt.js';
  import './setup.css';
  import Button from '../../parts/Button.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import Field from '../../parts/Field.svelte';

  let { onchange = () => {} } = $props();

  const OWN = 'own';
  let register = $state(EMPTY);
  let vault = $state([]);
  let claude = $state([]); // the subscriptions, also the plans of other makers: those have a maker
  let handOver = $state(true); // agents hand over to the next subscription by themselves
  let known = $state(false);
  let owners = $state({}); // the names of the others who have connected one, by its ID
  let left = $state([]); // what somebody has left who was taken out, for the person whose Agenity it is
  let lent = $state({}); // the projects that may use one too, by its ID
  let rules = $state(true); // who looks may change what holds for everybody here
  let error = $state('');
  let news = $state('');

  async function load() {
    error = '';
    try {
      const [r, v, c] = await Promise.all([loadRegister(), ask('/vault'), ask('/claude-accounts').catch(() => ({}))]);
      register = r;
      vault = Array.isArray(v) ? v : v.creds || [];
      take(c);
      known = true;
    } catch (e) {
      error = e?.message || String(e);
    }
  }
  $effect(() => { load(); });
  function take(c) { claude = c.accounts || []; handOver = c.hand_over !== false; owners = c.owners || {}; left = c.left || []; lent = c.lent || {}; rules = c.rules !== false; }
  const mine = $derived(claude.filter((a) => !owners[a.id]));
  // How full a subscription is changes while agents work.
  const look = () => ask('/claude-accounts').then(take).catch(() => {});
  $effect(() => { const every = setInterval(look, 30000); return () => clearInterval(every); });

  const saysOf = (a) => (a.ended ? 'Sign-in ended' : !a.barred ? 'Connected'
    : `Claude does not let Agenity use it. Sign in to it again${a.id === 'host' ? '' : ', or take it out'}.`);
  const full = (q, of) => q && `${Math.round(q.used)} % of ${of} used${q.reset ? `, fresh again ${clock(q.reset)}` : ''}.`;
  const linesOf = (a) => (owners[a.id] ? linesOfTheirs(a) : linesOfMine(a));
  const linesOfTheirs = (a) => [
    lent[a.id] ? `Only the work that ${owners[a.id]} has ordered runs on it, and all work of ${lent[a.id].length > 1 ? 'the projects' : 'the project'} ${lent[a.id].join(', ')}.`
      : `Only the work that ${owners[a.id]} has ordered runs on it.`,
    left.includes(a.id) && `${owners[a.id]} is not here any more, so nothing runs on it. You can remove it.`,
  ].filter(Boolean);
  const linesOfMine = (a) => [
    [full(a.five_hours, 'the five hours'), full(a.week, 'the week')].filter(Boolean).join(' ') || (a.agents && 'Nobody knows yet how full it is.'),
    a.agents && `${a.moves ? 'Handing over' : 'At work'}: ${a.agents.map((name) => calledOf(name, true)).join(', ')}.`,
    a.next && mine.length > 1 && 'It is next: your agents go on here when the other one is nearly used up.',
    a.use === 'itself' && mine.length > 1 && 'Only agents that you start on it work here, and those that they start. When it is nearly used up, they pause until it is fresh again.',
    a.alone && a.use !== 'itself' && mine.filter((x) => x.maker === a.maker).length > 1 && 'No work comes here by itself from the other subscription of the same maker, which does not allow that.',
    lent[a.id] && `You have lent it to ${lent[a.id].join(', ')}: all work there may run on it, whoever has ordered it.`,
  ].filter(Boolean);
  let wrong = $state('');
  async function set(call) {
    wrong = news = '';
    try { await call(); } catch (e) { wrong = e?.message || String(e); }
    await look();
  }
  const use = (a, value) => set(() => ask(`/claude-accounts/${encodeURIComponent(a.id)}`, 'PATCH', { use: value }));
  const handOverNow = (a) => set(async () => {
    await ask(`/claude-accounts/${encodeURIComponent(a.id)}/hand-over`, 'POST', {});
    news = `The agents on ${a.label} hand over. That takes some minutes.`;
  });
  const takeBack = (a, project) => set(async () => {
    await ask(`/claude-accounts/${encodeURIComponent(a.id)}/lent/${encodeURIComponent(project)}`, 'DELETE');
    news = `${a.label} is not lent to ${project} any more.`;
  });
  const byItself = (on) => set(() => ask('/claude-accounts', 'PATCH', { hand_over: on }));

  const rows = $derived.by(() => {
    const places = register.places.map((p) => p.account).filter(Boolean); // they stand in their own step
    const added = (account) => account.startsWith('own-');
    const known = new Set(claude.map((a) => a.id));
    const kind = (a) => (a.maker ? register.providers.find((p) => p.id === a.maker)?.account : 'claude-oauth');
    return [
      ...claude.filter((a) => a.maker && !a.sign_in).map((a) => ({
        id: a.id, name: a.label, claude: a, lines: linesOf(a), wrong: !!a.ended, says: a.ended ? 'Its key is not accepted any more' : 'Connected', about: a.plan,
        installation: a.id.startsWith('installation:'),
        remove: async () => { await ask(`/vault/${encodeURIComponent(a.id)}`, 'DELETE'); await changed(''); },
      })),
      ...claude.filter((a) => !a.maker || a.sign_in).map((a) => ({
        id: a.id, name: a.label, again: kind(a), claude: a, lines: linesOf(a), wrong: !!(a.ended || a.barred), says: saysOf(a),
        about: [a.sign_in ? a.plan : 'Claude', !a.sign_in && a.plan && `${a.plan} plan`, a.email !== a.label && a.email, a.id === 'host' && 'the sign-in of your own Claude Code'].filter(Boolean).join(', '),
        // The one of this computer a person ends in their own terminal.
        remove: a.id === 'host' ? null : async () => { await ask(`/claude-accounts/${encodeURIComponent(a.id)}`, 'DELETE'); await changed(''); },
      })),
      ...vault.filter((v) => !places.includes(v.provider) && !known.has(v.id)).map((v) => ({
        id: v.id, name: v.label || v.id, about: register.providers.find((p) => p.account === v.provider)?.name ?? v.provider_label ?? v.provider,
        remove: async () => {
          await ask(added(v.provider) ? `/setup/models/${encodeURIComponent(v.provider)}` : `/vault/${encodeURIComponent(v.id)}`, 'DELETE');
          await changed('');
        },
      })),
      ...ofInstallation(register).filter((a) => !known.has(a.id)).map((a) => ({ id: a.id, name: a.provider_label, installation: true })),
    ].map((row) => (row.about === row.name ? { ...row, about: '' } : row))
      .map((row) => {
        const key = vault.find((v) => v.id === row.id), of = owners[row.id] || key?.owner;
        if (!of) return row;
        // Whoever has connected it decides about it, and nobody else signs in to it, changes it or removes it.
        const mayGo = left.includes(row.id) || key?.left;
        return { ...row, theirs: true, again: '', about: [row.about, `connected by ${of}`].filter(Boolean).join(', '), remove: mayGo ? row.remove : null };
      });
  });

  const sources = $derived(register.providers
    .filter((p) => takesKey(p) && p.account !== 'github-pat' && !p.id.startsWith('own-') && (p.models?.length || !p.speech))
    .sort((a, b) => a.name.localeCompare(b.name)));
  const plans = $derived(sources.filter((s) => s.plan));
  const signIns = $derived(Object.entries(SIGN_INS).filter(([kind]) => register.providers.some((p) => p.account === kind)));
  const services = $derived(sources.filter((s) => !s.plan));

  let open = $state(false);
  let others = $state(false); // the services that take a key are shown
  let what = $state('');     // a key of SIGN_INS, 'own' or the id of a source
  let again = $state(''); // the account that is signed in to again
  const source = $derived(sources.find((s) => s.id === what));
  const adding = $derived(open || (known && !rows.length));
  let adder = $state(null);

  let key = $state('');
  let own = $state({ name: '', address: '', key: '', model: '' });
  let models = $state([]); // at the address of one's own, where a person has to choose
  let busy = $state(false);
  let refused = $state('');

  function choose(id, account = '') {
    open = true;
    what = id;
    again = account;
    key = refused = news = '';
    own = { name: '', address: '', key: '', model: '' };
    models = [];
  }
  async function changed(words) {
    open = false;
    what = '';
    news = words;
    await load();
    onchange();
    await tick();
    adder?.focus();
  }

  async function send(event, call) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    refused = '';
    try {
      await call();
    } catch (e) {
      refused = e?.message || String(e);
    } finally {
      busy = false;
    }
  }
  const saveKey = (event) => send(event, async () => {
    const { account, name } = source;
    let label = name;
    for (let n = 2; vault.some((v) => v.label === label); n++) label = `${name} ${n}`;
    await ask('/vault', 'POST', { provider: account, label, value: key.trim() });
    await changed(`${label} is connected.`);
  });
  const saveOwn = (event) => send(event, async () => {
    const answer = await ask('/setup/models', 'POST', own);
    if (answer.models) {
      models = answer.models;
      own.model = models[0];
      return;
    }
    await changed(`${own.name.trim() || own.address} is connected, with ${answer.model}.`);
  });
  function otherAddress() { models = []; own.model = refused = ''; }
</script>

<div class="setup" data-testid="setup-models">
  {#if error}
    <p class="bad" role="alert">{error} <Button quiet onclick={load}>Try again</Button></p>
  {:else if !known}
    <Waiting what="your subscriptions" rows={2} />
  {/if}

  {#if rows.length}
    <ul class="entries" aria-label="Connected subscriptions">
      {#each rows as r (r.id)}
        <Entry {...r}>
          {#if r.again}<Button quiet aria-label={`Sign in to ${r.name} again`} onclick={() => choose(r.again, r.id)}>Sign in again</Button>{/if}
          {#if r.claude && !r.theirs && mine.length > 1}
            <label class="for">For&nbsp;<select aria-label={`What ${r.name} is for`} value={r.claude.use || ''} onchange={(e) => use(r.claude, e.currentTarget.value)}>
              <option value="">everything</option><option value="lead">leads</option><option value="helpers">helpers</option><option value="itself">only what I start on it</option>
            </select></label>
            {#if r.claude.agents && !r.claude.moves && r.claude.use !== 'itself'}<Button quiet aria-label={`Hand over the work on ${r.name} now`} onclick={() => handOverNow(r.claude)}>Hand over now</Button>{/if}
          {/if}
          {#if r.claude && !r.theirs}
            {#each lent[r.id] ?? [] as p (p)}<Button quiet aria-label={`Take ${r.name} back from ${p}`} onclick={() => takeBack(r.claude, p)}>Take back from {p}</Button>{/each}
          {/if}
        </Entry>
      {/each}
    </ul>
  {/if}
  {#if several() && known}
    <p>Your work runs on your own subscriptions only. To let a project use one of them whoever orders the work, open the project and lend it there.</p>
  {/if}
  {#if mine.length > 1 && rules}
    <label class="tick"><input type="checkbox" checked={handOver} onchange={(e) => byItself(e.currentTarget.checked)} />
      When a subscription is nearly used up, its agents hand their work over to the next one{several() ? ' of the same person' : ''}. Without this they pause until it is fresh again.</label>
  {:else if mine.length > 1}
    <p>When a subscription is nearly used up, its agents {handOver ? 'hand their work over to your next one' : 'pause until it is fresh again'}. {calledBy('')} has chosen that for everybody here.</p>
  {/if}
  {#if wrong}<p class="bad" role="alert">{wrong}</p>{/if}
  <p role="status" hidden={!news}>{news}</p>

  {#if known && rows.length}
    <p><Button bind:element={adder} quiet aria-expanded={adding} onclick={() => (open ? (open = false, what = '') : (open = true, news = ''))}>{adding ? 'Close' : 'Add a subscription'}</Button></p>
  {/if}
  {#if known && adding}
    <div class="choices" role="group" aria-label="What do you want to connect?">
      {#each signIns as [kind, s] (kind)}
        <button class="choice" type="button" disabled={busy} aria-pressed={what === kind} onclick={() => choose(kind)}>{s.maker} <small>your subscription</small></button>
      {/each}
      {#each plans as s (s.id)}
        <button class="choice" type="button" disabled={busy} aria-pressed={what === s.id} onclick={() => choose(s.id)}>{s.name} <small>your subscription</small></button>
      {/each}
      <button class="choice" type="button" disabled={busy} aria-pressed={what === OWN} onclick={() => choose(OWN)}>An address of your own <small>models in your company</small></button>
    </div>
    {#if services.length}
      <p><Button quiet aria-expanded={others} onclick={() => { others = !others; if (source && !source.plan) what = ''; }}>{others ? 'Fewer' : 'Other model services'}</Button></p>
    {/if}
    {#if others}
      <div class="choices" role="group" aria-label="Other model services">
        {#each services as s (s.id)}
          <button class="choice" type="button" disabled={busy} aria-pressed={what === s.id} onclick={() => choose(s.id)}>{s.name} <small>a key</small></button>
        {/each}
      </div>
    {/if}

    {#if SIGN_INS[what]}
      {#key what + again}
        <ClaudeAccountConnect kind={what} account={again} oncomplete={() => changed(`${signInOf(what).maker} is connected.`)} oncancel={() => { what = ''; open = false; }} />
      {/key}
    {:else if what === OWN}
      <form class="form" onsubmit={saveOwn}>
        <h3>Models at an address of your own</h3>
        <p>Any server that speaks the interface of OpenAI, as nearly all of them do.</p>
        {#if models.length}
          <Field label="Which model shall your lead use?"><select bind:value={own.model}>{#each models as m (m)}<option>{m}</option>{/each}</select></Field>
        {:else}
          <Field label="Address"><input type="text" inputmode="url" bind:value={own.address} placeholder="https://models.example.com/v1" autocomplete="off" autocapitalize="off" spellcheck="false" /></Field>
          <Field label="Key, if the server wants one"><input type="password" bind:value={own.key} autocomplete="off" /></Field>
          <Field label="A name for it"><input type="text" bind:value={own.name} placeholder="Our models" autocomplete="off" /></Field>
        {/if}
        {#if refused}<p class="bad" role="alert">{refused}</p>{/if}
        <div class="buttons">
          <Button full {busy} disabled={!own.address.trim()} type="submit">{busy ? 'Asking the server…' : 'Connect'}</Button>
          {#if models.length}<Button quiet onclick={otherAddress}>Another address</Button>{/if}
        </div>
      </form>
    {:else if source}
      <form class="form" onsubmit={saveKey}>
        <h3>{source.name}</h3>
        {#if source.about}<p>{source.about}</p>{/if}
        {#if source.get_key}<p><a href={source.get_key} target="_blank" rel="noreferrer">{source.plan ? 'The key of your plan is there' : 'Get a key there'}</a></p>{/if}
        <Field label={`The key for ${source.name}`}><input type="password" bind:value={key} placeholder="paste the key" autocomplete="off" /></Field>
        {#if refused}<p class="bad" role="alert">{refused}</p>{/if}
        <div class="buttons"><Button full {busy} disabled={!key.trim()} type="submit">{busy ? 'Saving…' : source.plan ? 'Connect' : 'Save key'}</Button></div>
      </form>
    {/if}
  {/if}
</div>

<style>
  .for { display: inline-flex; align-items: center; gap: var(--s1); color: var(--soft); }
  .for select { min-height: var(--size-tap); padding: 0 var(--s2); border: var(--size-stroke) solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font: inherit; }
</style>
