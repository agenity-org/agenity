<!--
  WsProject — one project: who is in it, who works on what, what was said, and what the person
  can change. "led" is one that this Agenity leads; the others it has joined.

  Props:
    p           the project, as GET /api/v1/projects says it
    hub         where others find this Agenity, its own address or a hub, '' when they cannot
    teams       the names of the teams here
    ask(method, path, body)   calls the workspace, and throws what it says about a no
    onchanged() something is different now
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { draft } from '../../lib/written.svelte.js';
  import { w } from '../../words/index.js';

  const o = w.others;
  let { p, hub = '', teams = [], ask, onchanged } = $props();

  let led = $derived(p.state === 'led');
  let others = $derived(p.people?.filter((x) => !x.you) ?? []);
  let error = $state('');
  let busy = $state(false);
  let sure = $state('');       // what the person has to say yes to: 'end', 'code' or the id of a member
  let invitation = $state(null);
  let copied = $state(false);
  let sets = $state(false);    // its settings are open
  let to = $state('');
  let said = $state('');       // about the last message
  let whom = $derived(others.some((x) => x.name === to) ? to : others.find((x) => x.lead)?.name ?? others[0]?.name ?? '');

  const when = (at) => new Date(at).toLocaleString([], { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
  const link = (address) => (/^https?:\/\//.test(address || '') ? address : undefined); // it comes from another Agenity

  async function run(what) {
    busy = true;
    error = '';
    try {
      await what();
      sure = '';
      await onchanged?.();
    } catch (e) {
      error = e.message || String(e);
    } finally {
      busy = false;
    }
  }
  const change = (body) => run(() => ask('PATCH', '/' + p.id, body));
  const remove = (id) => run(async () => {
    await ask('DELETE', `/${p.id}/members/${id}`);
    if (invitation?.id === id) invitation = null;
  });
  const invite = () => run(async () => {
    const got = await ask('POST', `/${p.id}/invitations`);
    await onchanged?.(); // the list has it before it is shown
    copied = false;
    invitation = got;
  });
  const free = (number) => run(() => ask('POST', '/free', { project: p.local, number }));
  const end = () => run(() => ask('DELETE', '/' + p.id));
  const place = () => `other ${p.id} ${whom}`, typed = draft(place);
  const send = () => run(async () => {
    said = '';
    const name = whom, here = place();
    const { waits } = await ask('POST', '/messages', { to: `${name}@${p.local}`, text: typed.value });
    draft(here).value = '';
    said = waits ? o.waits(name) : '';
  });
  async function copy() {
    try { await navigator.clipboard.writeText(invitation.link); copied = true; } catch { copied = false; }
  }
  // Opened by somebody, so nobody else can use it any more.
  $effect(() => { if (invitation && !p.invitations?.some((i) => i.id === invitation.id && !i.opened)) invitation = null; });

  const who = (m) => (m.news ? o.itself : m.mine ? o.from(m.by || o.you, m.to) : m.by ? o.by(m.from, m.by) : m.from);
</script>

{#snippet what()}
  <ul class="what" data-testid="what">{#each o.what as one}<li>{one}</li>{/each}</ul>
{/snippet}

<section class="one" aria-label={o.project(p.local)} data-testid="project">
  <h3>{p.local}</h3>
  <p class="soft">{o.about(led, p.lead, p.you)} {#if link(p.repo)}<a href={link(p.repo)} target="_blank" rel="noreferrer">{p.repo}</a>{:else}{p.repo}{/if}</p>
  {#if p.trouble}<p class="wrong" role="status">{p.trouble}</p>{/if}
  {#if !p.agent && p.state !== 'over'}<p class="wrong">{o.noLead(p.team)}</p>{/if}

  {#if p.state !== 'over'}
    <h4>{o.who}</h4>
    <Rows label={o.who}>
      {#each p.people as one (one.name)}
        <Row title={one.name} more={sure && sure === one.id ? o.sureOut(one.name) : [one.you ? o.isYou : one.here ? o.here : o.away, one.lead && o.isLead].filter(Boolean).join(', ')}>
          {#snippet tail()}
            {#if led && one.id}
              {#if sure === one.id}<Button danger disabled={busy} onclick={() => remove(one.id)}>{o.out}</Button><Button onclick={() => (sure = '')}>{o.keep}</Button>
              {:else}<Button label={o.outOf(one.name)} onclick={() => (sure = one.id)}>{o.out}</Button>{/if}
            {/if}
          {/snippet}
        </Row>
      {/each}
      {#each p.invitations ?? [] as i (i.id)}
        <Row title={i.opened ? o.opened : o.open} more={o.until(when(i.until))}>
          {#snippet tail()}<Button disabled={busy} onclick={() => remove(i.id)}>{o.takeBack}</Button>{/snippet}
        </Row>
      {/each}
    </Rows>
    {#if led && p.code}
      {#if invitation}
        <div class="link">
          <Field label={o.linkOut} why={o.linkOutWhy(when(invitation.until))}><input readonly value={invitation.link} onfocus={(e) => e.currentTarget.select()} data-testid="invitation" /></Field>
          <Button onclick={copy}>{copied ? o.copied : o.copy}</Button>
        </div>
        {@render what()}
      {:else if hub}
        <Button disabled={busy} onclick={invite}>{o.invite}</Button>
        {#if !others.length}{@render what()}{/if}
      {:else}
        <p class="soft">{o.notReached}</p>
        <p class="soft">{o.reach[0]}<code>--direct-listen</code>{o.reach[1]}<code>--direct-address</code>{o.reach[2]}<code>--hub-url</code>{o.reach[3]}</p>
      {/if}
    {/if}

    <h4>{o.work}</h4>
    {#if p.work?.length}
      <Rows label={o.work} data-testid="work">
        {#each p.work as one (one.number)}
          <Row title={`#${one.number} ${one.title}`} more={one.handed ? [one.who, !link(one.url) && o.handed].filter(Boolean).join(', ') : o.freeOn(one.who, when(one.until))}>
            {#snippet tail()}
              {#if one.handed && link(one.url)}<Button quiet href={link(one.url)} target="_blank" rel="noreferrer">{o.pull(one.pull)}</Button>{/if}
              {#if led}<Button label={o.ticketBack(one.number)} disabled={busy} onclick={() => free(one.number)}>{o.takeBack}</Button>{/if}
            {/snippet}
          </Row>
        {/each}
      </Rows>
    {:else}<p class="soft">{o.noWork(led)}</p>{/if}
  {/if}

  {#if p.messages?.length}
    <h4>{o.messages}</h4>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <ol data-testid="messages" tabindex="0" aria-label={o.messages}>
      {#each p.messages as m (m.seq)}<li><span class="soft">{who(m)}, {when(m.at)}</span><span class="text">{m.text}</span></li>{/each}
    </ol>
  {/if}
  {#if others.length && p.state !== 'over'}
    <form onsubmit={(e) => { e.preventDefault(); send(); }}>
      {#if others.length > 1}
        <Field label={o.to}><select value={whom} onchange={(e) => (to = e.currentTarget.value)}>{#each others as x (x.name)}<option>{x.name}</option>{/each}</select></Field>
      {/if}
      <Field label={o.writeTo(others.length > 1 ? o.them : whom)}><textarea rows="2" bind:value={typed.value}></textarea></Field>
      <Button type="submit" disabled={busy || !typed.value.trim()}>{o.send}</Button>
    </form>
    {#if said}<p class="soft" role="status">{said}</p>{/if}
  {/if}

  {#if p.state !== 'over'}
    <Fold level={4} title={o.settings} open={sets} onopen={(on) => (sets = on)}>
      <Field label={led ? o.leads : o.worksOn}>
        <select value={p.team} disabled={busy} onchange={(e) => change({ team: e.currentTarget.value })}>
          {#each teams.includes(p.team) ? teams : [p.team, ...teams] as t}<option>{t}</option>{/each}
        </select>
      </Field>
      {#if led}
        <p>{sure === 'code' ? o.sureCode : o.codeIs(p.code)}</p>
        {#if sure === 'code'}<div class="acts"><Button danger disabled={busy} onclick={() => change({ code: false, sure: true })}>{o.doIt}</Button><Button onclick={() => (sure = '')}>{o.leaveIt}</Button></div>
        {:else}<Button disabled={busy} onclick={() => (p.code && p.people.length + (p.invitations?.length ?? 0) > 1 ? (sure = 'code') : change({ code: !p.code }))}>{o.codeTo(!p.code)}</Button>{/if}
      {:else}
        <p>{o.selfIs(p.self)}</p>
        <Button disabled={busy} onclick={() => change({ self: !p.self })}>{o.selfTo(!p.self)}</Button>
      {/if}
      <div class="end">
        {#if sure === 'end'}
          <p>{o.sureEnd(led)}</p>
          <div class="acts"><Button danger disabled={busy} onclick={end}>{o.end(led)}</Button><Button onclick={() => (sure = '')}>{o.stay}</Button></div>
        {:else}<Button danger onclick={() => (sure = 'end')}>{o.end(led)}</Button>{/if}
      </div>
    </Fold>
  {:else}
    <Button disabled={busy} onclick={end}>{o.offList}</Button>
  {/if}
  {#if error}<p class="trouble" role="alert">{error}</p>{/if}
</section>

<style>
  .one + :global(.one) { margin-top: var(--s6); padding-top: var(--s5); border-top: var(--size-stroke) solid var(--ink); }
  h4 { margin: var(--s5) 0 var(--s1); font-size: var(--small); color: var(--soft); }
  p { margin: var(--s2) 0; }
  a { color: inherit; }
  code { font-family: var(--code); }
  .soft { color: var(--soft); }
  .wrong { padding-inline-start: var(--s3); border-inline-start: 4px solid var(--red); }
  .trouble { color: var(--red); font-weight: var(--w-strong); }
  .what { margin: var(--s3) 0; padding-inline-start: 1.2rem; color: var(--soft); }
  .link { display: flex; flex-wrap: wrap; align-items: flex-start; gap: var(--s3); }
  .link > :global(.field) { flex: 1 1 16rem; }
  .link > :global(.button) { margin-top: 1.75rem; }
  ol { max-height: 18rem; margin: 0; padding: 0; list-style: none; overflow-y: auto; }
  ol:focus-visible { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; }
  ol li { padding: var(--s2) 0; border-top: 1px solid var(--line); }
  ol li:first-child { border-top: 0; }
  .text { display: block; white-space: pre-wrap; }
  form { margin: var(--s4) 0; }
  form > :global(.button) { margin-top: var(--s2); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  .end { margin-top: var(--s5); }
  .one > :global(.fold) { margin-top: var(--s4); }
</style>
