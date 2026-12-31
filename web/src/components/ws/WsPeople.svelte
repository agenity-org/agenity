<!--
  WsPeople: who may use this Agenity. Each one signs in as themselves and speaks with Agenity alone; the projects
  belong to all of them (docs/adr/0029). Where a company signs people in, there are no links.
-->
<script>
  import { onMount } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { linkFor, loadPeople, people } from '../../lib/people.svelte.js';
  import Icon from '../Icon.svelte';

  let error = $state('');
  let loading = $state(true);
  let busy = $state(false);
  let link = $state(null); // { id, link, onlyHere, until, name } while it is on the screen; nobody can read it again later
  let copied = $state(false);
  let leaving = $state(''); // the ID of the person whom somebody is about to take out
  let name = $state('');
  let known = ''; // the name that the daemon said last: what the person writes over it stays
  let saved = $state(false);

  const all = $derived(people());
  const company = $derived(all.how === 'company');
  const me = $derived(all.me);
  const here = $derived(all.people.filter((p) => !p.out));
  const gone = $derived(all.people.filter((p) => p.out));
  const others = $derived(all.links.filter((l) => l.id !== link?.id));
  const browsers = $derived(all.browsers ?? []);
  const who = (id) => all.people.find((p) => p.id === id);

  async function load() {
    try {
      await loadPeople();
      if (name === known) name = me?.name ?? '';
      known = me?.name ?? '';
      if (link && !all.links.some((l) => l.id === link.id)) link = null; // somebody has used it
    } catch (e) { error = e?.message || String(e); }
    loading = false;
  }
  async function set(call) {
    if (busy) return;
    busy = true; error = ''; saved = false;
    try { await call(); } catch (e) { error = e?.message || String(e); }
    busy = false;
    await load();
  }
  async function linkTo(one) {
    link = null; copied = false;
    const a = await ask('/people/links', 'POST', one ? { for: one.id } : {});
    link = { id: a.id, until: a.until, name: one ? one.shown : '', mine: !!one?.me, ...linkFor(a.code, !one) };
  }
  const makeLink = (one) => set(() => linkTo(one));
  const takeBack = (id) => set(async () => { await ask(`/people/links/${encodeURIComponent(id)}`, 'DELETE'); if (link?.id === id) link = null; });
  const rename = () => set(async () => { await ask('/people/me', 'PATCH', { name }); saved = true; });
  const takeOut = (p) => set(async () => { leaving = ''; await ask(`/people/${encodeURIComponent(p.id)}`, 'DELETE'); });
  const signOutThere = (b) => set(() => ask(`/people/browsers/${encodeURIComponent(b.id)}`, 'DELETE'));
  const letBack = (p) => set(async () => {
    await ask(`/people/${encodeURIComponent(p.id)}/back`, 'POST', {});
    if (!company) await linkTo(p); // the ways in that they had are gone
  });
  async function copy() {
    try { await navigator.clipboard.writeText(link.link); copied = true; } catch { copied = false; }
  }

  onMount(() => {
    load();
    const again = setInterval(() => { if (!busy) load(); }, 5000);
    return () => clearInterval(again);
  });

  const until = (at) => new Date(at).toLocaleString([], { weekday: 'long', hour: '2-digit', minute: '2-digit' });
  function seen(p) {
    if (p.me) return 'This is you';
    if (!p.seen) return 'Has not been here yet';
    const days = Math.floor((Date.now() - new Date(p.seen).getTime()) / 86_400_000);
    return days < 1 ? 'Here today' : days === 1 ? 'Last here yesterday' : `Last here ${days} days ago`;
  }
</script>

