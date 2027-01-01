<!--
  Elsewhere: what the person has connected for this project from where their documents lie: each account, its folders, how they are, and
  what one can do. Beside the one service that Agenity brings itself (docs/adr/0050) there is each that a connector brings (docs/adr/0086).
  That somebody else has connected something is said nowhere.

    team      the project
    onnews    something has come or gone, so an answer can be another one now
-->
<script>
  import { tick, untrack } from 'svelte';
  import Choose from './Choose.svelte';
  import Connect from './Connect.svelte';
  import Button from '../../parts/Button.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { forgetKept, known } from '../../lib/kept.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { when } from '../../lib/library.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { cameBack, clock, isGiven, lies, PERMISSIONS } from '../../lib/sources.js';
  import { lang, say, w } from '../../words/index.js';

  let { team, onnews = () => {} } = $props();
  const t = w.sources;

  let is = $state(null), trouble = $state(''), now = $state(Date.now());
  const folders = (c) => [...c.places, ...(c.beside ?? [])]; // also those of other projects
  const path = $derived(`/sources?team=${encodeURIComponent(team)}`);
  const stands = (is) => JSON.stringify(is.connections.map((c) => [c.id, c.state, folders(c).map((p) => [p.id, p.files, p.unread, p.state])]));
  async function load() {
    const of = path;
    try {
      const answer = await ask(of);
      if (of !== path) return;
      const other = is && stands(is) !== stands(answer);
      is = answer; trouble = ''; now = Date.now();
      if (other) onnews();
    } catch (e) { if (of === path) trouble = e.message; }
  }
  $effect(() => { path; is = known(path)?.value ?? null; trouble = ''; untrack(load); });
  $effect(() => onBack(load));
  const early = $derived(!!is?.connections.some((c) => c.places.length && (c.reads || c.places.some((p) => p.new) && !c.state)));
  $effect(() => { const again = setInterval(() => { if (!document.hidden) load(); }, early ? 2000 : 60_000); return () => clearInterval(again); });
  $effect(() => { const back = () => { if (!document.hidden) load(); }; document.addEventListener('visibilitychange', back); return () => document.removeEventListener('visibilitychange', back); });

  let sheet = $state(null); // { again } to sign in, or { of } to choose in this connection
  let said = $state(null); // { text, good, link, id }: what has just happened
  let leaving = $state(''); // the ID of what the person is about to take away
  let busy = $state(''), wrong = $state(null); // what is being done, and { id, why } of what was not
  let head = $state(), says = $state();

  // From the sign-in at Microsoft: how it was stands in the address, once.
  const how = cameBack();
  if (how) $effect(() => { if (is) untrack(() => ended(how)); });
  let shown = false;
  async function ended(how, again = false) {
    if (shown && !again) return;
    shown = true;
    sheet = null;
    said = { text: t.ended[how] || t.ended.silent, good: how === 'connected', id: how === 'admin' ? is.registration.client : '' };
    if (again) await load();
    await tick();
    head?.scrollIntoView({ block: 'start' });
    head?.focus({ preventScroll: true });
    const last = is.connections.at(-1);
    if (how === 'connected' && last && !last.places.length && !last.beside && !last.state) sheet = { of: last };
  }

  // at is the name of the service that it is about.
  async function does(id, at, what, then = () => {}) {
    busy = id; wrong = null; said = null;
    try { const answer = await what(); leaving = ''; await then(answer); }
    catch (e) { wrong = { id, why: t.why[e.answer?.state]?.(at) || e.message }; }
    busy = '';
  }
  const at = (c, ...rest) => ['/sources', c.id, ...rest].map((p, i) => (i ? encodeURIComponent(p) : p)).join('/');
  // What was read is gone, also out of the memory of this page.
  async function without(text) { forgetKept(); said = text; await load(); onnews(); await tick(); says?.focus(); }
  const leave = (c, p) => does(p.id, lies(c), () => ask(at(c, 'places', p.id), 'DELETE'), ({ documents: n }) => without({ text: t.left(p.title, n, say(n)), good: true }));
  const disconnect = (c) => does(c.id, lies(c), () => ask(at(c), 'DELETE'), ({ documents: n, key }) => without(isGiven(c) ? { text: t.goneGiven(n, say(n)), good: true } : { text: (key ? t.gone : t.goneKept)(n, say(n)), good: key, link: true }));
  const look = (c) => does(`${c.id} look`, lies(c), () => ask(at(c, 'read'), 'POST'), load);
  const answer = (c, p, gone) => does(`${p.id} ${gone}`, lies(c), () => ask(at(c, 'places', p.id, 'answer'), 'POST', { gone }), load);

  // The connected services that this person has not taken yet. They open with an account of this person, and with no other.
  const services = $derived((is?.services ?? []).filter((s) => !is.connections.some((c) => c.service === s.id)));
  const connects = (s) => does(`service ${s.id}`, s.name, () => ask('/sources/services', 'POST', { service: s.id }), async ({ id }) => {
    await load();
    const c = is.connections.find((c) => c.id === id);
    if (c) sheet = { of: c };
  });
  const connectorOf = (c) => to('connectors', is.services?.find((s) => s.id === c.service)?.connector ?? '');

  const rests = (c) => c.state === 'resting'; // no sign-in helps
  const shut = (c) => ['off', 'account'].includes(c.state); // it is put right where the connector stands
  const out = (c) => ['signed_out', 'admin', 'refused', 'registration'].includes(c.state); // only a sign-in helps
  const count = (c) => folders(c).reduce((n, p) => n + p.files, 0);
  const connection = (c) => (isGiven(c) && rests(c) ? t.restsGiven : c.state ? (t.state[c.state] || t.state.silent)(clock(c.until), lies(c)) : !c.places.length && !c.beside ? t.fresh : c.reads ? t.reads : c.read ? t.fine(when(c.read, now, lang)) : '');
  const place = (p) => (p.new && !p.state ? t.first(p.files, say(p.files), say(p.files - p.unread)) : t.holds(p.files, say(p.files), p.unread, say(p.unread)));
  const stops = (c, p) => (p.state === 'many' ? t.place.many(say(p.goes), say(p.of)) : p.state === 'gone' ? t.place.gone(lies(c)) : t.place[p.state]);
