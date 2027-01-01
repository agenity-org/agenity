<!--
  Source: a text of the project, open at the place that was asked for. The place stands on a pale ground and is in sight.

    team, id     its address, with the place in it
    repo         the repository that the numbers of tickets in it lead to
    onclose
    ongo         (id) open another one
    onbelongs    (id) show how it belongs to the rest
    onmessage    (chat, id) go to the message in which an agent has shown it
-->
<script>
  import Scans from './Scans.svelte';
  import Words from '../chat/Words.svelte';
  import Button from '../../parts/Button.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { about, around, called, rows, said, server, thing, when } from '../../lib/library.js';
  import { known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { canOpen } from '../../lib/work.svelte.js';
  import { ticketLink } from '../../frame/does.svelte.js';
  import { lang, w } from '../../words/index.js';

  let { team, id, repo = '', onclose = () => {}, ongo = () => {}, onbelongs = () => {}, onmessage = () => {} } = $props();
  const t = w.library;

  let has = $state(null), trouble = $state(''), turn = 0;
  async function read() {
    const mine = ++turn;
    try { const answer = await ask(about(team, 'open', { id })); if (mine === turn) { has = answer; trouble = ''; } }
    catch (e) { if (mine === turn) trouble = e.message; }
  }
  $effect(() => { has = known(about(team, 'open', { id }))?.value ?? null; later = null; trouble = ''; read(); });
  $effect(() => onBack(() => (has && !trouble ? readAgain() : read())));
  // Pages that are pictures come one after the other. How many is said at once, but the text under somebody's eyes stays until they want the new one.
  let later = $state(null);
  const same = (a, b) => JSON.stringify([a.text, a.passages]) === JSON.stringify([b.text, b.passages]);
  async function readAgain() {
    const mine = turn, answer = await ask(about(team, 'open', { id })).catch(() => null);
    if (!answer || mine !== turn || !has) return;
    if (has.unread || same(has, answer)) { has = answer; later = null; }
    else { has.scans = answer.scans; later = answer; }
  }
  const waits = $derived(has?.scans?.waiting ? (has.scans.fetches ? 2000 : 10_000) : 0);
  $effect(() => { if (!waits) return; const again = setInterval(() => { if (!document.hidden) readAgain(); }, waits); return () => clearInterval(again); });

  const elsewhere = $derived(id.startsWith('document:')); // at a service that somebody has connected
  const file = $derived(id.startsWith('file:') || elsewhere);
  const written = $derived(file && !elsewhere && !has?.passages && !/\.(md|markdown|mdx|txt|rst|adoc)(@|#|$)/i.test(id)); // code: each line stays a line
  const parts = $derived(has && file && !elsewhere && !has.passages ? around(has) : ['', '', '']);
  const place = $derived(rows(has?.place));
  // Only a part stands here: there is more above or below it.
  const some = $derived(!!has?.part && (!!place || !!has.passages));
  const message = $derived(has?.kind === 'message' ? has.id : has?.shown?.message);
  const date = (at) => when(at, Date.now(), lang);
  const left = $derived(t.left(has?.left || {}));
  const first = $derived((has?.passages || []).findIndex((p) => p.asked || p.place === has.place));
  const seen = (e) => { const calm = matchMedia('(prefers-reduced-motion: reduce)').matches; requestAnimationFrame(() => e.scrollIntoView({ block: 'center', behavior: calm ? 'auto' : 'smooth' })); };
</script>

<Sheet title={has ? called(has) : t.opened} kicker={has ? [t.kind(has.kind), has.when && date(has.when)].filter(Boolean).join(', ') : ''} {onclose} data-testid="library-source">
  {#if trouble}<Trouble title={t.openFailed} why={trouble} onagain={read} />
  {:else if !has}<Waiting what={t.opened} rows={5} />
  {:else}
    {#if has.newer}<p class="state">{t.older} <button onclick={() => ongo(thing(has.newer.id))}>{t.now}</button></p>{/if}
    {#if has.state === 'replaced'}<p class="state">{#if has.by?.there}{t.replacedBy} <button onclick={() => ongo(has.by.id)}>{called(has.by)}</button>{:else}{t.replaced}{/if}</p>
    {:else if has.state === 'source-changed'}<p class="state">{has.moved?.length ? t.movedLines(has.moved) : t.moved}</p>{/if}
    {#if has.changed?.length}<p class="state">{t.changedBy} {#each has.changed as c, i (c.id)}{i ? ', ' : ''}<button onclick={() => ongo(c.id)}>{called(c)}</button>{/each}</p>{/if}
    {#if has.left?.changes}<p class="state">{t.notAccepted(has.left.changes)}</p>{/if}
    {#if has.left?.scanned}<p class="state">{t.scanned(has.left.scanned)}</p>{/if}
    {#if has.left?.read}<p class="state">{t.fromPicture(has.left.read)}</p>{/if}
    {#if later}<p class="state" role="status">{t.since} <button onclick={() => { has = later; later = null; }}>{t.showSince}</button></p>{/if}
    {#if has.scans?.waiting}<Scans scans={has.scans} file onfetch={async () => { await ask(about(team, 'scans'), 'POST'); await readAgain(); }} />{/if}
    {#if has.shown}<p class="shown">{has.shown.quote}</p>{/if}
    {#if some}<p class="part">{t.partOf} <button onclick={() => ongo(id.replace(/#.*$/, ''))}>{t.whole}</button></p>{/if}
    <div class="text">
      {#if has.unread}
        <p>{t.cannot(has.unread)}</p>
      {:else if written}
        <pre tabindex="-1">{#each parts as p, i}{#if p}{#if i === 1}<span class="place" use:seen>{p}</span>{:else}{p}{/if}{'\n'}{/if}{/each}</pre>
      {:else if file && !elsewhere && !has.passages}
        {#each parts as p, i}{#if p.trim()}{#if i === 1}<div class="place" use:seen><Words text={p} {repo} /></div>{:else}<Words text={p} {repo} />{/if}{/if}{/each}
      {:else}
        {#each has.passages || [] as p, i (i)}
          {@const at = said(p.place)}
          {#snippet one()}{#if at}<p class="by">{t.comment(date(at))}</p>{/if}{#if p.by}<p class="by">{t.clauseChangedBy} <button onclick={() => ongo(p.by.id)}>{called(p.by)}</button></p>{/if}<Words text={p.text} {repo} />{/snippet}
          {#if i === first}<div class="place" use:seen>{@render one()}</div>
          {:else if p.asked}<div class="place">{@render one()}</div>
          {:else}<div class:piece={!file}>{@render one()}</div>{/if}
        {:else}<Words text={has.text} {repo} />{/each}
      {/if}
    </div>
    {#if has.cut}<p class="part">{elsewhere ? t.cutThere : t.cut}</p>{/if}
    {#if left.length}<p class="part left">{t.leftOut(left)}</p>{/if}
  {/if}
  {#snippet actions()}
    {#if has}
      <Button onclick={() => onbelongs(thing(has.id))}>{t.belongs}</Button>
      {#if message && has.chat}<Button onclick={() => onmessage(has.chat, message.replace(/^message:/, ''))}>{t.toMessage}</Button>{/if}
      {#if has.kind === 'ticket'}<Button {...ticketLink({ number: +thing(has.id).split(':')[1], title: has.title }, team)}>{t.toTicket}</Button>{/if}
      {#if canOpen(has.url)}<Button href={has.url} target="_blank" rel="noopener noreferrer">{t.open(elsewhere ? 'Microsoft' : server(has.url))}</Button>{/if}
    {/if}
  {/snippet}
</Sheet>

<style>
  .state { margin-bottom: var(--s3); padding: var(--s2) var(--s3); background: var(--sun-wash); font-weight: var(--w-strong); overflow-wrap: anywhere; }
  .shown { margin-bottom: var(--s3); padding-inline-start: var(--s3); border-inline-start: 1px solid var(--edge); overflow-wrap: anywhere; }
  .part, .by { color: var(--soft); font-size: var(--small); }
  .part { margin-bottom: var(--s3); }
  .by { margin-bottom: var(--s1); }
  .left { margin-top: var(--s4); }
  p button { min-height: 28px; border: 0; background: none; color: var(--ink); font-weight: var(--w-strong); text-align: start; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .text > :global(* + *) { margin-top: var(--s3); }
  .shown, .text :global(:is(p, li, th, td, pre)) { unicode-bidi: plaintext; } /* an Arabic clause begins at the right, also on an English page */
  .place { padding: var(--s2) var(--s3); margin-inline: calc(-1 * var(--s3)); background: var(--sun-wash); box-shadow: inset 4px 0 0 var(--sun); }
  .text > .place + :global(.place) { margin-top: 0; }
  :global([dir='rtl']) .place { box-shadow: inset -4px 0 0 var(--sun); }
  .piece + .piece { padding-top: var(--s3); border-top: 1px solid var(--line); }
  pre { font-size: var(--small); line-height: 1.5; white-space: pre; overflow-x: auto; }
  pre .place { display: block; width: max-content; min-width: 100%; margin: 0; padding: 0 var(--s2); }
</style>
