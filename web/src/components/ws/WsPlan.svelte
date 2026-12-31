<!--
  WsPlan: the plans of the leads, and what waits for the person. A lead works by its plan from the
  moment it has one: one line on Home says so and leads to the whole plan, until the person has read
  it or written to the lead. The other places say who works on what themselves. Where a lead wants more than they have
  set, or they want to be asked first, a question to them waits, on Home and in the conversation (Question.svelte). Another
  line says it to whoever is not asked, until somebody has written to the lead. Nothing is approved here. An agent that has
  used its money stops, and a line lets the person give it more.

  Each line belongs to its project and stands whole where the page is about that one. For all the others there is one line
  at most, however many wait there, and it leads to them.

  Props:
    sessions    as the workspace told them last
    about       the project that the page is about, "" for none or all of them
    onchanged() an agent has more money
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Notice from '../../parts/Notice.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { w } from '../../words/index.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { go, here, to } from '../../lib/here.svelte.js';
  import { chatOf } from '../../lib/chats.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { loadPeople, people } from '../../lib/people.svelte.js';
  import { moneyOf, planOf, readPlan, toMoney, wantsMoney } from '../../lib/plan.svelte.js';
  import { choose, project, projectName } from '../../lib/project.svelte.js';

  const p = w.plan;
  let { sessions = [], about = '', onchanged } = $props();

  const READ = 'ws-plans-read'; // lead → the time of its plan that was read here
  let read = $state((() => { try { return JSON.parse(localStorage.getItem(READ)) || {}; } catch { return {}; } })());
  const holds = (s) => s.plan?.state === 'approved' && !!s.plan.how;
  const partly = (p) => p.state === 'waits' && !!p.before && p.before.at === p.at; // see Plan in plan.go
  const asksMe = (s) => !!chatOf(s.name)?.open?.some((q) => q.plan);
  let waiting = $derived(sessions.filter((s) => s.plan?.state === 'waits' && !s.plan.heard && !asksMe(s)));
  let begun = $derived(here.under.place !== 'home' || isPast() ? [] : sessions.filter((s) => holds(s) && !s.plan.heard && read[s.name] !== s.plan.at && (!here.project || here.project === s.team)));
  let chooses = $state(false); // which of several plans they want to read
  const lead = $derived(planOf()); // whose plan is open
  let shown = $state(null); // the plan as it was opened; the list is read again every few seconds

  const used = (s) => (s?.spent?.usd ?? 0) + (s?.spent_below?.usd ?? 0);
  const most = (s) => s.stat_sheet?.token_budget_usd ?? 0;

  let empty = $derived(sessions.filter((s) => most(s) > 0 && used(s) >= most(s)));
  // What is of the project that the page is about, and of the others.
  const own = (s) => project.all.length < 2 || s.team === about;
  const ownMoney = $derived(empty.filter((s) => own(s) || s.name === wantsMoney()));
  const others = $derived([...empty.filter((s) => !ownMoney.includes(s)).map((s) => ({ s, says: p.needsMoney })), ...waiting.filter((s) => !own(s) && !empty.includes(s)).map((s) => ({ s, says: p.hasPlan }))]);
  const whose = (s) => w.home.of(calledOf(s.name), projectName(s.team));
  let which = $state(false); // of several others, which one they want to see
  function there({ s }) { which = false; choose(s.team); go(to('home'), { replace: true }); }
  $effect(() => { about; here.under.place; return () => { which = false; toMoney(''); }; });

  let more = $state({});     // agent → the new sum that the person wrote
  let refused = $state({});  // agent → why not
  const sum = (s) => more[s.name] ?? Math.ceil(most(s) * 2);
  async function give(s) {
    refused = { ...refused, [s.name]: '' };
    try {
      await post(s.name, 'money', { usd: Number(sum(s)) || 0 });
      more = { ...more, [s.name]: undefined };
      await onchanged?.();
    } catch (e) {
      refused = { ...refused, [s.name]: e.message || String(e) };
    }
  }
  async function post(name, what, body) {
    const r = await fetch(`/api/v1/sessions/${encodeURIComponent(name)}/${what}`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
    if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
  }

  // The daemon says it until they have read it, on whatever device.
  async function hasReadIt() { try { await ask('/people/me', 'PATCH', { read: true }); } finally { await loadPeople().catch(() => {}); } }

  // Another browser has come in as them. Each of their own says so, until it is read there.
  const came = $derived((people().browsers ?? []).filter((b) => b.new));
  async function itWasMe() { try { await ask('/people/me', 'PATCH', { browsers: true }); } finally { await loadPeople().catch(() => {}); } }

  const open = (s) => readPlan(s.name);
  function close() {
    if (lead && shown?.state === 'approved') {
      read = { ...read, [lead]: shown.at };
      try { localStorage.setItem(READ, JSON.stringify(read)); } catch {}
    }
    readPlan(''); shown = null;
  }
  // It is answered, or the lead proposed another one meanwhile: that one is shown.
  $effect(() => {
    if (!lead) return;
    const now = sessions.find((s) => s.name === lead);
    if (!now?.plan || now.plan.state !== 'waits' && !holds(now) || shown?.state === 'waits' && holds(now)) close();
    else if (now.plan.at !== shown?.at) shown = $state.snapshot(now.plan);
  });
</script>

{#if people().found}
  <Notice needs data-testid="found-line">
    {w.people.found}
    {#snippet actions()}<Button onclick={hasReadIt}>{w.people.haveRead}</Button>{/snippet}
  </Notice>
{/if}

{#if came.length}
  <Notice needs data-testid="browser-line">
    {w.people.came(came)} <a href={to('settings', 'people')}>{w.people.cameWhere}</a>.
    {#snippet actions()}<Button onclick={itWasMe}>{w.people.wasMe}</Button>{/snippet}
  </Notice>
{/if}

{#each waiting.filter(own) as s (s.name)}
  <Notice needs data-testid="plan-line">
    <b>{calledOf(s.name, true)}</b>{partly(s.plan) ? p.wantsMore(s.plan) : p.has}
    {#snippet actions()}<Button onclick={() => open(s)}>{p.read}</Button>{/snippet}
  </Notice>
{/each}

{#if begun.length && (about || !others.length)}
  <Notice line data-testid="plan-begun">
    {#if begun.length === 1}<b>{calledOf(begun[0].name, true)}</b>{p.begun}{:else}{p.several(begun.length)}{/if}
    {#snippet actions()}<Button quiet onclick={() => { if (begun.length === 1) open(begun[0]); else chooses = true; }}>{begun.length === 1 ? p.readIt : p.readThem}</Button>{/snippet}
  </Notice>
{/if}
{#if chooses && begun.length}
  <Sheet title={p.plans} onclose={() => (chooses = false)}>
    <Rows label={p.plans}>{#each begun as s (s.name)}<Row title={calledOf(s.name, true)} more={p.limits(s.plan)} onclick={() => { chooses = false; open(s); }} />{/each}</Rows>
  </Sheet>
{/if}

{#each ownMoney as s (s.name)}
  <Notice needs trouble={refused[s.name]} data-testid="money-line">
    <b>{calledOf(s.name, true)}</b>{p.spent(most(s))}
    {#snippet actions()}
      <label>{p.upTo} <input id={moneyOf(s.name)} type="number" min="0" step="0.5" value={sum(s)} oninput={(e) => (more = { ...more, [s.name]: e.currentTarget.value })} /></label>
      <Button onclick={() => give(s)}>{p.goOn}</Button>
    {/snippet}
  </Notice>
{/each}

{#if others.length}
  <Notice line needs data-testid="elsewhere-line">
    {#if others.length === 1}<b>{whose(others[0].s)}</b>{others[0].says}{:else}{p.elsewhere(others.length, about)}{/if}
    {#snippet actions()}<Button quiet onclick={() => { if (others.length === 1) there(others[0]); else which = true; }}>{p.goThere}</Button>{/snippet}
  </Notice>
{/if}
{#if which && others.length > 1}
  <Sheet title={p.whoNeeds} onclose={() => (which = false)}>
    <Rows label={p.whoNeeds}>{#each others as one (one.s.name)}<Row title={whose(one.s)} more={one.says.trim()} onclick={() => there(one)} />{/each}</Rows>
  </Sheet>
{/if}

{#if shown}
  <Sheet title={p.title(calledOf(lead, true))} onclose={close}>
    <blockquote>{shown.goal}</blockquote>
    <p>{shown.how}</p>
    {#if shown.agents?.length}
      <h3>{p.helps}</h3>
      <Rows label={p.helps}>{#each shown.agents as a}<Row title={a.does} more={p.runs(a)} />{/each}</Rows>
    {:else}<p>{p.alone(lead)}</p>{/if}
    {#if p.most(shown)}<p>{p.most(shown)}</p>{/if}
    {#if partly(shown)}<p data-testid="until-yes">{p.untilYes(shown.before)}</p>{/if}
    {#if shown.usd}<p class="soft">{p.used(used(sessions.find((s) => s.name === lead)))}</p>{/if}
    {#if shown.state === 'approved'}<p>{p.different}</p>{/if}
    {#if shown.uncounted?.length}<p class="soft" data-testid="uncounted">{p.uncounted(shown.uncounted)}</p>{/if}
  </Sheet>
{/if}

<style>
  p { margin-top: var(--s3); white-space: pre-wrap; }
  h3 { margin: var(--s5) 0 var(--s1); font-size: 1.0625rem; }
  blockquote { margin: 0; max-height: 9rem; padding-inline-start: var(--s3); border-inline-start: 4px solid var(--line); color: var(--soft); white-space: pre-wrap; overflow-y: auto; }
  a { color: inherit; }
  .soft { color: var(--soft); font-size: var(--small); }
  label { display: flex; align-items: center; gap: var(--s2); }
  input { width: 6rem; min-height: var(--size-tap); padding: 0 var(--s2); border: var(--size-stroke) solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font-size: max(1rem, 16px); }
</style>
