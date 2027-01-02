<!--
  SignInDocuments: the accounts with which a person reads their own documents at this service (docs/adr/0050, 0097): how each of them is, a new sign-in in the
  browser or with a code, and the end of one. Before the first one somebody says here as whom this Agenity comes to the service, where it lets only programs in
  that it knows. Which folders are read is chosen in the Library. No password is ever written here.

    c         the connector
    came      how a sign-in was from which the browser comes back, a word of w.documents.ended, '' for none
    keeps     an account can be kept
    onread    the page reads the connectors again
    only      on the page My accounts: the ID of the one account that is shown, or '' for a new one
    onleft    ({ text, link, open }) the one that was shown is away, and where the service says what is allowed yet
-->
<script>
  import { tick, untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Switch from '../../parts/Switch.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { forgetKept } from '../../lib/kept.svelte.js';
  import { when } from '../../lib/library.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { clock, connection, out, rests } from '../../lib/sources.js';
  import { lang, say, w } from '../../words/index.js';
  import AskFirst from '../ws/AskFirst.svelte';
  let { c, came = '', keeps = true, onread = () => {}, only = null, onleft = () => {} } = $props();
  const t = w.documents, k = w.connectors, id = $props.id();

  let is = $state.raw(null), trouble = $state(''), now = $state(Date.now());
  const one = $derived(is?.signs.find((s) => s.kind === c.id)), all = $derived((is?.connections ?? []).filter((o) => o.kind === c.id && (only === null || o.id === only))), at = $derived(one?.name ?? c.name);
  const r = $derived(one?.registration), gives = $derived(one?.gives.filter((g) => g.on) ?? []), sites = $derived(!!one?.gives.some((g) => g.sites));
  async function load() {
    try { is = await ask('/sources'); trouble = ''; now = Date.now(); } catch (e) { trouble = e.message; }
  }
  $effect(() => onBack(load));

  let form = $state.raw(null); // { again }: somebody signs in, with the connection that gets a new sign-in
  let code = $state.raw(null), changes = $state(false), gift = $state('');
  let said = $state.raw(null), first = $state(false), busy = $state(''), wrong = $state.raw(null), adder = $state(null); // wrong: { at, why, field }
  // Whoever opens one that is not connected came to connect it.
  const can = $derived(!!one && keeps && !is.rests && gives.length > 0), shows = $derived(can ? form ?? (all.length || only ? null : {}) : null);
  const step = $derived(!shows ? '' : changes || (one.registers && !r.client) ? (r.may ? 'register' : 'nobody') : code ? 'code' : 'sign');
  const chosen = $derived(gives.find((g) => g.id === gift) ?? gives.find((g) => shows?.again && !!g.sites === !!shows.again.sites) ?? gives[0]);

  async function does(name, what) {
    busy = name; wrong = null;
    try { await what(); } catch (e) { wrong = { at: name, why: t.ended[e.answer?.state]?.(at) || e.message, field: e.answer?.field }; }
    busy = '';
  }
  function begins(again = null) { said = null; wrong = null; code = null; changes = false; gift = ''; form = { again }; }
  async function back() { form = null; code = null; changes = false; wrong = null; await tick(); adder?.focus(); }
  const ends = (how) => ({ text: (t.ended[how] || t.ended.silent)(at), good: how === 'connected', id: how === 'admin' ? r?.client : '' });

  const want = () => ({ kind: c.id, sites: !!chosen?.sites, again: shows.again?.id || '' });
  const browser = () => does('browser', async () => {
    const { address } = await ask('/sources/sign-in', 'POST', { ...want(), from: location.search });
    location.assign(address);
    await new Promise(() => {}); // the page goes
  });
  const withCode = () => does('code', async () => { code = await ask('/sources/code', 'POST', want()); });
  $effect(() => {
    if (!code || code.how) return;
    const { id } = code;
    const looks = setInterval(async () => {
      const now = await ask(`/sources/code?id=${encodeURIComponent(id)}`, 'GET', undefined, { waits: false }).catch((e) => (e.status === 404 ? { ...code, how: 'late' } : null));
      if (!now?.how || code?.id !== id) return;
      if (now.how !== 'connected') { code = now; return; }
      await Promise.all([load(), onread()]);
      said = ends(now.how);
      back();
    }, 2000);
    return () => clearInterval(looks);
  });

  let client = $state(''), tenant = $state(''), reach = $state('some'), steps = $state(true);
  function knows() { client = r.client; tenant = r.tenant || ''; reach = r.all ? 'all' : 'some'; steps = !r.client; }
  function register(e) {
    e.preventDefault();
    does('register', async () => { is = await ask('/sources/registration', 'PUT', { kind: c.id, client, tenant, all: reach === 'all' }); changes = false; });
  }

  // Before a sign-in goes the person reads what goes with it, also where that is another project.
  const count = (o) => [...o.places, ...(o.beside ?? [])].reduce((n, p) => n + p.files, 0);
  const leaves = (o) => { said = null; first = { title: t.disconnectIt(o.account), text: t.disconnects(count(o), say(count(o)), !!o.beside?.length, at), yes: t.disconnect, does: () => does(o.id, () => left(o)) }; };
  async function left(o) {
    const { documents: n, key } = await ask(`/sources/${encodeURIComponent(o.id)}`, 'DELETE');
    forgetKept(); // what was read is gone, also out of the memory of this page
    const now = { text: (key ? t.gone : t.goneKept)(n, say(n), at), good: key, link: one?.page.permissions };
    if (only) { await onleft({ text: now.text, link: now.link, open: t.permissions(at) }); return; }
    await Promise.all([load(), onread()]);
    said = now;
    await tick();
    adder?.focus();
  }
  $effect(() => { untrack(async () => { await load(); if (one) { knows(); if (came) said = ends(came); } }); });

  const words = $derived({ clock, say, when: (at) => when(at, now, lang) });
  const how = (o) => (o.state === 'off' ? t.off : connection(o, words));
</script>

{#if !is && trouble}<Trouble title={w.sources.failed} why={trouble} onagain={load} />
{:else if !is}<Waiting what={w.sources.what} rows={2} />
{:else}
  {#if only === null}<div class="top">
    <h3 id="{id}-accounts">{k.accounts(all.length)}</h3>
    {#if can && !shows}<Button bind:element={adder} quiet sign="plus" onclick={() => begins()}>{k.another}</Button>{/if}
  </div>{/if}
  {#if said}
    <div class="said" class:bad={!said.good} role={said.good ? 'status' : 'alert'} data-testid="source-said">
      <p>{said.text}{#if said.link}{' '}<a href={said.link} target="_blank" rel="noopener noreferrer">{t.permissions(at)}</a>{/if}</p>
      {#if said.id}<p>{t.application}: <code>{said.id}</code></p>{/if}
    </div>
  {/if}
  {#if all.length}
    <Rows label={k.accounts(all.length)}>
      {#each all as o (o.id)}
        <Row title={o.account} more={how(o)} data-testid="connection">
          {#snippet tail()}<Button quiet busy={busy === o.id} label={t.disconnectIt(o.account)} onclick={() => leaves(o)}>{t.disconnect}</Button>{/snippet}
          <div class="does">
            {#if out(o) && can}<Button full label={t.signInOf(o.account)} onclick={() => begins(o)}>{t.signIn}</Button>
            {:else if !out(o) && !rests(o) && o.state !== 'off'}<Button full={!o.places.length && !o.beside} quiet={!!o.places.length || !!o.beside} href={to('library', 'sources')} label={t.foldersOf(o.account)}>{t.folders}</Button>{/if}
          </div>
          {#if wrong?.at === o.id}<p class="bad" role="alert">{w.sources.notDone}. {wrong.why}</p>{/if}
        </Row>
      {/each}
    </Rows>
  {/if}
  {#if is.rests}<p class="soft">{t.rests}</p>{:else if !keeps}<p class="soft">{k.nobodyKeeps}</p>{/if}

  {#if shows}
    <section class="form" aria-labelledby="{id}-form-title" data-testid="source-connect">
      <h4 id="{id}-form-title">{step === 'register' || step === 'nobody' ? t.registerTitle(at) : step === 'code' ? t.codeTitle(at) : shows.again ? t.signInOf(shows.again.account) : t.signTitle(at)}</h4>
      {#if step === 'nobody'}<p>{t.notMay(at)}</p>
      {:else if step === 'register'}
        <p>{t.register(at)}</p>
        {#if sites}<div class="which"><b>{t.reach}</b><Switch label={t.reach} bind:value={reach} options={[{ id: 'some', label: t.reachSome }, { id: 'all', label: t.reachAll }]} /><p class="soft">{t.reachWhy[reach]}</p></div>{/if}
        <Fold title={t.steps(at)} says={t.stepsSay} level={5} open={steps} onopen={(on) => (steps = on)}>
          <ol>
            {#each one.page[reach] ?? [] as s, i (i)}<li>{s.does}{#if s.code}<code>{s.code}</code>{/if}</li>{/each}
          </ol>
          {#if one.page.registers}<p><Button quiet sign="out" href={one.page.registers} target="_blank" rel="noopener noreferrer">{t.registers(at)}</Button></p>{/if}
        </Fold>
        <form id="{id}-form" onsubmit={register}>
          <Field label={one.page.client.name} why={one.page.client.why} trouble={wrong?.field === 'client' ? wrong.why : ''} code><input bind:value={client} required autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="60" /></Field>
          {#if one.page.tenant.name}<Field label={one.page.tenant.name} why={one.page.tenant.why} trouble={wrong?.field === 'tenant' ? wrong.why : ''} code><input bind:value={tenant} autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="120" /></Field>{/if}
        </form>
      {:else if step === 'code'}
        {#if code.how}<p class="bad" role="alert">{ends(code.how).text}</p>{#if code.how === 'admin'}<p>{t.application}: <code>{r.client}</code></p>{/if}
        {:else}
          <p class="code"><span>{t.code}</span><code data-testid="source-code">{code.code}</code></p>
          <p>{t.codeEnds(clock(code.ends))}</p>
          <p class="soft">{t.codeOnly}</p>
          <p class="soft" role="status">{t.waits(at)}</p>
        {/if}
      {:else}
        <p>{t.how(at)}</p>
        {#if gives.length > 1 || chosen.sites}<div class="which">{#if gives.length > 1}<b>{t.which}</b><Switch label={t.which} value={chosen.id} onchange={(is) => { gift = is; }} options={gives.map((g) => ({ id: g.id, label: g.name }))} />{/if}{#if chosen.sites}<p class="soft">{r.all ? t.sitesAll : t.sitesSome}</p>{/if}</div>{/if}
        {#if !is.contained}<p>{t.alone(at)}</p>{/if}
        {#if !r.browser}<p>{t.onlyCode(at)}</p>{/if}
      {/if}
      {#if wrong && !wrong.field && ['register', 'browser', 'code'].includes(wrong.at)}<p class="bad" role="alert">{wrong.at === 'register' ? `${t.notSaved}. ` : ''}{wrong.why}</p>{/if}
      <div class="does">
        {#if step === 'register'}<Button full type="submit" form="{id}-form" busy={busy === 'register'}>{t.save}</Button>
        {:else if step === 'code'}
          {#if code.how}<Button full onclick={() => { code = null; }}>{t.begin}</Button>
          {:else}<Button full sign="out" href={code.at} target="_blank" rel="noopener noreferrer">{t.toCode(at)}</Button>{/if}
        {:else if step === 'sign'}
          {#if r.browser}<Button full sign="out" busy={busy === 'browser'} onclick={browser}>{t.browser(at)}</Button><Button busy={busy === 'code'} onclick={withCode}>{t.withCode}</Button>
          {:else}<Button full busy={busy === 'code'} onclick={withCode}>{t.getCode}</Button>{/if}
          {#if one.registers && r.may && !r.carried}<Button quiet onclick={() => { knows(); steps = false; changes = true; }}>{t.change}</Button>{/if}
        {/if}
        {#if form || changes}<Button quiet onclick={() => { if (changes && !form) changes = false; else back(); }}>{w.parts.cancel}</Button>{/if}
      </div>
    </section>
  {/if}
{/if}

{#if first}<AskFirst title={first.title} text={first.text} yes={first.yes} danger onyes={() => { const it = first; first = null; it.does(); }} onno={() => { first = null; }} />{/if}

<style>
  .top { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--s3); margin-top: var(--s3); }
  h3, h4 { margin: 0; font-size: 1rem; }
  .form { margin-top: var(--s3); padding: var(--s4); border-radius: var(--round); background: var(--tint); }
  .form > :global(* + *), .form .does { margin-top: var(--s3); }
  p { overflow-wrap: anywhere; }
  b { display: block; margin-bottom: var(--s2); }
  .soft { color: var(--soft); font-size: var(--small); }
  .which .soft { margin-top: var(--s2); }
  .does { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); }
  .does:empty { display: none; }
  .said { margin-block: var(--s2) var(--s3); font-weight: var(--w-strong); }
  .said a { color: inherit; text-underline-offset: 3px; }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  ol { display: grid; gap: var(--s2); margin: 0; padding-inline-start: var(--s5); }
  ol + p { margin-top: var(--s3); }
  code { overflow-wrap: anywhere; user-select: all; font-family: var(--code); }
  li code { display: block; margin-top: var(--s2); padding: var(--s2) var(--s3); border: 1px solid var(--edge); border-radius: var(--round-s); font-size: var(--small); }
  .code { display: grid; gap: var(--s1); padding: var(--s4); border: var(--size-stroke) solid var(--ink); border-radius: var(--round-s); text-align: center; }
  .code span { color: var(--soft); font-size: var(--small); }
  .code code { font-size: 1.75rem; font-weight: var(--w-strong); letter-spacing: .12em; }
</style>
