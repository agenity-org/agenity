<!--
  SignIn: how people sign in here with what a connector gives (docs/adr/0084). The first person of this Agenity signs in through it once, in a second
  tab, reads here what came with that, and then says that it counts. Whom that puts out is named before.

    c        the connector
    gift     its sign-in, one of c.gives
    onread   the page reads the connectors again
    onsaid   (words) what was done
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import AskFirst from '../ws/AskFirst.svelte';
  import { hostOf } from '../../lib/connectors.js';
  import { onBackHere } from '../../lib/service.js';
  import { ask as call, setupChanged } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import CopyField from './CopyField.svelte';
  import SignInSends from './SignInSends.svelte';
  let { c, gift, onread = () => {}, onsaid = () => {} } = $props();
  const t = w.signin, a = w.connectors.account, id = $props.id();
  const ask = $derived(c.asks?.find((one) => one.id === gift.ask)), fields = $derived(ask?.fields ?? []), used = $derived(!!gift.in_use);
  let about = $state.raw(null), no = $state(''), busy = $state(''), first = $state.raw(null);
  let typed = $state({}), missing = $state(''), there = $state(''), anybody = $state(null), unsaid = $state(false);
  let chosen = $state(''); // what the person wants to see: 'is', how it is, or 'form'. '' is what comes next by itself
  const trial = $derived(about?.trial?.connector === c.id ? about.trial : null), came = $derived(trial?.done && !trial.no ? trial : null);
  const shows = $derived(chosen || (used && !trial ? 'is' : came ? 'came' : 'form'));
  // Who may come in is never chosen in advance. Only what the person has said of this very service before is still said.
  const open = $derived(anybody ?? (shows === 'is' || came?.same ? about?.anybody : undefined));

  async function read() {
    try {
      const got = await call('/sign-in/about');
      if (got.trial?.done && !about?.trial?.done) no = ''; // what came of it is newer
      about = got;
      for (const f of fields) typed[f.id] ??= (!f.secret && (used ? got.values : c.values)?.[f.id]) || ''; // what the person is typing stays
    } catch (why) { no = why.message; }
  }
  $effect(() => { void c.id; untrack(read); });
  $effect(() => onBackHere(read)); // the other tab is through
  async function does(what, it) {
    busy = what; no = '';
    try { await it(); } catch (why) { if (why.status === 409) { await onread(); await read(); } no = why.message; } // it may be another one than the page shows
    busy = '';
  }

  function tries(e) {
    e.preventDefault();
    const stays = (f) => used && f.secret, empty = fields.find((f) => !f.optional && !stays(f) && !typed[f.id]?.trim());
    missing = empty?.id ?? '';
    if (empty || busy) return;
    const tab = window.open('', '_blank'); // in the press itself: later the browser would not open one
    does('try', async () => {
      try {
        there = (await call('/sign-in/try', 'POST', { connector: c.id, stands: c.stands, values: Object.fromEntries(fields.map((f) => [f.id, typed[f.id] ?? ''])) })).address;
        if (tab) { tab.opener = null; tab.location.replace(there); }
      } catch (why) { tab?.close(); throw why; }
      chosen = '';
      await read();
    });
  }
  async function done(words) { first = null; chosen = there = ''; typed = {}; anybody = null; await onread(); await read(); setupChanged(); onsaid(words); }
  const uses = () => does('use', async () => { const name = came.service; await call('/sign-in/use', 'POST', { trial: came.id, anybody: open }); await done(t.used(name)); });
  const out = $derived(about?.out ?? []), goOut = $derived(out.length ? t.outNow(out) : t.outNone), back = $derived(t.wayWhy(about?.token_at));
  // Only where somebody loses their way in there is something to ask.
  const wants = () => {
    unsaid = open === undefined;
    if (unsaid) return;
    if (!about.service || came.same || !out.length) { uses(); return; }
    first = { title: t.uses(came.service), text: [t.instead(about.service), goOut, back].join(' '), yes: t.usesYes, does: uses };
  };
  const opens = (is) => does('open', async () => {
    anybody = is;
    try { await call('/sign-in', 'PUT', { anybody: is, stands: about.stands }); await read(); onsaid(t.saved); } finally { anybody = null; }
  });
  // stands is how it was when the question came up: what has changed since is not what the yes is for.
  const ends = () => { const { service, stands } = about; first = { title: t.takes(service), text: [goOut, back].join(' '), yes: t.takeAway, does: () => does('end', async () => { await call('/sign-in', 'DELETE', { stands }); await done(t.takenAway(service)); }) }; };
  const yes = () => { const it = first; first = null; it.does(); };

  const clock = (at) => new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
</script>

