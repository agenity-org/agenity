<!--
  Connector: one service with all that a person can do with it: its accounts, what of it is switched on, a try, and for one that somebody brought the
  way to take it away. What works with it is named before it goes.

    c         the connector
    others    the IDs of the Git accounts that stand in another connector
    may       who looks may change this Agenity
    keeps     an account can be kept
    onread    the page reads the connectors again
    onsaid    (words) what was done
    ongone    (words) the whole connector is away
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Icon from '../Icon.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Switch from '../../parts/Switch.svelte';
  import Entry from '../setup/Entry.svelte';
  import SetupGit from '../setup/SetupGit.svelte';
  import AskFirst from '../ws/AskFirst.svelte';
  import { goesTo, isConnected, isOff, needsNone, oneAt, talksWith } from '../../lib/connectors.js';
  import { to } from '../../lib/here.svelte.js';
  import { ask as call, setupChanged } from '../../lib/setup.js';
  import { clockOf } from '../team/times.js';
  import { w } from '../../words/index.js';
  import AccountForm from './AccountForm.svelte';
  import Full from './Full.svelte';
  import Sign from './Sign.svelte';
  import SignIn from './SignIn.svelte';
  import UsedIn from './UsedIn.svelte';
  let { c, others = [], may = false, keeps = true, onread = () => {}, onsaid = () => {}, ongone = () => {} } = $props();
  const t = w.connectors, f = t.facts;
  const id = $props.id();
  const kinds = $derived([...new Set(c.gives.map((g) => g.kind))]), forms = $derived(c.gives.filter((g) => g.kind === 'code').map((g) => g.form));
  // What people sign in with is typed where it is tried, and is no account here.
  const signs = $derived(c.gives.find((g) => g.signs)), onlySigns = $derived(c.gives.every((g) => g.signs));
  const asks = $derived((c.asks ?? []).filter((a) => !a.signs_in)), own = $derived(c.origin === 'own'), there = $derived(isConnected(c)), called = (kind) => t.kinds[kind]?.[0] ?? kind;
  const state = $derived(c.trouble ? 'wrong' : isOff(c) ? 'off' : onlySigns ? (signs.in_use ? 'connected' : 'not') : c.accounts.some((a) => !a.rests) || !asks.length ? 'connected' : c.accounts.length ? 'rests' : needsNone(c) ? 'connected' : c.ready ? 'ready' : 'not');
  // A repository's service has its accounts in a form that knows more: an App, a sign-in there, which one is for new projects.
  const open = $derived(asks.filter((a) => !(forms.length && c.gives.every((g) => g.ask !== a.id || g.kind === 'code'))));
  const accounts = $derived(c.accounts.filter((a) => a.kept !== 'git')), GIT = { id: 'code', git: true };
  // Each way to connect an account, and what such an account is for. A person reads it where there is more than one.
  const ways = $derived([...(forms.length ? [GIT] : []), ...(keeps ? open : [])]);
  const serves = (ask) => (ask.git ? ['code'] : [...new Set(c.gives.filter((g) => g.ask === ask.id && !(forms.length && g.kind === 'code')).map((g) => g.kind))]).map(called).join(', ');
  const mixed = $derived(new Set([...(forms.length ? [GIT] : []), ...open].map(serves)).size > 1), one = $derived(forms.length + open.length < 2);
  // Models that cost per use have no other name here, as long as there is only one such service.
  const perUse = (g) => g.per_use && c.gives.filter((o) => o.per_use).length === 1;
  const nameOf = (ask) => (ask.git ? '' : c.gives.some((g) => g.ask === ask.id && g.name !== c.name && perUse(g)) ? t.perUse : ask.name);
  const wayOf = (ask) => [(mixed || ask.git) && serves(ask), nameOf(ask)].filter(Boolean).join(': ');
  const isFor = (a, ask) => (one || !ask ? '' : nameOf(ask) === a.name ? serves(ask) : wayOf(ask));
  const titleOf = (g) => { const is = perUse(g) ? t.perUse.toLowerCase() : g.name; return g.name === c.name || is === called(g.kind) ? called(g.kind) : `${called(g.kind)}: ${is}`; };

  let form = $state.raw(null), busy = $state(''), no = $state(''), found = $state.raw(null), first = $state.raw(null), adder = $state(null);
  // Whoever opens one that is not connected came to connect it. With more than one way they choose first.
  const shows = $derived(form ?? (there || !ways.length ? null : ways.length > 1 ? {} : { ask: ways[0] })), git = $derived(!!shows?.ask?.git);

  async function does(what, it) {
    busy = what; no = '';
    try { await it(); } catch (why) { no = why.message; await onread(); } // a switch shows again how it is
    busy = '';
  }
  async function connected(words) { form = null; found = null; await onread(); setupChanged(); onsaid(words); await tick(); adder?.focus(); }
  async function back() { form = null; await tick(); adder?.focus(); }
  /** The Git accounts are others now. With words one came or went, and the keyboard goes on here. */
  async function changed(words) { await onread(); setupChanged(); if (words) { await tick(); adder?.focus(); } }
  const tries = () => does('try', async () => { found = null; found = (await call(oneAt(c.id, 'try'), 'POST')).found; });
  // They say yes to what stands there. Has the connector moved on meanwhile, the account goes on resting.
  const goesOn = (a) => does(a.id, async () => { await call(oneAt(c.id, 'account'), 'POST', { ask: a.ask, account: a.id, to: a.rests }); await connected(t.goesThere(a.name || c.name)); });
  const remove = (a) => async () => {
    await call(a.kept === 'program' ? `/claude-accounts/${encodeURIComponent(a.id)}` : `/vault/${encodeURIComponent(a.id)}`, 'DELETE');
    await connected(t.removed(a.name));
  };

  // Before something goes, whoever works with it is named, and what goes on in its place.
  const uses = async (g) => (await call(`${oneAt(c.id, 'uses')}${g ? `?${new URLSearchParams({ kind: g.kind, gift: g.id })}` : ''}`)).uses;
  const tells = (all) => (all.length ? all.map((u) => (u.next ? t.sure.goesOn(u.what, u.next) : t.sure.ends(u.what, u.why))).join(' ') : t.sure.nobody);
  const turns = (g, on) => does(g.kind + g.id, async () => {
    if (!on) { const all = await uses(g); if (all.length) { first = { title: t.sure.off(g.name), text: tells(all), yes: t.sure.yesOff, does: () => turned(g, on) }; return; } }
    await turned(g, on);
  });
  async function turned(g, on) { await call(oneAt(c.id), 'PUT', { kind: g.kind, gift: g.id, on }); await onread(); setupChanged(); onsaid(t.saved); }
  const goes = () => does('away', async () => {
    first = { title: t.sure.remove(c.name), text: [tells(await uses()), t.sure.accounts(accounts.length)].filter(Boolean).join(' '), yes: t.sure.yes, danger: true, does: async () => { await call(oneAt(c.id), 'DELETE'); setupChanged(); ongone(t.removed(c.name)); } };
  });
  const yes = () => { const it = first; first = null; does('yes', it.does); };

  const facts = $derived([
    [f.name, c.name], [f.release, c.release], [f.page, c.page],
    [f.from, own ? f.own(c.from, c.by, c.at && clockOf(c.at)) : c.origin === 'brought' ? f.brought : f.builtIn],
    [f.offers, kinds.map(called).join(', ')],
    [f.speaks, [...new Set(c.gives.map((g) => g.form).filter(Boolean))].join(', ')],
    [f.asks, c.asks?.length ? [...new Set(c.asks.map((a) => f.with[a.with]))].join(', ') : f.nothing],
    [f.talks, [...talksWith(c), ...(talksWith(c).length < c.talks.length ? [f.nobody] : [])].join('\n') || f.nothing],
    [f.set, Object.entries(c.values ?? {}).map(([name, is]) => `${name} = ${is}`).join('\n')],
    [f.does, c.does?.join('\n')],
  ].filter(([, is]) => is));
