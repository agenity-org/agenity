<!--
  Elsewhere: the folders that the person has chosen for this project from where their documents lie (docs/adr/0050, 0086): each account is a row with one
  thing to press, it opens what else one can do there, and its folders stand under it. A place of documents is connected under Connectors, and its account stands there (docs/adr/0097).
  That somebody else has connected something is said nowhere.

    team      the project
    onnews    something has come or gone, so an answer can be another one now
-->
<script>
  import { tick, untrack } from 'svelte';
  import Choose from './Choose.svelte';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { forgetKept, known } from '../../lib/kept.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { when } from '../../lib/library.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { clock, connection, isGiven, lies, out, place, rests, shut, stops } from '../../lib/sources.js';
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

  let sheet = $state(null); // { of } to choose in this connection
  let said = $state(null); // { text, good }: what has just happened
  let leaving = $state(''); // the ID of what the person is about to take away
  let busy = $state(''), wrong = $state(null); // what is being done, and { id, why } of what was not
  let says = $state();
  let wide = $state(''); // the row that says all of it, and what else one can do there
  const shows = (id) => { leaving = ''; wide = wide === id ? '' : id; };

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
  const disconnect = (c) => does(c.id, lies(c), () => ask(at(c), 'DELETE'), ({ documents: n, key }) => without(isGiven(c) || key ? { text: t.goneGiven(n, say(n)), good: true } : { text: w.documents.goneKept(n, say(n), lies(c)), good: false }));
  const look = (c) => does(`${c.id} look`, lies(c), () => ask(at(c, 'read'), 'POST'), load);
  const answer = (c, p, gone) => does(`${p.id} ${gone}`, lies(c), () => ask(at(c, 'places', p.id, 'answer'), 'POST', { gone }), load);

  // The connected services that this person has not taken yet. They open with an account of this person, and with no other.
  const services = $derived((is?.services ?? []).filter((s) => !is.connections.some((c) => c.service === s.id)));
  const connects = (s) => does(`service ${s.id}`, s.name, () => ask('/sources/services', 'POST', { service: s.id }), async ({ id }) => {
    await load();
    const c = is.connections.find((c) => c.id === id);
    if (c) sheet = { of: c };
  });
  const connectorOf = (c) => to('connectors', isGiven(c) ? (is.services?.find((s) => s.id === c.service)?.connector ?? '') : is.signs.some((s) => s.kind === c.kind) ? c.kind : '');
  // A sign-in is ended where it was begun, under Connectors. What no connector stands for any more ends here.
  const endsHere = (c) => isGiven(c) || (c.state === 'off' && !is.signs.some((s) => s.kind === c.kind));

  const count = (c) => folders(c).reduce((n, p) => n + p.files, 0);
  const words = $derived({ clock, say, when: (at) => when(at, now, lang) });
</script>

