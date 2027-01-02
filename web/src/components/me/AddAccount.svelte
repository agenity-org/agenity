<!--
  AddAccount: one more account of this person, in the sheet beside the page My accounts: first the kind, then the service, then the sign-in. Only kinds and
  services stand here for which a person can have an account.

    all          the connectors
    kinds        the kinds that there are to choose from
    kind, service   what is chosen, '' while nothing is; the service 'own' is a server of the person's own with models
    rows         the accounts that there are
    came         { there, documents }: how a sign-in was from which the browser comes back, null for none
    onread       reads all of it again
    onconnected  (words) one is there; without words one may be
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Icon from '../Icon.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { waysOf } from '../../lib/accounts.js';
  import { SIGNS, signsThere } from '../../lib/connectors.js';
  import { to } from '../../lib/here.svelte.js';
  import { SIGN_INS } from '../../lib/signIn.js';
  import { size } from '../../lib/size.svelte.js';
  import { w } from '../../words/index.js';
  import AccountForm from '../connectors/AccountForm.svelte';
  import AddConnector from '../connectors/AddConnector.svelte';
  import SignInDocuments from '../connectors/SignInDocuments.svelte';
  import SignInThere from '../connectors/SignInThere.svelte';
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import OwnModels from '../setup/OwnModels.svelte';
  import SetupGit from '../setup/SetupGit.svelte';
  let { all, kinds, kind = '', service = '', rows = [], came = null, onread = async () => {}, onconnected = () => {} } = $props();
  const t = w.accounts, k = w.connectors, id = $props.id();
  const c = $derived(all.connectors.find((one) => one.id === service)), ways = $derived(c ? waysOf(c, kind, all.may_change) : []);
  const gits = $derived(c?.gives.filter((g) => g.kind === 'code').map((g) => g.form) ?? []), others = $derived(all.connectors.flatMap((one) => one.accounts.filter((o) => o.kept === 'git').map((o) => o.id)));
  let chosen = $state.raw(null), key = $state(false), opens = $state(true);
  // Another service begins anew, and whoever comes back from one where they signed in finds the way to it again.
  $effect(() => { void service; void kind; untrack(() => { key = false; opens = true; chosen = came?.there && c ? ways.find((a) => a.id && signsThere(c, a)) ?? null : null; }); });
  const way = $derived(ways.length === 1 ? ways[0] : ways.includes(chosen) ? chosen : ways.find((a) => a.id && a.id === chosen?.id) ?? null);
  const back = $derived(ways.length > 1 ? () => { chosen = null; key = false; } : null), at = (one) => to('me', 'accounts', ['add', kind, one].filter(Boolean).join('.'));
</script>

{#if !kind}
  <Rows label={t.add}>
    {#each kinds as one (one)}<Row title={t.kind(one)} more={k.jobs[one]?.[1] ?? ''} href={to('me', 'accounts', `add.${one}`)}>{#snippet lead()}<Icon name={SIGNS[one]} size={22} />{/snippet}{#snippet tail()}{@const n = rows.filter((r) => r.kinds.includes(one)).length}{#if n}<span class="soft">{k.accounts(n)}</span>{/if}{/snippet}</Row>{/each}
  </Rows>
{:else if !service}
  <AddConnector {all} {kind} only={(one) => waysOf(one, kind, all.may_change).length > 0} {at} of={(one) => rows.filter((r) => r.c?.id === one.id && r.kinds.includes(kind)).length} backTo={to('me', 'accounts', 'add')} address={at('own')} own={false} />
{:else}
  <div class="back"><Button quiet sign="back" href={at('')}>{t.kind(kind)}</Button></div>
  {#if came?.there && came.there !== 'yes'}<p class="bad" role="alert" data-testid="came-back">{w.there.came[came.there] ?? w.there.came.failed}</p>{/if}
  {#if service === 'own' && kind === 'models'}<div class="setup"><OwnModels {onconnected} /></div>
  {:else if way === 'git'}
    <h3 id="{id}-git" class="heard">{c.name}</h3>
    <SetupGit only={{ kinds: gits, others }} within={{ use: '', rows: null, label: `${id}-git`, oncancel: null }} bind:adding={() => true, () => {}} onchange={onconnected} />
  {:else if way === 'documents'}<SignInDocuments {c} only="" came={came?.documents ?? ''} keeps={all.may_account} onread={async () => { await onread(); await onconnected(); }} />
  {:else if way}
    {#if signsThere(c, way) && !key}<SignInThere {c} ask={way.id} onkey={way.with === 'fields' ? () => { key = true; } : null} oncancel={back} />
    {:else if way.with === 'program' && ways.length > 1 && opens}<ClaudeAccountConnect kind={way.id} oncomplete={() => onconnected(k.connected(SIGN_INS[way.id].maker))} oncancel={back} />
    {:else}{#key way.id}<AccountForm {c} ask={way} may={all.may_change} {onread} {onconnected} oncancel={back} />{/key}{/if}
  {:else if ways.length}
    <div class="choose" role="group" aria-label={k.which}>{#each ways as one (one.id)}<Button sign="plus" onclick={() => { chosen = one; }}>{one.name}</Button>{/each}</div>
  {:else}<p>{k.adding.none}</p>{/if}
{/if}
{#if size.tight}<p class="soft">{t.notForSignIn}</p>{/if}

<style>
  .back { margin-block: calc(-1 * var(--s2)) var(--s2); }
  .choose { display: grid; justify-items: start; gap: var(--s2); }
  .soft { color: var(--soft); font-size: var(--small); }
  p.soft { margin-top: var(--s4); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