</script>

<div class="head">
  <Sign {c} size={44} />
  <p>{c.about}<small>{kinds.map(called).join(', ')}</small></p>
  <b class="badge {state}" data-testid="connector-state">{t.state[state]}</b>
</div>
{#if c.trouble}<p class="bad" role="alert">{c.trouble}</p>{/if}
{#if signs}<SignIn {c} gift={signs} {onread} {onsaid} />{/if}

{#snippet rows()}
  {#each accounts as a (a.id)}
    {@const ask = asks.find((one) => one.id === a.ask)}
    <Entry name={a.name || ask?.name} about={[isFor(a, ask), a.more, a.owner && t.by(a.owner), a.works && t.atWork(a.works)].filter(Boolean).join(', ')} says={a.ended ? t.ended : a.rests ? t.rests : ''} lines={a.rests ? [a.mine ? t.restsMine(c.name, goesTo(a.rests)) : t.restsTheirs(c.name, goesTo(a.rests), a.owner)] : []} wrong={a.ended || !!a.rests} remove={a.mine || a.left ? remove(a) : null}>
      {#if a.used !== undefined && !a.ended}<Full name={a.name} used={a.used} />{/if}
      {#if a.ended && a.mine && ask}<Button quiet aria-label={t.signInAgainTo(a.name)} onclick={() => { form = { ask, account: a.id }; }}>{t.signInAgain}</Button>{/if}
      {#if a.rests && a.mine}<Button quiet busy={busy === a.id} aria-label={t.goThereOf(a.name || ask?.name, goesTo(a.rests))} onclick={() => goesOn(a)}>{t.goThere}</Button>{/if}
    </Entry>
  {/each}
{/snippet}
{#if forms.length || open.length}
  {#if c.accounts.length || !shows}
    <div class="top">
      <h3 id="{id}-accounts">{c.accounts.length || !needsNone(c) ? t.accounts(c.accounts.length) : t.worksWithout}</h3>
      {#if ways.length && !shows}<Button bind:element={adder} quiet sign="plus" onclick={() => { form = ways.length > 1 ? {} : { ask: ways[0] }; }}>{c.accounts.length ? t.another : t.connect}</Button>{/if}
    </div>
  {/if}
  {#if forms.length}
    <SetupGit only={{ kinds: forms, others }} within={{ use: one ? '' : called('code'), rows: accounts.length ? rows : null, label: `${id}-accounts`, oncancel: form ? back : null }} bind:adding={() => git, (is) => { form = is ? { ask: GIT } : null; }} onchange={changed} />
  {:else if accounts.length}<ul class="entries setup" aria-labelledby="{id}-accounts">{@render rows()}</ul>{/if}
  {#if !keeps && open.length}<p class="soft">{t.nobodyKeeps}</p>{/if}
  {#if shows?.ask && !git}{#key `${shows.ask.id} ${shows.account ?? ""}`}<AccountForm {c} ask={asks.find((one) => one.id === shows.ask.id) ?? shows.ask} account={shows.account} {may} {onread} onconnected={connected} oncancel={form ? back : null} />{/key}
  {:else if shows && !git}
    <div class="choose" role="group" aria-label={t.which}>{#each ways as ask (ask.id)}<Button sign="plus" onclick={() => { form = { ask }; }}>{wayOf(ask)}</Button>{/each}{#if form}<Button quiet onclick={back}>{w.parts.cancel}</Button>{/if}</div>{/if}
{/if}

{#if !onlySigns}
  <h3>{t.gives}</h3>
  <Rows>
    {#each c.gives as g (g.kind + g.id)}
      <Row title={titleOf(g)} more={[g.about, g.on && !g.signs && t.waits[g.kind]].filter(Boolean).join(' ')}>
        {#snippet tail()}{#if may && !g.fixed}<Switch label={g.name} options={[{ id: true, label: t.on }, { id: false, label: t.offs }]} value={g.on} disabled={!!busy} onchange={(on) => turns(g, on)} />{:else if !g.on}<span class="soft">{t.offs}</span>{/if}{/snippet}
      </Row>
    {/each}
    {#if c.used}<UsedIn {c} {may} {onread} {onsaid} />{/if}
  </Rows>
  {#if there && c.gives.some((g) => g.kind === 'documents' && g.on)}<p class="to"><Button quiet href={to('library', 'sources')}>{t.folders}</Button></p>{/if}
{/if}

{#if found}
  <h3>{t.found}</h3>
  <ul class="found" data-testid="connector-found">
    {#each found as one (one.kind + one.id)}<li class={one.came}><Icon name={one.came === 'works' ? 'check' : 'info'} size={20} /><span><b>{called(one.kind)} {t.came[one.came]}</b>{#if one.says}<small>{one.says}</small>{/if}{#if one.link}<Button quiet sign="out" href={one.link} target="_blank" rel="noopener">{t.solve}</Button>{/if}</span></li>{/each}
  </ul>
{/if}
{#if no}<p class="bad" role="alert">{no}</p>{/if}
<div class="does">
  {#if !onlySigns}<Button sign="check" busy={busy === 'try'} onclick={tries}>{busy === 'try' ? t.tries : t.try}</Button>{/if}
  {#if own && may}<Button danger busy={busy === 'away' || busy === 'yes'} onclick={goes}>{t.takeAway}</Button>{/if}
</div>

<h3>{t.knows}</h3>
<dl>{#each facts as [name, is] (name)}<dt>{name}</dt><dd>{is}</dd>{/each}</dl>

{#if first}<AskFirst title={first.title} text={first.text} yes={first.yes} danger={first.danger} onyes={yes} onno={async () => { first = null; await onread(); }} />{/if}

<style>
  .head { display: flex; align-items: center; gap: var(--s3); }
  .head p { flex: 1; min-width: 0; font-size: var(--small); }
  small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .badge { flex: none; max-width: 9rem; padding: 2px 10px; border-radius: var(--round-full); background: var(--tint); color: var(--soft); font-size: var(--small); text-align: center; }
  .badge:is(.connected, .ready) { color: var(--good); }
  .badge:is(.wrong, .rests) { color: var(--red); }
  h3 { margin-block: var(--s5) var(--s2); font-size: 1rem; }
  .top { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); margin-top: var(--s3); }
  .top h3 { margin: 0; }
  ul { margin: 0 0 var(--s3); padding: 0; list-style: none; }
  .to { margin-top: var(--s2); }
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { margin-block: var(--s3); color: var(--red); font-weight: var(--w-strong); }
  .choose, .does { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .does { margin-top: var(--s4); }
  .found li { display: flex; gap: var(--s2); padding-block: var(--s2); border-top: 1px solid var(--line); }
  .found li:first-child { border-top: 0; }
  .found span { min-width: 0; overflow-wrap: anywhere; }
  .works > :global(svg) { color: var(--good); }
  .fails > :global(svg) { color: var(--red); }
  dl { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--s1) var(--s3); margin: 0; padding: var(--s4); border-radius: var(--round); background: var(--tint); font-family: var(--code); font-size: var(--small); }
  dt { color: var(--soft); }
  dd { margin: 0; white-space: pre-line; overflow-wrap: anywhere; }
  :global(.entries.setup) { border-bottom: 0; }
</style>