{#snippet asked(id, sentence, go, name)}
  <div class="sure" role="group" aria-label={name}>
    <p>{sentence}</p>
    <div class="acts"><Button danger busy={busy === id} onclick={go} label={name}>{id === leaving && is.connections.some((c) => c.id === id) ? t.disconnect : t.leave}</Button><Button onclick={() => (leaving = '')}>{t.keep}</Button></div>
  </div>
{/snippet}
{#snippet folder(c, p)}
  {#snippet leaves()}<Button quiet onclick={() => { leaving = p.id; wrong = null; }} label={t.leaveIt(p.title)}>{t.leave}</Button>{/snippet}
  {@const holds = [p.project?.replace(/^https?:\/\//, ''), place(p, words)].filter(Boolean).join(' · ')}
  <!-- The row leads to where it lies. -->
  <Row title={p.title} more={holds} href={p.url || undefined} {...p.url ? { target: '_blank', rel: 'noopener noreferrer', 'aria-label': `${t.openIt(p.title, lies(c))}. ${holds}` } : {}} tail={leaving === p.id ? undefined : leaves}>
    {#if p.state}
      <div class="question">
        <p>{stops(c, p, words)}</p>
        {#if p.state === 'gone' || p.state === 'many'}<div class="acts"><Button busy={busy === `${p.id} true`} onclick={() => answer(c, p, true)}>{p.state === 'gone' ? t.isGone : t.areGone}</Button><Button busy={busy === `${p.id} false`} onclick={() => answer(c, p, false)}>{t.again}</Button></div>{/if}
      </div>
    {/if}
    {#if leaving === p.id}{@render asked(p.id, t.leaves(p.files, say(p.files), lies(c)), () => leave(c, p), t.leaveIt(p.title))}{/if}
    {@render failed(p.id)}
  </Row>
{/snippet}
{#snippet failed(id)}{#if wrong && (wrong.id === id || wrong.id.startsWith(`${id} `))}<p class="bad" role="alert">{t.notDone}. {wrong.why}</p>{/if}{/snippet}

<section class="elsewhere" data-testid="library-elsewhere">
  <header>
    <h2>{t.title}</h2>
    <p>{t.who}</p>
    {#if is && !is.rests}<Button sign="plus" quiet href={to('connectors', 'job', 'documents')}>{t.connect}</Button>{/if}
  </header>
  {#if !is && trouble}<Trouble title={t.failed} why={trouble} onagain={load} />
  {:else if !is}<Waiting what={t.what} />
  {:else}
    <div role="status" tabindex="-1" bind:this={says}>
      {#if said}<p class="said" class:bad={!said.good}>{said.text}</p>{/if}
    </div>
    {#if is.rests}<Rows label={t.restsNow}><Row title={t.restsNow} more={t.restsWhy} clip={wide !== 'rests'} onclick={() => shows('rests')} aria-expanded={wide === 'rests'} /></Rows>{/if}
    {#each is.connections as c (c.id)}
      {@const adds = !out(c) && !rests(c) && c.state !== 'off' && !shut(c)}{@const inside = !out(c) && !shut(c) || endsHere(c) || !!c.beside?.length}{@const shown = inside && (wide === c.id || leaving === c.id || !!c.beside?.some((p) => p.state || p.id === leaving))}
      <article aria-label={c.account} data-testid="connection">
        {#snippet helps()}
          {#if out(c)}<Button full href={connectorOf(c)} label={t.signInOf(c.account)}>{t.signIn}</Button>
          {:else if shut(c)}<Button href={connectorOf(c)} label={c.state === 'account' ? t.accountFor(c.account) : undefined}>{c.state === 'account' ? t.giveAccount : t.toConnectors}</Button>
          {:else}<Button full={!c.places.length} onclick={() => (sheet = { of: c })} label={t.addOf(c.account)}>{t.add}</Button>{/if}
        {/snippet}
        <Rows label={c.account}>
          <Row title={c.account} more={connection(c, words)} clip={!shown && !out(c) && !shut(c) && !rests(c)} onclick={inside ? () => shows(c.id) : undefined} aria-expanded={inside ? shown : undefined} tail={rests(c) ? undefined : helps}>
            {#if shown}
              {#if leaving === c.id}{@render asked(c.id, (isGiven(c) ? t : w.documents).disconnects(count(c), say(count(c)), !!c.beside?.length, lies(c)), () => disconnect(c), t.disconnectIt(c.account))}
              {:else}
                <div class="acts">
                  {#if adds && (c.places.length || c.beside)}<Button busy={busy === `${c.id} look` || c.reads} onclick={() => look(c)} label={t.lookAt(c.account)}>{t.look}</Button>{/if}
                  {#if endsHere(c)}<Button onclick={() => { leaving = c.id; wrong = null; }} label={t.disconnectIt(c.account)}>{t.disconnect}</Button>
                  {:else if !out(c) && !shut(c)}<Button quiet href={connectorOf(c)} label={t.accountOf(c.account)}>{t.account}</Button>{/if}
                </div>
              {/if}
              {#if c.beside?.length}
                <h3>{t.beside}</h3>
                <Rows label={t.besideOf(c.account)}>{#each c.beside as p (p.id)}{@render folder(c, p)}{/each}</Rows>
              {/if}
            {/if}
            {@render failed(c.id)}
          </Row>
        </Rows>
        {#if c.places.length}<div class="folders" data-testid="folders"><Rows label={t.foldersOf(c.account)}>{#each c.places as p (p.id)}{@render folder(c, p)}{/each}</Rows></div>{/if}
      </article>
    {:else}
      {#if !services.length || is.rests}<p class="none">{t.none}</p>{/if}
    {/each}
    {#if services.length && !is.rests}
      <Rows label={t.noneYet}>
        {#each services as s (s.id)}
          {#snippet takes()}
            {#if s.account}<Button busy={busy === `service ${s.id}`} onclick={() => connects(s)} label={t.connectTo(s.name)}>{t.connectIt}</Button>
            {:else}<Button href={to('connectors', s.connector)} label={t.accountFor(s.name)}>{t.giveAccount}</Button>{/if}
          {/snippet}
          <Row title={s.name} more={t.noneYet} tail={takes}>{@render failed(`service ${s.id}`)}</Row>
        {/each}
      </Rows>
    {/if}
  {/if}
</section>

{#if sheet?.of}<Choose {team} of={sheet.of} onclose={() => (sheet = null)} onchosen={(title) => { sheet = null; said = { text: t.taken(title), good: true }; load(); }} />{/if}

<style>
  .elsewhere { margin-top: var(--s5); scroll-margin-top: var(--s3); }
  header { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s4); min-height: var(--size-tap); }
  header p { flex: 1 1 16rem; color: var(--soft); font-size: var(--small); }
  @media (max-width: 719px) { header { justify-content: space-between; } header p { flex-basis: 100%; order: 1; padding-bottom: var(--s2); } }
  [role='status']:focus { outline: 0; }
  h3 { margin-top: var(--s2); font-size: var(--small); }
  article, article + :global(ul) { border-top: 1px solid var(--line); }
  .folders { margin-inline-start: var(--s5); border-top: 1px solid var(--line); }
  .none { color: var(--soft); font-size: var(--small); }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); }
  .question, .sure { margin-bottom: var(--s2); padding: var(--s3); background: var(--sun-wash); }
  .question .acts, .sure .acts { margin-top: var(--s3); gap: var(--s2); }
  .said { padding-bottom: var(--s2); font-weight: var(--w-strong); overflow-wrap: anywhere; }
  .bad { margin-top: var(--s2); color: var(--red); }
</style>
