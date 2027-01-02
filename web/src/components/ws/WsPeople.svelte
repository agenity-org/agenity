<!--
  WsPeople: what is a person's own here: their name, the link for another device of theirs, and where they are signed in (docs/adr/0029). Who else uses
  this Agenity stands in users/. Where a company signs people in, there are no links; nor for whoever signs in with a connected service (0084).
-->
<script>
  import { onMount } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import { linkFor, loadPeople, people } from '../../lib/people.svelte.js';
  import { goesThere } from '../../lib/service.js';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import LinkBox from '../users/LinkBox.svelte';
  import { w } from '../../words/index.js';

  const p = w.people, s = w.signin;
  let error = $state('');
  let busy = $state(false);
  let link = $state.raw(null); // { id, link, onlyHere, until, mine } while it is on the screen; nobody can read it again later
  let name = $state('');
  let known = ''; // the name that the daemon said last: what the person writes over it stays
  let saved = $state(false), box = $state();

  const all = $derived(people());
  const company = $derived(all.how === 'company');
  const me = $derived(all.me);
  const browsers = $derived(all.browsers ?? []);
  const other = $derived(name.trim() !== '' && name.trim() !== (me?.name ?? ''));
  const mayLink = $derived(!link && !!me && !company && !me.there);

  async function load() {
    const had = link?.id; // an answer that was on its way before a link was made knows nothing of it
    try {
      await loadPeople();
      if (name === known) name = me?.name ?? '';
      known = me?.name ?? '';
      if (link && link.id === had && !all.links.some((l) => l.id === link.id)) link = null; // somebody has used it
    } catch (e) { error = e?.message || String(e); }
  }
  async function set(call) {
    if (busy) return;
    busy = true; error = ''; saved = false;
    try { await call(); } catch (e) { error = e?.message || String(e); }
    busy = false;
    await load();
  }
  const makeLink = () => set(async () => {
    link = null;
    const a = await ask('/people/links', 'POST', { for: me.id });
    link = { id: a.id, until: a.until, mine: true, ...linkFor(a.code, 'mine') };
  });
  const takeBack = () => set(async () => { await ask(`/people/links/${encodeURIComponent(link.id)}`, 'DELETE'); link = null; });
  const rename = () => set(async () => { await ask('/people/me', 'PATCH', { name }); saved = true; box?.focus(); }); // the button goes away
  const joins = () => set(() => goesThere('join'));
  const signOutThere = (b) => set(() => ask(`/people/browsers/${encodeURIComponent(b.id)}`, 'DELETE'));

  onMount(() => {
    load();
    const again = setInterval(() => { if (!busy) load(); }, 5000);
    return () => clearInterval(again);
  });

  const until = (at) => new Date(at).toLocaleString([], { weekday: 'long', hour: '2-digit', minute: '2-digit' });
  const inLine = (...parts) => parts.filter(Boolean).join(' · ');
</script>

{#snippet theLink()}<div class="link"><LinkBox {link} {busy} onback={takeBack} onclose={() => (link = null)} /></div>{/snippet}

{#if error}<p class="bad" role="alert">{error}</p>{/if}

{#if me && !company && !me.there}
  <form class="setting" onsubmit={(e) => { e.preventDefault(); if (other) rename(); }}>
    <Field beside label={p.yourName}><input type="text" maxlength="80" autocomplete="name" bind:this={box} bind:value={name} oninput={() => (saved = false)} /></Field>
    {#if other}<Button type="submit" disabled={busy}>{p.save}</Button>{/if}
    {#if saved}<span class="soft" role="status">{p.saved}</span>{/if}
  </form>
{/if}

{#if me && all.service}
  <div class="setting">
    <div><h3>{s.mine}</h3><p class="soft">{me.there ? s.isMine(all.service) : s.joinsWhy(all.service)}</p></div>
    {#if !me.there}<Button disabled={busy} onclick={joins}>{s.with(all.service)}</Button>{/if}
  </div>
{/if}

{#if browsers.length}
  <div class="head"><h3>{p.signedIn}</h3>{#if mayLink}<Button disabled={busy} onclick={makeLink}>{p.anotherDevice}</Button>{/if}</div>
  {#if link}{@render theLink()}{/if}
  <Rows label={p.signedIn}>
    {#each browsers as b (b.id)}
      {#snippet out()}<Button disabled={busy} label={p.signOutIn(b.what)} onclick={() => signOutThere(b)}>{p.signOutThere}</Button>{/snippet}
      <Row title={b.what || p.aBrowser} more={inLine(b.me && p.thisOne, p.cameOn(until(b.since)), b.by && p.byLinkOf(b.by))} tail={b.me ? undefined : out} />
    {/each}
  </Rows>
{/if}

{#if !browsers.length}
  {#if link}{@render theLink()}{:else if mayLink}<div class="acts"><Button disabled={busy} onclick={makeLink}>{p.anotherDevice}</Button></div>{/if}
{/if}

<style>
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s1) var(--s4); margin: var(--s4) 0 var(--s1); }
  .head h3 { margin: 0; font-size: 1.0625rem; }
  .setting h3 { margin: 0; font-size: var(--text); }
  form.setting { border-top: 0; }
  form > :global(.field) { flex: 1 1 auto; }
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); }
  .acts { margin: var(--s2) 0; }
  .link { margin: var(--s4) 0; }
</style>
