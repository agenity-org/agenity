<!--
  Accounts: all accounts of this person, one line each, by what they are for (docs/adr/0095 for the page that it looks like). A line says what it is, how full
  it is and who works on it, and what is wrong with it, only then. It opens the account beside the page: what it is used for, a new sign-in, and its end.
  What is no account of the person stands on the page Connectors.

    id    the account that is open; or 'add' for another one, 'add.<kind>' for one of that kind and 'add.<kind>.<service>' for one of that service
-->
<script>
  import { tick, untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Page from '../../parts/Page.svelte';
  import Side from '../../parts/Side.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { backFrom, goesAway, kindsToAdd, KEYS, rowsOf, SUBS } from '../../lib/accounts.js';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { AT, cameBack } from '../../lib/connectors.js';
  import { go, to } from '../../lib/here.svelte.js';
  import { keep, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { ask, setupChanged } from '../../lib/setup.js';
  import { size } from '../../lib/size.svelte.js';
  import { cameBack as fromDocuments } from '../../lib/sources.js';
  import { w } from '../../words/index.js';
  import Full from '../connectors/Full.svelte';
  import Sign from '../connectors/Sign.svelte';
  import Account from './Account.svelte';
  import AddAccount from './AddAccount.svelte';
  let { id = '' } = $props();
  const t = w.accounts;
  let all = $state.raw(known(AT)?.value ?? null), subs = $state.raw(known(SUBS)?.value ?? null), keys = $state.raw(known(KEYS)?.value ?? null), trouble = $state(''), said = $state.raw(null);

  const rows = $derived(all && subs && keys ? rowsOf(all, subs, Array.isArray(keys) ? keys : keys.creds ?? []) : null);
  const groups = $derived((all?.kinds ?? []).map((kind) => ({ kind, rows: rows?.filter((r) => r.kinds[0] === kind) ?? [] })).filter((g) => g.rows.length));
  const open = $derived(isPast() || !all ? [] : kindsToAdd(all)), notYet = $derived(open.filter((kind) => !rows?.some((r) => r.kinds.includes(kind))));
  const one = $derived(rows?.find((r) => r.id === id)), adds = $derived(open.length > 0 && /^add(\.|$)/.test(id));

  // From a service at which somebody has signed in the browser comes back to what was open here, or to the account that is new.
  const was = backFrom();
  let back = $state.raw(was && { there: cameBack(), documents: fromDocuments() }), first = $state(!!was);
  let turn = 0;
  async function read() {
    const mine = ++turn, asked = Date.now();
    const gets = async (at, before) => { try { const got = await ask(at); keep(at, got, asked); return got; } catch (why) { if (!before) throw why; return before; } };
    try {
      // The list of services is the page. What the other two do not say now is not said.
      const [a, s, k] = await Promise.all([gets(AT), gets(SUBS, subs ?? {}), gets(KEYS, keys ?? [])]);
      if (mine !== turn) return;
      [all, subs, keys, trouble] = [a, s, k, ''];
      if (first) untrack(arrives);
    } catch (why) { if (mine === turn) { trouble = why.message; first = false; } }
  }
  function arrives() {
    first = false;
    const isNew = rows.find((r) => !was.had.includes(r.id));
    if (!isNew) { if (back?.there === 'yes' && one) tells({ text: w.there.came.yes(one.c?.name ?? one.name) }); return; }
    go(to('me', 'accounts', isNew.id), { replace: true });
    setupChanged();
    tells({ text: w.connectors.connected(isNew.name) });
    back = null;
  }
  $effect(() => { untrack(read); });
  $effect(() => onBack(read));
  // How full one is changes while agents work.
  $effect(() => { const every = setInterval(() => ask(SUBS).then((got) => { subs = got; }).catch(() => {}), 30000); return () => clearInterval(every); });

  const beside = $derived(first ? '' : adds || one ? id : '');
  $effect(() => { void id; untrack(() => { said = null; }); });
  $effect(() => { const part = beside; untrack(() => goesAway(part, (rows ?? []).map((r) => r.id))); return () => goesAway(''); });

  const shut = () => { back = null; go(to('me', 'accounts')); };
  /** What was done, for who does not see it: after the page has gone where it leads. { text, link } */
  async function tells(what) {
    if (id && !adds && !one) shut(); // it is away
    await tick();
    said = what;
  }
  const again = async () => { await read(); setupChanged(); };
  /** One is there that was not: it opens. With none the sheet closes. */
  async function connected(words) {
    const had = rows.map((r) => r.id);
    await again();
    const isNew = rows.find((r) => !had.includes(r.id));
    if (!isNew && !words) return;
    go(to('me', 'accounts', isNew?.id ?? ''), { replace: true });
    tells({ text: words || w.connectors.connected(isNew.name) });
  }

  const [, kind = '', service = ''] = $derived(adds ? id.match(/^add(?:\.([^.]*)(?:\.(.*))?)?$/) ?? [] : []);
  const added = $derived(all?.connectors.find((c) => c.id === service));
  const inside = $derived(['git', 'documents'].includes(one?.a?.kept)); // what the sheet shows of it has its name already
  const title = $derived(!beside ? '' : one ? (inside ? one.c.name : one.name) : service ? added?.name ?? t.ownAddress : kind ? t.which : t.add);
  const kicker = $derived(one ? one.kinds.map(t.kind).join(', ') : kind ? `${t.add}: ${t.kind(kind)}` : '');
</script>

{#snippet actions()}{#if open.length}<Button sun sign="plus" href={to('me', 'accounts', 'add')}>{t.add}</Button>{/if}{/snippet}

<Page title={t.title} says={size.tight ? '' : t.notForSignIn} {actions} data-testid="me-accounts">
  {#if isPast()}<p class="soft">{w.connectors.now}</p>{/if}
  {#if rows}
    <div class="kinds" data-testid="accounts">
      {#each groups as g (g.kind)}
        <section aria-labelledby="accounts-{g.kind}" data-kind={g.kind}>
          <h2 id="accounts-{g.kind}">{t.kind(g.kind)}</h2>
          <ul role="list">
            {#each g.rows as r (r.id)}
              <li class:open={beside === r.id} class:plain={!r.wrong && !r.full} data-account={r.id}>
                {#if r.c}<Sign c={r.c} size={22} />{:else}<Sign c={{ name: r.service || r.name }} size={22} />{/if}
                <p class="who"><b title={r.name}>{r.name}</b><span>{[r.service, r.kinds.length > 1 && t.also(r.kinds.slice(1).map(t.kind))].filter(Boolean).join(', ')}</span></p>
                <p class="full">{#if r.wrong}<b class="wrong">{t.wrong[r.wrong]}</b>{:else if r.full}<Full name={r.name} used={r.full.used} of={t.of[r.full.of]} />{#if r.full.fresh}<span class="fresh">{t.fresh(t.when(r.full.fresh))}</span>{/if}{/if}</p>
                <p class="works" title={r.works.map((name) => calledOf(name, true)).join(', ') || undefined}>{r.n ? w.connectors.atWork(r.n) : ''}</p>
                <Button quiet href={to('me', 'accounts', r.id)} label={t.changeOf(r.name)} aria-current={beside === r.id ? 'true' : undefined}>{t.change}</Button>
              </li>
            {/each}
          </ul>
        </section>
      {/each}
      {#if !groups.length}<p class="not-yet">{t.none}</p>{/if}
      {#if notYet.length}<p class="not-yet" data-testid="not-yet"><b>{t.notYet}</b> {#each notYet as kind (kind)}<Button quiet href={to('me', 'accounts', `add.${kind}`)}>{t.kind(kind)}</Button>{/each}</p>{/if}
      {#if !all.may_account}<p class="not-yet">{w.connectors.nobodyKeeps}</p>{/if}
    </div>
  {:else if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else}<Waiting what={t.the} rows={6} />{/if}
  <div class={said?.link ? 'told' : 'heard'} role="status">{said?.text ?? ''}{#if said?.link}{' '}<a href={said.link} target="_blank" rel="noopener noreferrer">{said.open}</a>{/if}</div>

  <Side open={!!beside} {title} {kicker} onclose={shut}>
    {#if one}{#key one.id}<Account row={one} {all} {subs} came={back} onread={again} onsaid={tells} />{/key}
    {:else if beside}<AddAccount {all} {kind} {service} kinds={open} {rows} came={back} onread={read} onconnected={connected} />{/if}
  </Side>
</Page>

<style>
  .kinds { --row: max(38px, var(--size-hand)); container: accounts / inline-size; }
  section { display: grid; grid-template-columns: 6rem minmax(0, 1fr); box-shadow: inset 0 -1px 0 var(--line); }
  h2 { display: flex; align-items: center; height: var(--row); padding-inline-start: var(--s2); font-size: 1rem; font-weight: var(--w-strong); }
  ul { margin: 0; padding: 0; list-style: none; }
  li { position: relative; display: grid; grid-template-columns: 22px minmax(6rem, 1fr) minmax(0, 11.5rem) 22.5rem 4.5rem auto; align-items: center; column-gap: var(--s3); min-height: var(--row); padding-inline: var(--s2); box-shadow: inset 0 -1px 0 var(--line); }
  li:last-child { box-shadow: none; }
  p { min-width: 0; white-space: nowrap; }
  .who { display: contents; }
  .who > * { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .who b { font-weight: var(--w-text); }
  .who span, .works, .fresh { color: var(--soft); font-size: var(--small); }
  .full { display: flex; align-items: center; gap: var(--s3); }
  .wrong { color: var(--red); font-weight: var(--w-strong); overflow: hidden; text-overflow: ellipsis; }
  /* The whole line opens it. */
  li > :global(a) { margin-block: -3px; }
  li > :global(a)::after { content: ''; position: absolute; inset: 0; }
  li > :global(a:focus-visible) { outline: none; }
  li > :global(a:focus-visible)::after { outline: var(--size-ring) solid var(--ink); outline-offset: -3px; }
  @media (hover: hover) { li:hover { background: var(--tint); } }
  li.open { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  .not-yet { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s4); min-height: 44px; padding-inline: var(--s2); color: var(--soft); white-space: normal; }
  .not-yet b { font-weight: var(--w-strong); }
  .not-yet > :global(a) { margin-block: 0; }
  .soft { color: var(--soft); font-size: var(--small); white-space: normal; }
  .told { padding: var(--s3) var(--s2); font-weight: var(--w-strong); }
  .told a { color: inherit; text-underline-offset: 3px; }
  /* One is open beside it: when it is fresh again, and who works on it, stand there. */
  @container accounts (max-width: 939px) {
    li { grid-template-columns: 22px minmax(0, 1fr) 11.5rem auto; }
    .who { display: flex; align-items: baseline; gap: var(--s2); }
    .who b { flex: 0 0 auto; max-width: 100%; }
    .who span { flex: 0 1 auto; }
    .fresh, .works { display: none; }
  }
  /* Two rows each where one has no room, as on a phone, and the kind stands above. */
  @container accounts (max-width: 559px) {
    section { grid-template-columns: minmax(0, 1fr); }
    h2 { height: auto; padding: var(--s3) 0 0; color: var(--soft); font-size: var(--small); }
    li { grid-template-columns: 22px minmax(0, 1fr) auto; padding: var(--s1) 0; }
    li.open { padding-inline-start: var(--s2); }
    li > :global(.sign) { grid-row: 1 / span 2; }
    li > :global(a) { grid-column: 3; grid-row: 1 / span 2; }
    .who { grid-column: 2; grid-row: 1; }
    .full { grid-column: 2; grid-row: 2; }
    .plain .who { grid-row: 1 / span 2; }
    .plain .full { display: none; }
    .not-yet { padding-inline: 0; }
  }
</style>
