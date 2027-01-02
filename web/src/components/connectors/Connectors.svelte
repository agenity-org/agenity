<!--
  Connectors (docs/adr/0077): the services that this Agenity works with, by kind, each with its accounts inside. One press opens one of them beside the
  page, and there its accounts are connected, its services tried and switched. Which ones there are says the daemon: no name of any stands here.

    tab   the connector that is open, 'add' for what can be added, 'own' for one that a person brings, 'embedded' for the built-in Git server
    id    with add the kind, with own what an agent has handed in
-->
<script>
  import { tick, untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Face from '../../parts/Face.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Icon from '../Icon.svelte';
  import Page from '../../parts/Page.svelte';
  import Side from '../../parts/Side.svelte';
  import Tile from '../../parts/Tile.svelte';
  import Tiles from '../../parts/Tiles.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { AT, SIGNS, accountsFor, cameBack, isConnected, isOff, needsNone } from '../../lib/connectors.js';
  import { offers } from '../../lib/filter.svelte.js';
  import { EMBEDDED } from '../../lib/git.js';
  import { go, here, to } from '../../lib/here.svelte.js';
  import { keep, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import Keys from '../settings/Keys.svelte';
  import SetupGit from '../setup/SetupGit.svelte';
  import AddConnector from './AddConnector.svelte';
  import Connector from './Connector.svelte';
  import Full from './Full.svelte';
  import Own from './Own.svelte';
  import Sign from './Sign.svelte';
  let { tab = '', id = '' } = $props();
  const t = w.connectors, MOST = 3; // accounts on a tile
  let all = $state.raw(known(AT)?.value ?? null), trouble = $state(''), said = $state(''), tools = $state.raw([]), builtIn = $state(null), keys = $state(false);
  // From a service at which somebody has signed in the browser comes back to the connector from which it went.
  let back = $state(cameBack());
  const backTo = untrack(() => tab);
  $effect(() => { if (tab !== backTo) back = ''; });
  let turn = 0;
  async function read() {
    const mine = ++turn, asked = Date.now();
    try { const got = await ask(AT); if (mine === turn) { all = got; keep(AT, got, asked); trouble = ''; } } catch (why) { if (mine === turn) trouble = why.message; }
  }
  $effect(() => { untrack(read); });
  $effect(() => onBack(read));
  $effect(() => { void tab; untrack(() => { said = ''; }); });
  $effect(() => { ask('/setup').then((s) => { tools = s.tools ?? []; builtIn = s.git?.accounts?.find((a) => a.id === EMBEDDED) ?? null; }, () => {}); }); // without it only these are missing

  /** What was done, for who does not see it: after the page has gone where it leads. */
  const tells = async (words) => { await tick(); said = words; };
  const shut = () => go(to('connectors')), change = $derived(!!all?.may_change && !isPast());
  const one = $derived(tab && !['add', 'own', EMBEDDED].includes(tab) ? all?.connectors.find((c) => c.id === tab) : null);
  // Whoever comes back from a Git server and not to where they were: what it has said stands with the accounts there.
  $effect(() => {
    if (tab || !all || !new URL(location.href).searchParams.has('git')) return;
    const codes = all.connectors.filter((c) => c.gives.some((g) => g.kind === 'code')), c = codes.find((c) => c.accounts.length) ?? codes[0];
    if (c) go(to('connectors', c.id), { replace: true });
  });

  /** What is there without a connector: a part of Agenity, or something that the installation brings. */
  function besides(kind) {
    const its = all.included.filter((i) => i.kind === kind), names = its.map((i) => i.name).join(', ');
    if (kind === 'documents') return [{ title: t.included.documents, more: t.filesWhy, href: to('library', 'sources') }];
    if (kind === 'tools') return tools.length ? [{ title: t.included.tools, more: tools.join(', ') }] : [];
    if (kind === 'code' && builtIn) return [{ title: builtIn.name, more: t.noAccount, href: to('connectors', EMBEDDED), state: builtIn.trouble ? t.state.wrong : '' }];
    return its.length ? [{ title: t.included[kind], more: names, href: { models: to('me', 'subscriptions'), voice: to('me', 'voice'), place: to('places') }[kind] }] : [];
  }
  const kinds = $derived((all?.kinds ?? []).map((kind) => ({
    id: kind, name: t.kinds[kind]?.[0] ?? kind, says: t.kinds[kind]?.[1] ?? '',
    there: all.connectors.filter((c) => isConnected(c, kind)), besides: besides(kind),
  })));
  const shown = $derived(kinds.filter((k) => !here.asks.service || k.id === here.asks.service));
  offers(() => [{ id: 'service', label: t.kind, every: t.everyKind, options: kinds.map((k) => ({ id: k.id, label: k.name, count: k.there.length + k.besides.length })) }]);

  const under = (c, kind) => { const signs = c.gives.find((g) => g.kind === kind && g.signs); if (signs) return signs.in_use ? w.signin.inUse : t.state.not; const n = accountsFor(c, kind).length; return n ? t.accounts(n) : c.ready ? t.fromStart : needsNone(c) ? t.noAccount : t.state.not; };
  const ofConnectors = $derived(all?.connectors.flatMap((c) => c.accounts.map((a) => a.id)) ?? []);
  const side = $derived(!all ? '' : tab === 'add' ? (id ? t.adding.of(t.kinds[id]?.[0] ?? id) : t.adding.title) : tab === 'own' ? t.own.title : tab === EMBEDDED ? builtIn?.name : one?.name);
</script>

{#snippet actions()}{#if change || all?.may_account}<Button sun sign="plus" href={to('connectors', 'add')}>{t.add}</Button>{/if}{/snippet}

<Page title={t.title} {actions} data-testid="connectors">
  {#if isPast()}<p class="soft">{t.now}</p>{/if}
  {#if back && !backTo}<p class="bad" role="alert">{w.there.came.again}</p>{/if}
  {#if all}
    {#each all.problems ?? [] as problem (problem)}<p class="bad" role="alert">{problem}</p>{/each}
    {#each all.proposed ?? [] as p (p.sum)}
      <div class="waits"><p><b>{p.name}</b> <span>{t.own.proposedBy(p.by)}</span></p><Button full href={to('connectors', 'own', p.sum)}>{t.own.look}</Button></div>
    {/each}
    {#each shown as k (k.id)}
      <section aria-labelledby="connectors-{k.id}" data-testid="kind-{k.id}">
        <header>
          <Icon name={SIGNS[k.id] ?? 'plug'} size={20} /><h2 id="connectors-{k.id}">{k.name}</h2><p>{k.says}</p>
          <Button quiet sign="plus" aria-label={t.addOf(k.name)} href={to('connectors', 'add', k.id)}>{t.addShort}</Button>
        </header>
        {#if k.there.length || k.besides.length}
          <Tiles>
            {#each k.there as c (c.id)}
              {@const its = accountsFor(c, k.id)}
              <Tile title={c.name} more={under(c, k.id)} href={to('connectors', c.id)} aria-current={tab === c.id ? 'true' : undefined} state={c.trouble ? t.state.wrong : isOff(c, k.id) ? t.off : ''} tone={c.trouble ? 'bad' : 'warn'}>
                {#snippet mark()}<Sign {c} />{/snippet}
                {#if its.length}
                  <span class="accounts">
                    {#each its.slice(0, MOST) as a (a.id)}<span class="account"><span class="name">{a.name || c.name}</span>{#if a.ended || a.rests}<span class="ended">{a.ended ? t.ended : t.rests}</span>{:else if a.used !== undefined}<Full name={a.name} used={a.used} />{:else if a.works}<span class="soft">{t.atWork(a.works)}</span>{/if}{#if a.owner}<span title={a.owner}><Face name={a.owner} person size={22} /></span>{/if}</span>{/each}
                    {#if its.length > MOST}<span class="soft">{t.more(its.length - MOST)}</span>{/if}
                  </span>
                {/if}
              </Tile>
            {/each}
            {#each k.besides as b (b.title)}<Tile title={b.title} more={b.more} href={b.href} state={b.state} tone="bad">{#snippet mark()}<Icon name={SIGNS[k.id] ?? 'plug'} size={22} />{/snippet}</Tile>{/each}
          </Tiles>
        {/if}
        {#if k.id === 'tools'}<div class="keys"><Fold title={t.keys} says={t.keysWhy} level={3} open={keys} onopen={(is) => { keys = is; }}><Keys besides={ofConnectors} /></Fold></div>{/if}
      </section>
    {/each}
  {:else if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else}<Waiting what={t.the} rows={8} />{/if}
  <div class="heard" role="status">{said}</div>

  <Side open={!!side} title={side} kicker={one ? t.one : ''} onclose={shut}>
    {#if tab === 'add'}<AddConnector {all} kind={id} />
    {:else if tab === 'own'}{#key id}<Own proposal={id} asking={all?.asks} onread={read} onadded={(which, words) => { go(to('connectors', which), { replace: true }); tells(words); }} onrefused={(words) => { shut(); tells(words); }} />{/key}
    {:else if tab === EMBEDDED}<SetupGit only={{ kinds: [EMBEDDED], others: [] }} />
    {:else if one}{#key one.id}<Connector c={one} others={all.connectors.filter((c) => c.id !== one.id).flatMap((c) => c.accounts.filter((a) => a.kept === 'git').map((a) => a.id))} may={change} keeps={all.may_account && !isPast()} came={back} onread={read} onsaid={tells} ongone={async (words) => { await read(); shut(); tells(words); }} />{/key}{/if}
  </Side>
</Page>

<style>
  section { margin-block-end: var(--s5); }
  header { display: flex; align-items: center; gap: var(--s2); min-height: var(--size-tap); margin-block-end: var(--s1); }
  header > :global(svg) { flex: none; color: var(--sea); }
  header h2 { flex: none; font-size: 1.125rem; }
  header p { flex: 1; min-width: 0; color: var(--soft); font-size: var(--small); }
  .accounts { display: grid; border-top: 1px solid var(--line); }
  .account { display: flex; align-items: center; gap: var(--s2); min-height: 34px; padding-top: var(--s2); font-size: var(--small); }
  .name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .soft { color: var(--soft); font-size: var(--small); }
  .ended { color: var(--red); font-weight: var(--w-strong); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); overflow-wrap: anywhere; }
  .keys { max-width: 44rem; margin-top: var(--s2); }
  .waits { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2) var(--s4); margin-bottom: var(--s4); padding: var(--s3) var(--s4); border-radius: var(--round); background: var(--tint); }
  .waits span { color: var(--soft); }
</style>