<h2>People</h2>
<p class="lede">
  {#if company}Whoever may sign in with your company comes in as themselves.{:else}Each person comes in as themselves.{/if}
  Everybody speaks with Agenity alone, and has their own phones. The projects belong to all of you.
</p>
{#if error}<p class="bad" role="alert">{error}</p>{/if}

{#if me && !company}
  <form class="mine" onsubmit={(e) => { e.preventDefault(); rename(); }}>
    <label for="my-name">Your name, as the others see it</label>
    <div class="acts">
      <input id="my-name" type="text" maxlength="80" autocomplete="name" bind:value={name} oninput={() => (saved = false)} />
      <button class="btn" disabled={busy || !name.trim() || name.trim() === (me.name ?? '')}>Save</button>
      {#if saved}<span class="good" role="status">Saved.</span>{/if}
    </div>
  </form>
{/if}

{#if here.length}
  <ul aria-label="Who is here">
    {#each here as p (p.id)}
      <li>
        <Icon name="person" size={20} />
        <span class="who"><b>{p.shown}</b><span>{[p.mail !== p.shown && p.mail, seen(p), p.first && (p.me ? 'it is your Agenity' : 'it is their Agenity')].filter(Boolean).join(' · ')}</span></span>
        {#if leaving === p.id}
          <span class="sure">What they have open here ends at once, and their phones go. What they wrote stays, and so do their subscriptions, until you remove those under Accounts.
            <button class="btn danger" disabled={busy} onclick={() => takeOut(p)}>Take out</button> <button class="btn" onclick={() => (leaving = '')}>Keep</button></span>
        {:else}
          {#if !company && (p.me || me?.first)}<button class="btn" disabled={busy} aria-label={p.me ? undefined : `New link for ${p.shown}`} onclick={() => makeLink(p)}>{p.me ? 'Sign in on another device' : 'New link'}</button>{/if}
          {#if me?.first && !p.me}<button class="btn" aria-label="Take {p.shown} out" onclick={() => (leaving = p.id)}>Take out</button>{/if}
        {/if}
      </li>
    {/each}
  </ul>
{:else if loading}<p role="status">Loading…</p>{/if}

{#if link}
  <div class="link" data-testid="people-link">
    <label for="the-link">{link.mine ? 'Open this on your other device' : link.name ? `Send this to ${link.name}` : 'Send this to the person whom you let in'}</label>
    <input id="the-link" type="text" readonly value={link.link} onfocus={(e) => e.currentTarget.select()} />
    <p class="aaa">It works once, until {until(link.until)}. Whoever opens it first comes in{link.mine ? ' as you' : link.name ? ` as ${link.name}` : ''}, so send it to nobody else. Agenity does not show it again.</p>
    {#if !link.mine}<p class="aaa">Who is in can give work to all agents here, and the agents have your files and accounts. So let in only whom you trust with that.</p>{/if}
    {#if link.onlyHere}<p class="aaa">This address works only on this computer. For another one start Agenity with <code>--public-url</code> and the address at which others reach it.</p>{/if}
    <div class="acts">
      <button class="btn primary" onclick={copy}>{copied ? 'Copied' : 'Copy the link'}</button>
      <button class="btn" disabled={busy} onclick={() => takeBack(link.id)}>Take it back</button>
      <button class="btn" onclick={() => (link = null)}>Close</button>
    </div>
  </div>
{:else if me?.first && !company}
  <p><button class="btn primary" disabled={busy} onclick={() => makeLink()}>Let somebody in</button></p>
{/if}

{#if browsers.length}
  <h3>Where you are signed in</h3>
  <ul aria-label="Where you are signed in">
    {#each browsers as b (b.id)}
      <li><span class="who"><b>{b.what || 'A browser'}</b><span>{[b.me && 'This is the one that you use now', `Came in on ${until(b.since)}`, b.by && `with a link that ${b.by} has made`].filter(Boolean).join(' · ')}</span></span>
        {#if !b.me}<button class="btn" disabled={busy} aria-label="Sign out in {b.what || 'this browser'}" onclick={() => signOutThere(b)}>Sign out there</button>{/if}</li>
    {/each}
  </ul>
{/if}

{#if others.length}
  <h3>Links that nobody has used yet</h3>
  <ul aria-label="Links that nobody has used yet">
    {#each others as l (l.id)}
      <li><span class="who"><b>{l.for ? `For ${who(l.for)?.me ? 'you' : who(l.for)?.shown ?? 'somebody'}` : 'For somebody new'}</b><span>Until {until(l.until)}</span></span>
        <button class="btn" disabled={busy} onclick={() => takeBack(l.id)}>Take it back</button></li>
    {/each}
  </ul>
{/if}

{#if gone.length}
  <h3>Not here any more</h3>
  <ul aria-label="Not here any more">
    {#each gone as p (p.id)}
      <li><span class="who"><b>{p.shown}</b>{#if p.mail && p.mail !== p.shown}<span>{p.mail}</span>{/if}</span>
        {#if me?.first}<button class="btn" disabled={busy} aria-label="Let {p.shown} back in" onclick={() => letBack(p)}>Let back in</button>{/if}</li>
    {/each}
  </ul>
{/if}

<style>
  h3 { margin: 1.4rem 0 0.4rem; font-size: 0.94rem; }
  .mine { display: grid; gap: 0.35rem; margin: 0 0 1.2rem; }
  label { font-size: 0.86rem; color: var(--calm-fg-muted); }
  input { min-height: 34px; padding: 0 0.7rem; box-sizing: border-box; border: 1px solid var(--calm-border-strong); border-radius: 8px; background: var(--calm-input); color: var(--calm-fg); font: inherit; font-size: 0.9rem; }
  .mine input { flex: 1; min-width: 10rem; max-width: 22rem; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  .link { display: grid; gap: 0.6rem; margin: 1rem 0; padding: 1.1rem; border: 1px solid var(--calm-border); border-radius: 12px; background: var(--calm-surface); }
  .aaa { margin: 0; color: var(--calm-fg-muted); font-size: 0.86rem; line-height: 1.5; }
  .link input { width: 100%; font-family: ui-monospace, monospace; font-size: 0.82rem; }
  ul { margin: 0.6rem 0 1rem; padding: 0; list-style: none; border: 1px solid var(--calm-border); border-radius: 12px; overflow: hidden; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem 0.8rem; padding: 0.7rem 1rem; }
  li + li { border-top: 1px solid var(--calm-border); }
  .who { flex: 1; min-width: 9rem; display: grid; }
  .who b { font-weight: 600; font-size: 0.94rem; overflow-wrap: anywhere; }
  .who span { font-size: 0.82rem; color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  .sure { flex-basis: 100%; font-size: 0.84rem; color: var(--calm-fg-muted); line-height: 1.6; }
  .btn { display: inline-flex; align-items: center; min-height: 34px; padding: 0 0.9rem; border: 1px solid var(--calm-border-strong); border-radius: 8px; background: transparent; color: var(--calm-fg); font: inherit; font-size: 0.86rem; cursor: pointer; }
  .btn:hover { background: var(--calm-surface-2); }
  .btn:disabled { opacity: 0.6; cursor: default; }
  .btn.primary { border-color: transparent; background: var(--calm-primary); color: var(--calm-on-primary); }
  .btn.danger { color: var(--calm-danger-text); }
  .bad { color: var(--calm-danger-text); }
  .good { color: var(--calm-ok-text); font-size: 0.86rem; }
  @media (max-width: 700px) { .btn, input { min-height: 44px; } }
</style>