{#snippet who(onchange)}
  <dt id="{id}-who">{t.who}</dt>
  <dd><div role="radiogroup" aria-labelledby="{id}-who" aria-describedby={unsaid ? `${id}-unsaid` : undefined}>
    {#each [true, false] as all (all)}
      <label><input type="radio" name="{id}-may" checked={open === all} disabled={!!busy} aria-describedby="{id}-{all}" onchange={() => { unsaid = false; onchange(all); }} /><span>{all ? t.anybody : t.known}<small id="{id}-{all}">{all && gift.world ? t.worldWhy : t.whoWhy[all]}{all && about.beside ? ` ${t.beside}` : ''}</small></span></label>
    {/each}
  </div>
  {#if unsaid}<p class="bad" role="alert" id="{id}-unsaid">{t.whoFirst}</p>{/if}</dd>
{/snippet}
{#snippet cancels(to)}<Button quiet onclick={() => { chosen = to; }}>{w.parts.cancel}</Button>{/snippet}
{#snippet way()}<dt>{t.way}</dt><dd>{back}</dd>{/snippet}

<section class="signs" data-testid="signs-in" aria-label={w.connectors.kinds['sign-in'][0]}>
  {#if !about}{#if !no}<Waiting what={t.the} rows={3} />{/if}
  {:else if about.gate}<p>{t.gate(about.gate)}</p>
  {:else if about.why_not}<p>{about.why_not}</p>
  {:else if !about.may_change}<p>{used ? t.isUsed(about.service) : t.onlyFirst}</p>
  {:else if shows === 'is' && used}
    <p><b>{t.isUsed(about.service)}</b></p>
    <dl>
      <dt>{t.where}</dt><dd>{hostOf(about.issuer)}</dd>
      <dt>{t.renewal}</dt><dd>{about.renews ? t.renews(about.asked, about.phone) : t.ends(about.phone)}</dd>
      {@render who(opens)}
      {#if about.come?.push}<SignInSends {about} {busy} {does} onread={read} {onsaid} />{:else}<dt>{t.comes}</dt><dd>{t.atFirst}</dd>{/if}
      {@render way()}
    </dl>
    <div class="does"><Button onclick={() => { chosen = 'form'; }}>{t.change}</Button><Button danger busy={busy === 'end'} onclick={ends}>{t.takeAway}</Button></div>
  {:else if shows === 'came' && came}
    <h3>{t.came}</h3>
    <dl data-testid="signs-in-came">
      <dt>{t.name}</dt><dd>{came.name || t.nameless}</dd>
      <dt>{t.mail}</dt><dd>{came.mail || t.nameless}{#if came.mail}<small>{came.mail_checked ? t.checked : t.unchecked}</small>{/if}</dd>
      <dt>{t.groups}</dt><dd>{came.groups?.join(', ') || t.noGroups}</dd>
      <dt>{t.renewal}</dt><dd>{came.renews ? t.renews(about.asked, about.phone) : t.until(clock(came.until), about.phone)}</dd>
      {@render who((is) => { anybody = is; })}
      <dt>{t.comes}</dt><dd>{came.same && about.come?.sends ? t.sends.goesOn : t.atFirst}</dd>
      {@render way()}
    </dl>
    {#if about.service && !used}<p class="soft">{t.instead(about.service)}</p>{/if}
    <div class="does"><Button full busy={busy === 'use' || busy === 'try'} onclick={wants}>{t.use}</Button><Button onclick={() => { chosen = 'form'; }}>{t.change}</Button>{#if used}{@render cancels('is')}{/if}</div>
  {:else}
    <h3>{w.connectors.kinds['sign-in'][0]}</h3>
    <form onsubmit={tries} novalidate>
      <CopyField label={t.register} value={about.back} why={t.registerWhy} />
      {#each fields as f (f.id)}
        <Field label={f.optional ? a.optional(f.name) : f.name} why={used && f.secret ? t.secretStays : f.hint} trouble={missing === f.id ? a.missing(f.name) : ''} code>
          <input type={f.secret ? 'password' : 'text'} bind:value={typed[f.id]} autocomplete="off" autocapitalize="off" spellcheck="false" aria-required={!f.optional} />
        </Field>
      {/each}
      {#if trial?.no}<p class="bad" role="alert">{t.failed(trial.no)}</p>{/if}
      <p class="soft" role={there ? 'status' : undefined}>{there && !trial?.done ? t.waits : t.tryWhy}</p>
      <div class="does">
        <Button full type="submit" busy={busy === 'try'}>{there || trial ? t.tryAgain : t.try}</Button>
        {#if there && !trial?.done}<Button sign="out" href={there} target="_blank" rel="noopener">{t.goes}</Button>{/if}
        {#if ask?.get_key}<Button sign="out" href={ask.get_key} target="_blank" rel="noopener">{t.registerAt(hostOf(ask.get_key))}</Button>{/if}
        {#if came || used}{@render cancels(came ? '' : 'is')}{/if}
      </div>
    </form>
  {/if}
  {#if no}<p class="bad" role="alert">{no}</p>{/if}
</section>

{#if first}<AskFirst title={first.title} text={first.text} yes={first.yes} danger onyes={yes} onno={() => { first = null; }} />{/if}

<style>
  .signs { margin-block: var(--s5) var(--s4); }
  h3 { margin-block-end: var(--s2); font-size: 1rem; }

  form { padding: var(--s4); border-radius: var(--round); background: var(--tint); }
  form > :global(.field) { margin-top: var(--s4); }
  form > p { margin-top: var(--s2); }
  .does { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); margin-top: var(--s4); }
  dl { display: grid; gap: var(--s1); margin: var(--s3) 0 0; }
  dt { margin-top: var(--s2); color: var(--soft); font-size: var(--small); }
  dd { margin: 0; overflow-wrap: anywhere; }
  label { display: flex; align-items: flex-start; gap: var(--s3); min-height: var(--size-tap); padding: var(--s2) 0; box-sizing: border-box; cursor: pointer; }
  input[type='radio'] { flex: 0 0 auto; width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--ink); }
  small { display: block; margin-top: var(--s1); color: var(--soft); font-size: var(--small); }
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
</style>
