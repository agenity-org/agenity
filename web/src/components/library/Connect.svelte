<!--
  Connect: a person signs in at Microsoft (docs/adr/0050), in their own browser or with a code that they enter there. Before the first
  one somebody says here as whom this Agenity comes to Microsoft. No password and no secret is ever written here.

    is         what the daemon says of the sources
    again      the connection that needs a new sign-in, null for a new one
    onknown    (answer) the application was entered
    onended    (how) the sign-in with a code has ended
    onclose
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Switch from '../../parts/Switch.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { ask } from '../../lib/setup.js';
  import { clock, ENTRA } from '../../lib/sources.js';
  import { w } from '../../words/index.js';

  let { is, again = null, onknown = () => {}, onended = () => {}, onclose = () => {} } = $props();
  const t = w.sources, id = $props.id();
  const r = $derived(is.registration);

  let changes = $state(false); // the application is entered again
  let code = $state(null); // the sign-in with a code
  const step = $derived(changes || !r.client ? (r.may ? 'register' : 'nobody') : code ? 'code' : 'sign');

  // svelte-ignore state_referenced_locally (it is made for one connection)
  let which = $state(again?.sites ? 'sites' : 'own');
  let busy = $state(''), wrong = $state(null); // { why, field }
  async function does(name, what) {
    busy = name; wrong = null;
    try { await what(); } catch (e) { wrong = { why: t.ended[e.answer?.state] || e.message, field: e.answer?.field }; }
    busy = '';
  }
  const want = () => ({ sites: which === 'sites', again: again?.id || '' });
  const browser = () => does('browser', async () => {
    const { address } = await ask('/sources/sign-in', 'POST', { ...want(), from: location.search });
    location.assign(address);
    await new Promise(() => {}); // the page goes
  });
  const withCode = () => does('code', async () => { code = await ask('/sources/code', 'POST', want()); });
  $effect(() => {
    if (!code || code.how) return;
    const { id } = code;
    const clock = setInterval(async () => {
      const now = await ask(`/sources/code?id=${encodeURIComponent(id)}`, 'GET', undefined, { waits: false }).catch((e) => (e.status === 404 ? { ...code, how: 'late' } : null));
      if (!now?.how || code?.id !== id) return;
      if (now.how === 'connected') onended(now.how); else code = now;
    }, 2000);
    return () => clearInterval(clock);
  });

  // svelte-ignore state_referenced_locally
  let client = $state(r.client), tenant = $state(r.tenant || ''), reach = $state(r.all ? 'all' : 'some'), steps = $state(!r.client);
  function register(e) {
    e.preventDefault();
    does('register', async () => { onknown(await ask('/sources/registration', 'PUT', { client, tenant, all: reach === 'all' })); changes = false; });
  }
  const title = $derived(step === 'register' || step === 'nobody' ? t.registerTitle : step === 'code' ? t.codeTitle : again ? t.againTitle(again.account) : t.signTitle);
</script>

{#snippet buttons()}
  {#if step === 'register'}<Button full type="submit" form="{id}-form" busy={busy === 'register'}>{t.save}</Button>
  {:else if step === 'code'}
    {#if code.how}<Button full onclick={() => { code = null; }}>{t.begin}</Button>
    {:else}<Button full href={code.at} target="_blank" rel="noopener noreferrer">{t.toCode}</Button>{/if}
  {:else if step === 'sign'}
    {#if r.browser}<Button full busy={busy === 'browser'} onclick={browser}>{t.browser}</Button><Button busy={busy === 'code'} onclick={withCode}>{t.withCode}</Button>
    {:else}<Button full busy={busy === 'code'} onclick={withCode}>{t.getCode}</Button>{/if}
  {/if}
{/snippet}

<Sheet {title} fixed={step === 'register'} actions={step === 'nobody' ? undefined : buttons} {onclose} data-testid="source-connect">
  {#if step === 'nobody'}<p>{t.notMay}</p>
  {:else if step === 'register'}
    <p>{t.register}</p>
    <Fold title={t.steps} says={t.stepsSay} level={3} open={steps} onopen={(on) => (steps = on)}>
      <ol class="steps">
        {#each t.step(r.back, reach === 'all') as s, i (i)}<li>{s.does}{#if s.code}<code>{s.code}</code>{/if}</li>{/each}
      </ol>
      <p><Button quiet href={ENTRA} target="_blank" rel="noopener noreferrer">{t.entra}</Button></p>
    </Fold>
    <form id="{id}-form" onsubmit={register}>
      <div class="reach"><b>{t.reach}</b><Switch label={t.reach} bind:value={reach} options={[{ id: 'some', label: t.reachSome }, { id: 'all', label: t.reachAll }]} /><p class="soft">{t.reachWhy[reach]}</p></div>
      <Field label={t.client} trouble={wrong?.field === 'client' ? wrong.why : ''} code><input bind:value={client} required autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="60" /></Field>
      <Field label={t.tenant} why={t.tenantWhy} trouble={wrong?.field === 'tenant' ? wrong.why : ''} code><input bind:value={tenant} autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="120" /></Field>
    </form>
    {#if wrong && !wrong.field}<Trouble title={t.notSaved} why={wrong.why} />{/if}
  {:else if step === 'code'}
    {#if code.how}<p class="bad" role="alert">{t.ended[code.how] || t.ended.silent}</p>{#if code.how === 'admin'}<p>{t.application}: <code>{r.client}</code></p>{/if}
    {:else}
      <p class="code"><span>{t.code}</span><code data-testid="source-code">{code.code}</code></p>
      <p>{t.codeEnds(clock(code.ends))}</p>
      <p class="soft">{t.codeOnly}</p>
      <p class="soft" role="status">{t.waits}</p>
    {/if}
  {:else}
    <p>{t.how}</p>
    <div class="which"><b>{t.which}</b><Switch label={t.which} bind:value={which} options={[{ id: 'own', label: t.own }, { id: 'sites', label: t.sites }]} />{#if which === 'sites'}<p class="soft">{r.all ? t.sitesAll : t.sitesSome}</p>{/if}</div>
    {#if !is.contained}<p>{t.alone}</p>{/if}
    {#if !r.browser}<p>{t.onlyCode}</p>{/if}
    {#if wrong}<p class="bad" role="alert">{wrong.why}</p>{/if}
    {#if r.may && !r.carried}<p><Button quiet onclick={() => { changes = true; steps = false; }}>{t.change}</Button></p>{/if}
  {/if}
</Sheet>

<style>
  p + p, .which, form, .which + p, form + :global(*) { margin-top: var(--s3); }
  b { display: block; margin-bottom: var(--s2); }
  .soft { color: var(--soft); font-size: var(--small); }
  .which .soft, .reach .soft { margin-top: var(--s2); }
  .reach { margin-bottom: var(--s4); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  .steps { display: grid; gap: var(--s2); padding-inline-start: var(--s5); }
  code { overflow-wrap: anywhere; user-select: all; }
  .steps code { display: block; margin-top: var(--s2); padding: var(--s2) var(--s3); border: 1px solid var(--edge); font-size: var(--small); }
  .steps + p { margin-top: var(--s3); }
  .code { display: grid; gap: var(--s1); padding: var(--s4); border: var(--size-stroke) solid var(--ink); text-align: center; }
  .code span { color: var(--soft); font-size: var(--small); }
  .code code { font-size: 1.75rem; font-weight: var(--w-strong); letter-spacing: .12em; }
</style>
