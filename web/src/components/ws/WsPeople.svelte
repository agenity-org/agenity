<!--
  WsPeople: who may use this Agenity. Each one signs in as themselves, speaks with Agenity alone and has projects of their
  own; who is in a project stands above it, see project/People (docs/adr/0029, 0062). Where a company signs people in, there are no links.

    own   only what is the person's own: their name, the link for another device of theirs, and where they are signed in
-->
<script>
  import { onMount } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { linkFor, loadPeople, people } from '../../lib/people.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { w } from '../../words/index.js';
  import Icon from '../Icon.svelte';

  let { own = false } = $props();
  const p = w.people;

  let error = $state('');
  let loading = $state(true);
  let busy = $state(false);
  let link = $state(null); // { id, link, onlyHere, until, name } while it is on the screen; nobody can read it again later
  let copied = $state(false);
  let leaving = $state(''); // the ID of the person whom somebody is about to take out
  let git = $state([]); // what that person has connected at Git servers, and whether it stays
  let name = $state('');
  let known = ''; // the name that the daemon said last: what the person writes over it stays
  let saved = $state(false);

  const all = $derived(people());
  const company = $derived(all.how === 'company');
  const me = $derived(all.me);
  const here = $derived(all.people.filter((p) => !p.out));
  const gone = $derived(own ? [] : all.people.filter((p) => p.out));
  const others = $derived(own ? [] : all.links.filter((l) => l.id !== link?.id));
  const browsers = $derived(own ? all.browsers ?? [] : []);
  const who = (id) => all.people.find((p) => p.id === id);

  async function load() {
    const had = link?.id; // an answer that was on its way before a link was made knows nothing of it
    try {
      await loadPeople();
      if (name === known) name = me?.name ?? '';
      known = me?.name ?? '';
      if (link && link.id === had && !all.links.some((l) => l.id === link.id)) link = null; // somebody has used it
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
  // Nobody is taken out before the page knows what else goes with them.
  const asksOut = (p) => set(async () => { git = (await ask(`/people/${encodeURIComponent(p.id)}/git`)).accounts ?? []; leaving = p.id; });
  const takeOut = (p) => set(async () => {
    leaving = '';
    await ask(`/people/${encodeURIComponent(p.id)}`, 'DELETE', { git: Object.fromEntries(git.map((a) => [a.id, a.keep ? 'keep' : 'away'])) });
  });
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
  const seen = (one) => (one.me ? p.isYou : one.seen ? p.lastHere(Math.floor((Date.now() - new Date(one.seen).getTime()) / 86_400_000)) : p.never);
  const inLine = (...parts) => parts.filter(Boolean).join(' · ');
</script>

{#if !own}<p class="lede">{company ? p.ledeCompany : p.lede} {p.ledeAll}</p>{/if}
{#if error}<p class="bad" role="alert">{error}</p>{/if}

{#if own && me && !company}
  <form onsubmit={(e) => { e.preventDefault(); rename(); }}>
    <Field label={p.yourName}><input type="text" maxlength="80" autocomplete="name" bind:value={name} oninput={() => (saved = false)} /></Field>
    <Button type="submit" disabled={busy || !name.trim() || name.trim() === (me.name ?? '')}>{p.save}</Button>
    {#if saved}<span class="soft" role="status">{p.saved}</span>{/if}
  </form>
{/if}

{#if own}<!-- who they are stands above -->
{:else if here.length}
  <Rows label={p.whoIsHere}>
    {#each here as one (one.id)}
      {@const offers = me?.first && !one.me && leaving !== one.id}
      {#snippet acts()}
        <div class="acts">
          {#if !company}<Button disabled={busy} label={p.newLinkFor(one.shown)} onclick={() => makeLink(one)}>{p.newLink}</Button>{/if}
          <Button label={p.takeThemOut(one.shown)} onclick={() => asksOut(one)}>{p.takeOut}</Button>
        </div>
      {/snippet}
      <Row title={one.shown} more={inLine(one.mail !== one.shown && one.mail, seen(one), one.first && (one.me ? p.yours : p.theirs))} tail={offers && !size.tight ? acts : undefined}>
        {#snippet lead()}<Icon name="person" size={24} />{/snippet}
        {#if leaving === one.id}
          <p class="soft">{p.sureOut}</p>
          {#if git.length}
            <p class="soft">{p.gitLeft(one.shown)}</p>
            {#each git as a (a.id)}
              <label class="tick"><input type="checkbox" bind:checked={a.keep} /> <span>{p.gitKeep(a.name)}<small>{p.gitProjects(a.projects)}</small></span></label>
            {/each}
          {/if}
          <div class="acts"><Button danger disabled={busy} onclick={() => takeOut(one)}>{p.takeOut}</Button><Button onclick={() => (leaving = '')}>{p.keepThem(one.shown)}</Button></div>
        {:else if offers && size.tight}{@render acts()}{/if}
      </Row>
    {/each}
  </Rows>
{:else if loading}<Waiting what={p.whoIsHere} rows={2} />{/if}

{#if browsers.length}
  <h3>{p.signedIn}</h3>
  <Rows label={p.signedIn}>
    {#each browsers as b (b.id)}
      {#snippet out()}<Button disabled={busy} label={p.signOutIn(b.what)} onclick={() => signOutThere(b)}>{p.signOutThere}</Button>{/snippet}
      <Row title={b.what || p.aBrowser} more={inLine(b.me && p.thisOne, p.cameOn(until(b.since)), b.by && p.byLinkOf(b.by))} tail={b.me ? undefined : out} />
    {/each}
  </Rows>
{/if}

{#if link}
  <div class="link" data-testid="people-link">
    <Field label={link.mine ? p.openThere : link.name ? p.sendTo(link.name) : p.sendNew} why={p.linkWhy(until(link.until), link.mine ? p.you : link.name)}>
      <input type="text" readonly value={link.link} onfocus={(e) => e.currentTarget.select()} />
    </Field>
    {#if !link.mine}<p class="soft">{p.trust}</p>{/if}
    {#if link.onlyHere}<p class="soft">{p.onlyHere[0]}<code>--public-url</code>{p.onlyHere[1]}</p>{/if}
    <div class="acts">
      <Button full onclick={copy}>{copied ? p.copied : p.copy}</Button>
      <Button disabled={busy} onclick={() => takeBack(link.id)}>{p.takeItBack}</Button>
      <Button onclick={() => (link = null)}>{p.close}</Button>
    </div>
  </div>
{:else if own && me && !company}
  <div class="acts"><Button disabled={busy} onclick={() => makeLink(me)}>{p.anotherDevice}</Button></div>
{:else if me?.first && !company && !own}
  <div class="acts"><Button full disabled={busy} onclick={() => makeLink()}>{p.letIn}</Button></div>
{/if}

{#if others.length}
  <h3>{p.unused}</h3>
  <Rows label={p.unused}>
    {#each others as l (l.id)}
      <Row title={l.for ? p.linkFor(who(l.for)?.me ? p.you : who(l.for)?.shown) : p.linkForNew} more={p.until(until(l.until))}>
        {#snippet tail()}<Button disabled={busy} onclick={() => takeBack(l.id)}>{p.takeItBack}</Button>{/snippet}
      </Row>
    {/each}
  </Rows>
{/if}

{#if gone.length}
  <h3>{p.gone}</h3>
  <Rows label={p.gone}>
    {#each gone as one (one.id)}
      {#snippet back()}<Button disabled={busy} label={p.letBackIn(one.shown)} onclick={() => letBack(one)}>{p.letBack}</Button>{/snippet}
      <Row title={one.shown} more={one.mail !== one.shown ? one.mail : ''} tail={me?.first ? back : undefined} />
    {/each}
  </Rows>
{/if}

<style>
  h3 { margin: var(--s5) 0 var(--s1); font-size: 1.0625rem; }
  form { display: flex; flex-wrap: wrap; align-items: flex-end; gap: var(--s3); max-width: 40rem; margin-bottom: var(--s5); }
  form > :global(.field) { flex: 1 1 14rem; }
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); margin: var(--s2) 0; }
  .tick { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); }
  .tick > input { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .tick > span { min-width: 0; overflow-wrap: anywhere; }
  .tick small { display: block; color: var(--soft); font-size: var(--small); }
  .link { max-width: 44rem; margin: var(--s4) 0; padding: var(--s4); background: var(--tint); }
  .link > p { margin-top: var(--s2); }
  .link > .acts { margin: var(--s4) 0 0; }
</style>
