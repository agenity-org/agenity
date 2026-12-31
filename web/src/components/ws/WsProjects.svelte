<!--
  WsProjects — the projects on which several people work, each with an Agenity of their own.
  One line under the top bar while an agent waits for the person to decide about a ticket. The
  dialog, from the account menu, starts a project, joins one of somebody else, and shows each
  (WsProject). An invitation with which Agenity was started opens it by itself, once the setup
  is done; who has no team yet gets one with a lead.

  Props:
    open        whether the dialog is there (bindable)
    sessions, teams   as the workspace told them last
    onstarted(name, team)   a lead was started for a project that the person joined
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Field from '../../parts/Field.svelte';
  import Notice from '../../parts/Notice.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { w } from '../../words/index.js';
  import { free, leadFor, startLead, there, trustFolder } from '../../lib/lead.js';
  import { ask as askSetup, onSetupChanged } from '../../lib/setup.js';
  import WsProject from './WsProject.svelte';

  const id = $props.id(), o = w.others;
  let { open = $bindable(false), sessions = [], teams = [], onstarted = () => {} } = $props();

  const API = '/api/v1/projects';
  let projects = $state([]);
  let hub = $state('');
  let step = $state('');        // '' the list, 'start', 'join', 'lead': joined, and the lead did not start
  let error = $state('');
  let silent = $state('');      // why the list cannot be read
  let busy = $state(false);
  let refused = $state({});     // the wish → why not

  // The teams of the agents that run too: the workspace lists no team that nobody has made.
  let names = $derived([...new Set([...sessions.map((s) => s.team).filter(Boolean), ...teams.map((t) => t.name || t)])].sort());
  let wishes = $derived(projects.flatMap((p) => (p.wishes || []).map((w) => ({ ...w, p, key: `${p.id} ${w.number}` }))));

  // What the person writes. A list that is read again changes none of it.
  const nothing = () => ({ name: '', repo: '', team: names.length === 1 ? names[0] : '', you: '', code: true, link: '', self: false });
  const NEW = ' new'; // no team can have this name
  let atWork = $derived([...new Set(sessions.filter((s) => !s.exited).map((s) => s.team).filter(Boolean))]);
  let form = $state(nothing());
  let invited = $state(null);   // what an invitation is for

  async function ask(method, path, body) {
    const r = await fetch(API + path, { method, headers: { 'content-type': 'application/json' }, body: body && JSON.stringify(body) });
    const answer = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(answer.error || `HTTP ${r.status}`), { status: r.status });
    return answer;
  }

  let asked = 0, newest = 0;
  async function read() {
    const mine = ++asked;
    try {
      const got = await ask('GET', '');
      if (mine < newest) return; // a later answer was faster
      newest = mine;
      projects = got.projects || [];
      hub = got.hub || '';
      invitation = got.invitation || '';
      silent = '';
    } catch (e) {
      if (mine >= newest) silent = e.message || String(e);
    }
  }
  $effect(() => {
    read();
    const again = setInterval(() => { if (!document.hidden) read(); }, open ? 3000 : 15000);
    return () => clearInterval(again);
  });

  // Does something, says why not, and shows what is new.
  async function run(what) {
    busy = true;
    error = '';
    try {
      await what();
      await read();
    } catch (e) {
      error = e.message || String(e);
    } finally {
      busy = false;
    }
  }
  function go(to) { step = to; error = ''; invited = null; form = nothing(); }
  function close() { open = false; go(''); }

  // The invitation with which Agenity was started. The person sees it when the setup is done:
  // before that they could not work on the project.
  let invitation = $state('');
  let isSet = $state(false);
  let shown = ''; // it opens by itself once
  $effect(() => {
    if (!invitation || isSet) return;
    let first = true;
    const see = async () => {
      const now = await askSetup('/setup').catch(() => null);
      if (now?.done && (first || now.finished)) isSet = true; // done at the first look: nobody is in the setup
      if (now) first = false;
    };
    see();
    const again = setInterval(see, 3000), off = onSetupChanged(see);
    return () => { clearInterval(again); off(); };
  });
  $effect(() => { if (invitation && isSet && !open && shown !== invitation) { shown = invitation; seeIt(); } });
  function seeIt() { open = true; go('join'); form.link = invitation; look(); }

  const start = () => run(async () => {
    await ask('POST', '', { name: form.name.trim(), repo: form.repo.trim(), team: form.team, you: form.you.trim(), code: form.code });
    go('');
  });
  const look = () => run(async () => {
    invited = await ask('POST', '/look', { link: form.link });
    form.team = atWork.length === 1 ? atWork[0] : atWork.length ? '' : NEW;
  });
  let lead = null; // the one that is started for the new team
  const join = () => run(async () => {
    let team = form.team;
    lead = null;
    if (team === NEW) { // first what can be missing: nobody is in a project without an agent then
      const [who, { names: taken, used }] = await Promise.all([leadFor(invited.repo), there()]);
      team = free(invited.name, (n) => used(n));
      lead = { ...who, team, name: free('lead', (n) => taken.includes(n)), goal: o.goal(invited.name, invited.lead) };
    }
    try {
      await ask('POST', '/join', { id: invited.id, you: form.you.trim(), team, self: form.self });
    } catch (e) {
      // What the invitation is for may have changed: the next yes is for what stands here then.
      if (e.status === 409) invited = await ask('POST', '/look', { link: form.link }).catch(() => invited);
      throw e;
    }
    if (!lead) return go('');
    step = 'lead';
    await begin();
  });
  let trust = $state(''); // the folder whose settings the person has to allow first
  let anyway = $state(false); // only memory is missing, and the person may start it all the same
  async function begin() {
    try {
      if (trust) await trustFolder(trust);
      trust = '';
      await startLead({ ...lead, anyway });
    } catch (e) { trust = e.trust || trust; anyway = !!e.anyway; throw e; }
    const { name, team } = lead;
    close();
    onstarted(name, team);
  }
  const decline = () => run(async () => { await ask('DELETE', '/' + invited.id, { link: form.link }); go(''); });

  async function decide(w, yes) {
    refused = { ...refused, [w.key]: '' };
    busy = true;
    try {
      await ask('POST', `/${w.p.id}/wishes/${w.number}`, { yes });
      await read();
    } catch (e) {
      refused = { ...refused, [w.key]: e.message || String(e) };
    } finally {
      busy = false;
    }
  }
