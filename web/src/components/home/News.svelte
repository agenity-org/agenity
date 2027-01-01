<!--
  News: what agents say of the work since the person was here last, below its numbers: what holds it up, what went wrong, what was decided for
  them, with the way to take it back, and what was finished. Tickets that were finished stand in the numbers. What needs the person stands in the
  Inbox, who is at work in Team.

    project   null for all of them
    quiet     somebody above says already that the daemon does not answer
    wrong     how many things went wrong, for whoever leads there (`#home-wrong`)
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import SignInsThere from '../ws/SignInsThere.svelte';
  import { ticketLink } from '../../frame/does.svelte.js';
  import { calledOf, page } from '../../lib/chats.svelte.js';
  import { homeAt, inOneLine, takeBack, whenWas } from '../../lib/home.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { followNumbers } from '../../lib/numbers.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';
  let { project = null, quiet = false, wrong = $bindable(0) } = $props();
  const t = w.home, SOME = 3;

  /** Asks again, together with whoever stands above. */
  export const again = () => read.again();

  const read = followNumbers(() => project, homeAt), home = $derived(read.is), past = $derived(!!home?.past), now = $derived(past ? Date.parse(home.now) : undefined);
  const inLine = (...parts) => parts.filter(Boolean).join(' · '), when = (at) => whenWas(at, now);
  const whose = (name, team) => (home.all && team ? (name ? t.of(calledOf(name), projectName(team)) : projectName(team)) : name && calledOf(name));
  const leadsTo = (n) => (n.by ? { onclick: () => page.showsChat(n.by) } : n.ticket && (ticketLink(n.ticket, n.team) || (n.ticket.url && { href: n.ticket.url, target: '_blank', rel: 'noopener noreferrer' })));

  // Whoever waits for a sign-in in the cluster stands with the button for that.
  const among = (who) => (home?.rest ?? []).some((r) => r.who === who);
  const signIns = $derived(past ? [] : live.asksThere.map((a) => ({ ...a, waits: a.waits.filter(among) })).filter((a) => a.waits.length));
  const waited = $derived.by(() => {
    const days = home?.waited ?? [], asked = days.reduce((n, d) => n + d.asked, 0), hours = days.reduce((n, d) => n + d.hours, 0);
    return !asked && hours < 0.1 ? '' : t.waited(days.length, asked, hours);
  });
  const old = $derived(home?.tickets !== 'old' ? '' : home.tickets_read ? t.oldTickets(when(home.tickets_read)) : t.noServer);
  const holds = $derived(!home ? [] : past ? [home.for_you && t.waitedThen(home.for_you)].filter(Boolean) : [old, t.looks(home), waited].filter(Boolean));

  const went = $derived((home?.news ?? []).filter((n) => n.kind === 'problem')), fresh = $derived((home?.news ?? []).filter((n) => n.kind !== 'problem' && n.kind !== 'ticket'));
  const older = $derived((home?.decided ?? []).filter((d) => !home.news.some((n) => n.id === d.id)));
  $effect(() => { wrong = read.waits ? 0 : went.length; });

  let back = $state({}); // the decision that was taken back → what came of it
  async function undo(id) {
    if (back[id]) return;
    back = { ...back, [id]: { goes: true } };
    const no = await takeBack(id);
    back = { ...back, [id]: { says: no || t.tookBack } };
  }
</script>

{#snippet undoes(id)}
  {#if back[id]?.says}<p class="soft" role="status">{back[id].says}</p>
  {:else}<Button busy={!!back[id]} onclick={() => undo(id)}>{back[id] ? t.takesBack : t.takeBack}</Button>{/if}
{/snippet}
{#snippet broke(n)}<Row title={inOneLine(n.text)} more={inLine(whose(n.by, n.team), when(n.at), n.ticket && t.ticket(n.ticket.number))} data-testid="home-wrong" {...leadsTo(n)} />{/snippet}

{#if read.trouble && !quiet}<div data-leads><Trouble title={home && !read.waits ? t.notNew(when(home.now)) : t.newsNot} why={read.trouble} onagain={read.again} /></div>{/if}
{#if !home}{#if !read.trouble}<Waiting what={t.whatIsNew} rows={2} />{/if}
{:else}
  <div class="news" class:waits={read.waits} aria-busy={read.waits} data-testid="home-is-new">
    {#if signIns.length || holds.length}
      <section class="holds" aria-labelledby="home-holds">
        <h2 id="home-holds">{past ? t.heldUp : t.holdsUp}</h2>
        {#if signIns.length}<SignInsThere home asks={signIns} onchanged={read.again} />{/if}
        {#each holds as says (says)}<p class="soft">{says}</p>{/each}
      </section>
    {/if}
    {#if went.length}
      <section aria-labelledby="home-wrong">
        <h2 id="home-wrong" tabindex="-1">{t.wrong} <small>{went.length}</small></h2>
        <Rows>{#each went.slice(0, SOME) as n (n.id)}{@render broke(n)}{/each}</Rows>
        {#if went.length > SOME}<details><summary>{t.moreWrong(went.length - SOME)}</summary><Rows>{#each went.slice(SOME) as n (n.id)}{@render broke(n)}{/each}</Rows></details>{/if}
      </section>
    {/if}
    {#if fresh.length || older.length}
      <section aria-labelledby="home-news">
        <h2 id="home-news">{!fresh.length ? t.decisions : past ? t.newThen : home.first ? t.newFirst : t.newSince(whenWas(home.since, now, true))}</h2>
        {#if fresh.length}
          <Rows>
            {#each fresh as n (n.id)}
              <Row title={t.itWas(t.what[n.kind] ?? n.kind, inOneLine(n.text))} more={inLine(n.said, whose(n.by, n.team), when(n.at), n.ticket && t.ticket(n.ticket.number))} data-testid="home-news" {...leadsTo(n)}>
                {#if n.kind === 'decision' && !past}{@render undoes(n.id)}{/if}
              </Row>
            {/each}
          </Rows>
        {/if}
        {#if home.more_news}<p class="soft">{t.more(home.more_news)}</p>{/if}
        {#if older.length}
          <details>
            <summary>{t.decided(older.length)}</summary>
            <Rows>{#each older as d (d.id)}<Row title={inOneLine(d.text)} more={inLine(whose(d.from, d.team), when(d.at))} onclick={() => page.showsChat(d.from)}>{@render undoes(d.id)}</Row>{/each}</Rows>
          </details>
        {/if}
      </section>
    {/if}
  </div>
{/if}

<style>
  /* Beside each other where there is room; what is alone has the whole width. */
  .news { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 26rem), 1fr)); align-items: start; gap: var(--s5) var(--s6); margin-top: var(--s4); }
  .news:empty { display: none; }
  .waits { visibility: hidden; } /* nothing of one moment stands under another one */
  section { min-width: 0; }
  .holds { grid-column: 1 / -1; } /* a line or two, above what went wrong and what is new */
  h2 { margin-bottom: var(--s2); font-size: var(--name); scroll-margin-top: var(--s4); }
  h2 small, .soft { font-size: var(--small); font-weight: var(--w-text); color: var(--soft); }
  .soft { max-width: 60ch; }
  summary { min-height: var(--size-tap); line-height: var(--size-tap); font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); cursor: pointer; }
</style>
