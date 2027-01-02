<!--
  Account: one account of this person beside the page My accounts: what is wrong with it and what helps, how full it is, what it is used for and who works
  on it, a new sign-in, and its end. What its service gives besides stands with the service, on the page Connectors.

    row      it, as lib/accounts.js makes it
    all      the connectors
    subs     the answer about the subscriptions
    came     { there, documents }: how a sign-in was from which the browser comes back, null for none
    onread   reads all of it again
    onsaid   ({ text, link, open }) what was done; the account can be away then
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { isOwn, removes, saysYes, SUBS } from '../../lib/accounts.js';
  import { goesTo, signsThere } from '../../lib/connectors.js';
  import { to } from '../../lib/here.svelte.js';
  import { calledBy, several } from '../../lib/people.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { FIRST, SIGN_INS } from '../../lib/signIn.js';
  import { size } from '../../lib/size.svelte.js';
  import { w } from '../../words/index.js';
  import AccountForm from '../connectors/AccountForm.svelte';
  import Sign from '../connectors/Sign.svelte';
  import SignInDocuments from '../connectors/SignInDocuments.svelte';
  import SignInThere from '../connectors/SignInThere.svelte';
  import ClaudeAccountConnect from '../setup/ClaudeAccountConnect.svelte';
  import Entry from '../setup/Entry.svelte';
  import SetupGit from '../setup/SetupGit.svelte';
  import UseOf from './UseOf.svelte';
  let { row, all, subs, came = null, onread = async () => {}, onsaid = () => {} } = $props();
  const t = w.accounts, k = w.connectors, m = w.setup.models, id = $props.id();
  const { c, a, sub, key } = $derived(row), asked = $derived(row.ask);
  const many = $derived((subs.accounts ?? []).filter((s) => !subs.owners?.[s.id]).length > 1);
  const gits = $derived(c?.gives.filter((g) => g.kind === 'code').map((g) => g.form) ?? []), others = $derived(all.connectors.flatMap((one) => one.accounts.filter((o) => o.kept === 'git' && o.id !== row.id).map((o) => o.id)));
  // With what one signs in again: the window of its own program, the service itself, or what it asks for.
  const program = $derived(sub ? (sub.sign_in || !sub.maker ? sub.maker || FIRST : '') : SIGN_INS[a?.ask] ? a.ask : '');
  const again = $derived(program || (asked && ['ended', 'wants'].includes(row.wrong))), fault = $derived(['ended', 'barred', 'wants'].includes(row.wrong));
  let form = $state(''), busy = $state(false), no = $state(''), token = $state(false);

  async function does(it) {
    busy = true; no = '';
    try { await it(); } catch (why) { no = why.message; await onread(); }
    busy = false;
  }
  const goesOn = () => does(async () => { await saysYes(c, a); await onread(); onsaid({ text: k.goesThere(row.name) }); });
  async function signedIn() { form = ''; await onread(); onsaid({ text: k.connected(row.name) }); }
  async function remove() { const { name } = row; await removes(row); await onread(); onsaid({ text: k.removed(name) }); }
  const byItself = (on) => does(async () => { await ask(SUBS, 'PATCH', { hand_over: on }); await onread(); });
  async function sets(call) { try { await call(); } finally { await onread(); } }
  const why = $derived(sub?.barred && !sub.ended ? m.barred(sub.id === 'host') : a?.wants?.length ? w.there.wants(a.wants) : a?.rests ? k.restsMine(c.name, goesTo(a.rests)) : row.wrong === 'down' ? c.trouble : row.wrong === 'key' ? m.keyEnded : t.wrong[row.wrong]);
  const about = $derived([sub?.email !== row.name && sub?.email, sub?.id === 'host' && m.ofHost, a?.at && w.there.at(a.at), a?.for_all && w.there.inUse[c.gives.some((g) => g.kind === 'tools' && g.ask === a.ask) ? 'tools' : 'all'](true), key?.created_at && t.since(key.created_at)].filter(Boolean).join(', '));
</script>