</script>

{#snippet asked(id, sentence, go, name)}
  <div class="sure" role="group" aria-label={name}>
    <p>{sentence}</p>
    <div class="acts"><Button danger busy={busy === id} onclick={go} label={name}>{id === leaving && is.connections.some((c) => c.id === id) ? t.disconnect : t.leave}</Button><Button onclick={() => (leaving = '')}>{t.keep}</Button></div>
  </div>
{/snippet}
{#snippet folder(c, p)}
  <li>
    <div class="folder"><b>{p.title}</b>{#if p.project}<span>{p.project.replace(/^https?:\/\//, '')}</span>{/if}<span>{place(p)}</span></div>
    {#if leaving !== p.id}<div class="acts">{#if p.url}<Button quiet href={p.url} target="_blank" rel="noopener noreferrer" label={t.openIt(p.title)}>{t.openThere}</Button>{/if}<Button quiet onclick={() => { leaving = p.id; wrong = null; }} label={t.leaveIt(p.title)}>{t.leave}</Button></div>{/if}
    {#if p.state}
      <div class="question">
        <p class="needs">{stops(c, p)}</p>
        {#if p.state === 'gone' || p.state === 'many'}<div class="acts"><Button busy={busy === `${p.id} true`} onclick={() => answer(c, p, true)}>{p.state === 'gone' ? t.isGone : t.areGone}</Button><Button busy={busy === `${p.id} false`} onclick={() => answer(c, p, false)}>{t.again}</Button></div>{/if}
      </div>
    {/if}
    {#if leaving === p.id}{@render asked(p.id, t.leaves(p.files, say(p.files), lies(c)), () => leave(c, p), t.leaveIt(p.title))}{/if}
    {@render failed(p.id)}
  </li>
{/snippet}
{#snippet failed(id)}{#if wrong && (wrong.id === id || wrong.id.startsWith(`${id} `))}<p class="bad" role="alert">{t.notDone}. {wrong.why}</p>{/if}{/snippet}

<section class="elsewhere" data-testid="library-elsewhere">
  <h2 tabindex="-1" bind:this={head}>{t.title}</h2>
  <p class="soft">{t.lede}</p>
  {#if !is && trouble}<Trouble title={t.failed} why={trouble} onagain={load} />
  {:else if !is}<Waiting what={t.what} />
  {:else}
    <div role="status" tabindex="-1" bind:this={says}>
      {#if said}<p class="said" class:bad={!said.good}>{said.text}{#if said.link}{' '}<a href={PERMISSIONS} target="_blank" rel="noopener noreferrer">{t.permissions}</a>{/if}</p>{#if said.id}<p class="said">{t.application}: <code>{said.id}</code></p>{/if}{/if}
    </div>
    {#each is.connections as c (c.id)}
      <article aria-label={c.account} data-testid="connection">
        <h3>{c.account}</h3>
        <p class="how" class:needs={out(c) || rests(c) || shut(c)}>{connection(c)}</p>
        {#if out(c)}<div class="acts"><Button full onclick={() => (sheet = { again: c })} label={t.signInOf(c.account)}>{t.signIn}</Button></div>{/if}
        {#if shut(c)}<div class="acts"><Button href={connectorOf(c)}>{c.state === 'account' ? t.accountFor(c.account) : t.toConnectors}</Button></div>{/if}
        {#if c.places.length}
          <ul>
            {#each c.places as p (p.id)}{@render folder(c, p)}{/each}
          </ul>
        {/if}
        {#if c.beside?.length}
          <h4>{t.beside}</h4>
          <ul aria-label={t.besideOf(c.account)}>
            {#each c.beside as p (p.id)}{@render folder(c, p)}{/each}
          </ul>
        {/if}
        {#if leaving === c.id}{@render asked(c.id, (isGiven(c) ? t.disconnectsGiven : t.disconnects)(count(c), say(count(c)), !!c.beside?.length, lies(c)), () => disconnect(c), t.disconnectIt(c.account))}
        {:else}
          <div class="acts">
            {#if !out(c) && !rests(c) && c.state !== 'off'}
              <Button full={!c.places.length} onclick={() => (sheet = { of: c })} label={t.addOf(c.account)}>{t.add}</Button>
              {#if c.places.length || c.beside}<Button busy={busy === `${c.id} look` || c.reads} onclick={() => look(c)} label={t.lookAt(c.account)}>{t.look}</Button>{/if}
            {/if}
            <Button onclick={() => { leaving = c.id; wrong = null; }} label={t.disconnectIt(c.account)}>{t.disconnect}</Button>
          </div>
        {/if}
        {@render failed(c.id)}
      </article>
    {:else}
      <p class="none">{t.none}</p>
    {/each}
    {#if is.rests}<p class="soft connects">{t.rests}</p>
    {:else}
      <div class="acts connects">
        <Button sign="plus" onclick={() => { said = null; sheet = { again: null }; }}>{is.connections.every(isGiven) ? t.connect : t.another}</Button>
        {#each services as s (s.id)}
          {#if s.account}<Button sign="plus" busy={busy === `service ${s.id}`} onclick={() => connects(s)}>{t.connectTo(s.name)}</Button>
          {:else}<Button sign="plus" href={to('connectors', s.connector)}>{t.accountFor(s.name)}</Button>{/if}
        {/each}
      </div>
      {#each services as s (s.id)}{@render failed(`service ${s.id}`)}{/each}
    {/if}
    <p class="soft">{t.whose} {t.says}</p>
  {/if}
</section>

{#if sheet?.of}<Choose {team} of={sheet.of} onclose={() => (sheet = null)} onchosen={(title) => { sheet = null; said = { text: t.taken(title), good: true }; load(); }} />
{:else if sheet}<Connect {is} again={sheet.again} onknown={(answer) => (is = { ...is, registration: answer.registration })} onclose={() => (sheet = null)} onended={(how) => ended(how, true)} />{/if}

<style>
  .elsewhere { margin-top: var(--s5); scroll-margin-top: var(--s3); }
  h2 { scroll-margin-top: var(--s4); }
  h2:focus, [role='status']:focus { outline: 0; }
  h3 { font-size: 1rem; overflow-wrap: anywhere; }
  h4 { margin-top: var(--s4); font-size: var(--small); }
  article { margin-top: var(--s4); padding: var(--s4); border: 1px solid var(--edge); }
  .soft, .how, .none { color: var(--soft); font-size: var(--small); }
  .how { margin-top: var(--s1); }
  .none { margin-top: var(--s4); }
  h2 + .soft { margin-top: var(--s1); }
  article > .soft { margin-top: var(--s3); }
  .needs { color: var(--ink); font-size: inherit; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); margin-top: var(--s3); }
  .connects { margin: var(--s4) 0; }
  ul { margin-top: var(--s3); list-style: none; }
  li { padding: var(--s3) 0; border-top: 1px solid var(--line); }
  li:last-child { border-bottom: 1px solid var(--line); }
  li .acts { gap: var(--s2) var(--s4); margin-top: var(--s1); }
  .folder { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
  .folder span { color: var(--soft); font-size: var(--small); }
  .question, .sure { margin-top: var(--s3); padding: var(--s3); background: var(--sun-wash); }
  .question .acts, .sure .acts { margin-top: var(--s3); gap: var(--s2); }
  .said { margin-top: var(--s3); font-weight: var(--w-strong); overflow-wrap: anywhere; }
  .said a { color: inherit; text-underline-offset: 3px; }
  .bad { margin-top: var(--s2); color: var(--red); }
</style>