</script>

{#each wishes as wish (wish.key)}
  {@const [who, what] = o.wants(wish.agent || o.you, wish.number, wish.p.local)}
  <Notice needs trouble={refused[wish.key]} data-testid="wish-line">
    <b>{who}</b>{what}
    {#snippet actions()}
      <Button disabled={busy} onclick={() => decide(wish, true)}>{o.yes}</Button>
      <Button disabled={busy} onclick={() => decide(wish, false)}>{o.no}</Button>
    {/snippet}
  </Notice>
{/each}

{#if invitation && !open}
  <Notice needs={isSet} data-testid="invitation-line">
    {o.invited} {isSet ? '' : o.afterSetup}
    {#snippet actions()}{#if isSet}<Button onclick={seeIt}>{o.lookAtIt}</Button>{/if}{/snippet}
  </Notice>
{/if}

{#snippet team(label, made = false)}
  <Field {label}>
    <select bind:value={form.team} required>
      <option value="" disabled>{o.chooseTeam}</option>
      {#if made}<option value={NEW}>{o.newTeam}</option>{/if}
      {#each names as n}<option value={n}>{n}</option>{/each}
    </select>
  </Field>
{/snippet}

{#snippet back()}<Button disabled={busy} onclick={() => go('')}>{o.back}</Button>{/snippet}
{#snippet main(words)}<Button full {busy} type="submit" form="{id}-form">{words}</Button>{/snippet}

{#if open}
  <Sheet title={step === 'start' ? o.start : step ? o.join : o.title} fixed={!!step} onclose={close}>
    {#if step === 'start'}
      <form id="{id}-form" onsubmit={(e) => { e.preventDefault(); start(); }}>
        <p class="soft">{o.startWhy}</p>
        <Field label={o.name}><input bind:value={form.name} placeholder="shop" required autocomplete="off" /></Field>
        <Field label={o.repo}><input bind:value={form.repo} placeholder="https://github.com/example/shop" required autocomplete="off" /></Field>
        {@render team(o.leads)}
        <Field label={o.yourName}><input bind:value={form.you} placeholder="ada" required autocomplete="off" /></Field>
        <fieldset>
          <legend>{o.mayCode}</legend>
          <label><input type="radio" bind:group={form.code} value={true} /> {o.codeYes}</label>
          <label><input type="radio" bind:group={form.code} value={false} /> {o.codeNo}</label>
        </fieldset>
      </form>
    {:else if step === 'join' && !invited}
      <form id="{id}-form" onsubmit={(e) => { e.preventDefault(); look(); }}>
        <Field label={o.link} why={o.linkWhy}><input bind:value={form.link} placeholder="https://…/join#…" required autocomplete="off" /></Field>
      </form>
    {:else if step === 'join'}
      {@const [who, asks, at] = o.invites(invited.lead)}
      <form id="{id}-form" onsubmit={(e) => { e.preventDefault(); join(); }}>
        <p data-testid="invited"><b>{who}</b>{asks}<b>{invited.name}</b>{at}{invited.repo}.</p>
        <p class="soft">{o.joinWhy}</p>
        <Field label={o.yourName}><input bind:value={form.you} placeholder="ben" required autocomplete="off" /></Field>
        {@render team(o.worksOn, true)}
        <fieldset>
          <legend>{o.maySelf}</legend>
          <label><input type="radio" bind:group={form.self} value={false} /> {o.selfNo}</label>
          <label><input type="radio" bind:group={form.self} value={true} /> {o.selfYes}</label>
        </fieldset>
      </form>
    {:else if step === 'lead'}
      <p>{busy ? o.leadStarts : o.leadDidNot}</p>
    {:else}
      {#if silent}<Trouble title={o.notShown} why={silent} onagain={read} />
      {:else if !projects.length}<Empty title={o.none}>{o.noneWhy}</Empty>{/if}
      {#each projects as p (p.id)}
        <WsProject {p} {hub} teams={names} {ask} onchanged={read} />
      {/each}
    {/if}
    {#if step && error}<p class="trouble" role="alert">{error}</p>{/if}
    {#snippet actions()}
      {#if step === 'start'}{@render main(o.begin)}{@render back()}
      {:else if step === 'join' && !invited}{@render main(busy ? o.looking : o.lookAtIt)}{@render back()}
      {:else if step === 'join'}{@render main(busy ? o.moment : o.yesJoin)}<Button disabled={busy} onclick={decline}>{o.decline}</Button>{@render back()}
      {:else if step === 'lead'}<Button full {busy} onclick={() => run(begin)}>{trust ? w.begin.trust : anyway ? w.begin.anyway : o.startAgain}</Button>{@render back()}
      {:else}<Button full onclick={() => go('start')}>{o.start}</Button><Button onclick={() => go('join')}>{o.join}</Button>{/if}
    {/snippet}
  </Sheet>
{/if}

<style>
  form > p, form > :global(.field) { margin-bottom: var(--s4); }
  .soft { color: var(--soft); }
  fieldset { margin: 0; padding: 0; border: 0; }
  legend { padding: 0; font-weight: var(--w-strong); }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  input[type='radio'] { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .trouble { margin-top: var(--s4); color: var(--red); font-weight: var(--w-strong); }
</style>