{#snippet signsAgain(full)}<Button {full} quiet={!full} aria-label={k.signInAgainTo(row.name)} onclick={() => { form = 'again'; }}>{k.signInAgain}</Button>{/snippet}

{#if a?.kept === 'git'}
  <p class="heard" id="{id}-git">{c.name}</p>
  <SetupGit only={{ kinds: gits, others }} within={{ use: '', rows: null, label: `${id}-git`, oncancel: () => { token = false; } }} bind:adding={token} onchange={async (words) => { await onread(); if (words) onsaid({ text: words }); }} />
{:else if a?.kept === 'documents'}<SignInDocuments {c} only={row.id} came={came?.documents ?? ''} keeps={all.may_account} {onread} onleft={async (what) => { await onread(); onsaid(what); }} />
{:else}
  <div class="head">{#if c}<Sign {c} size={36} />{/if}<p>{row.service || c?.name || row.name}</p></div>
  {#if came?.there && came.there !== 'yes'}<p class="bad" role="alert" data-testid="came-back">{w.there.came[came.there] ?? w.there.came.failed}</p>{/if}
  {#if row.wrong}
    <div class="fault">
      <p class="bad" data-testid="account-wrong">{why}</p>
      {#if fault && again && !form}{@render signsAgain(true)}
      {:else if row.wrong === 'rests'}<Button full {busy} aria-label={k.goThereOf(row.name, goesTo(a.rests))} onclick={goesOn}>{k.goThere}</Button>
      {:else if row.wrong === 'key' && c}<Button full href={to('me', 'accounts', `add.${row.kinds[0]}.${c.id}`)}>{t.newKey}</Button>{/if}
    </div>
  {/if}
  {#if form && program}<ClaudeAccountConnect kind={program} account={row.id} oncomplete={signedIn} oncancel={() => { form = ''; }} />
  {:else if form && asked}
    {#if signsThere(c, asked)}<SignInThere {c} ask={asked.id} oncancel={() => { form = ''; }} />
    {:else}<AccountForm {c} ask={asked} account={row.id} may={all.may_change} {onread} onconnected={signedIn} oncancel={() => { form = ''; }} />{/if}
  {/if}
  {#if sub}
    <UseOf {sub} name={row.name} {many} onset={sets} />
    {#if many && subs.rules !== false}<label class="tick"><input type="checkbox" checked={subs.hand_over !== false} disabled={busy} onchange={(e) => byItself(e.currentTarget.checked)} /> {m.byItself(several())}</label>
    {:else if many}<p class="soft">{m.chosen(subs.hand_over !== false, calledBy(''))}</p>{/if}
    {#if several()}<p class="soft">{m.ownOnly}</p>{/if}
  {:else if row.n}<div class="line"><h3>{t.works}</h3><span>{k.atWork(row.n)}</span></div>{/if}
  <ul class="sign-in">
    {#if program && !fault}<li class="line"><h3>{t.signIn}</h3>{@render signsAgain(false)}</li>{/if}
    <Entry name={program || a?.kept === 'there' || (asked && asked.with !== 'fields') ? t.account : t.key} called={row.name} {about} remove={sub?.id === 'host' ? null : remove} />
  </ul>
  {#if no}<p class="bad" role="alert">{no}</p>{/if}
{/if}
{#if c}<p class="to"><Button quiet href={to('connectors', c.id)}>{t.service(c.name)}</Button></p>{:else if key && isOwn(key)}<p class="to"><Button quiet href={to('connectors', 'job', 'models')}>{t.service(k.jobs.models[0])}</Button></p>{:else if key}<p class="to"><Button quiet href={to('connectors', 'job', 'tools')}>{t.service(k.keys)}</Button></p>{/if}
{#if size.tight}<p class="soft">{t.notForSignIn}</p>{/if}

<style>
  .head { display: flex; align-items: center; gap: var(--s3); margin-bottom: var(--s2); }
  .head p { min-width: 0; }
  .soft { margin-block: var(--s2); color: var(--soft); font-size: var(--small); }
  .fault { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2) var(--s3); margin-bottom: var(--s3); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  .line { display: flex; align-items: center; justify-content: space-between; min-height: 38px; }
  h3 { margin: 0; font-size: 1rem; }
  .tick { display: flex; align-items: flex-start; gap: var(--s3); margin-block: var(--s4) var(--s2); font-size: var(--small); cursor: pointer; }
  .tick input { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  ul { margin: var(--s3) 0 0; padding: 0; border-top: 1px solid var(--line); list-style: none; }
  .to { margin-top: var(--s2); }
</style>
