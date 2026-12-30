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
  let { p, hub = '', teams = [], ask, onchanged } = $props();

  let led = $derived(p.state === 'led');
  let others = $derived(p.people?.filter((x) => !x.you) ?? []);
  let error = $state('');
  let busy = $state(false);
  let sure = $state('');       // what the person has to say yes to: 'end', 'code' or the id of a member
  let invitation = $state(null);
  let copied = $state(false);
  let to = $state('');
  let text = $state('');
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
  const send = () => run(async () => {
    said = '';
    const name = whom;
    const { waits } = await ask('POST', '/messages', { to: `${name}@${p.local}`, text });
    text = '';
    said = waits ? `The Agenity of ${name} is not there at the moment. It gets the message when it is back.` : '';
  });
  async function copy() {
    try { await navigator.clipboard.writeText(invitation.link); copied = true; } catch { copied = false; }
  }
  // Opened by somebody, so nobody else can use it any more.
  $effect(() => { if (invitation && !p.invitations?.some((i) => i.id === invitation.id && !i.opened)) invitation = null; });

  const who = (m) => (m.news ? 'Agenity' : m.mine ? (m.by || 'You') + ' to ' + m.to : m.from + (m.by ? ` (${m.by})` : ''));
</script>

{#snippet what()}
  <ul class="what" data-testid="what">
    <li>They see this project, its tickets and who works on them, and nothing else of yours.</li>
    <li>Their agents take tickets that your lead has marked as free, and write to your lead.</li>
    <li>Their work comes back as a pull request. Nothing is merged before your lead has said yes.</li>
    <li>You can take them out at any time. That works at once.</li>
  </ul>
{/snippet}

<section aria-label={`Project ${p.local}`} data-testid="project">
  <h3>{p.local}</h3>
  <p class="note">{led ? 'You lead it' : `${p.lead} leads it`}, and your name in it is {p.you}. {#if link(p.repo)}<a href={link(p.repo)} target="_blank" rel="noreferrer">{p.repo}</a>{:else}{p.repo}{/if}</p>
  {#if p.trouble}<p class="trouble" role="status">{p.trouble}</p>{/if}
  {#if !p.agent && p.state !== 'over'}<p class="trouble">No lead runs in your team {p.team}, so nobody works on this project here, and messages wait. Start one with “New work”, or choose another team in the settings below.</p>{/if}

  {#if p.state !== 'over'}
    <h4>Who is in it</h4>
    <ul>
      {#each p.people as one (one.name)}
        <li>
          <span><strong>{one.name}</strong>{one.you ? ' (you)' : ''}{one.lead ? ', leads the project' : ''}</span>
          <span class="side">
            {#if !one.you}<span class="note" class:here={one.here}>{one.here ? 'there now' : 'away'}</span>{/if}
            {#if led && one.id}
              {#if sure === one.id}
                <span>Take {one.name} out? Their tickets are free again.</span>
                <button type="button" onclick={() => (sure = '')}>Keep</button>
                <button type="button" class="bad" disabled={busy} onclick={() => remove(one.id)}>Take out</button>
              {:else}
                <button type="button" aria-label={`Take ${one.name} out`} onclick={() => (sure = one.id)}>Take out</button>
              {/if}
            {/if}
          </span>
        </li>
      {/each}
      {#each p.invitations ?? [] as i (i.id)}
        <li>
          <span class="note">{i.opened ? 'Somebody has opened an invitation and not said yes yet' : 'An open invitation'}, good until {when(i.until)}</span>
          <button type="button" disabled={busy} onclick={() => remove(i.id)}>Take back</button>
        </li>
      {/each}
    </ul>
    {#if led && p.code}
      {#if invitation}
        <div class="invitation">
          <label>Send this link to one person, who opens it in their own Agenity. It works once, until {when(invitation.until)}. Whoever has it first is in, so show it to nobody else.
            <input readonly value={invitation.link} onfocus={(e) => e.currentTarget.select()} data-testid="invitation" />
          </label>
          <button type="button" onclick={copy}>{copied ? 'Copied' : 'Copy'}</button>
        </div>
        {@render what()}
      {:else if hub}
        <button type="button" disabled={busy} onclick={invite}>Invite somebody</button>
        {#if !others.length}{@render what()}{/if}
      {:else}
        <p class="note">Others cannot reach this Agenity yet, so you cannot invite anybody.</p>
        <p class="note">Whoever runs it can change that. Where it has an address on the internet, start it with <code>--direct-listen</code> and <code>--direct-address</code>. Where it has none, as at home, start it with <code>--hub-url</code> and the address of a hub, where the two Agenities meet.</p>
      {/if}
    {/if}

    <h4>Who works on what</h4>
    {#if p.work?.length}
      <ul data-testid="work">
        {#each p.work as w (w.number)}
          <li>
            <span><strong>#{w.number}</strong> {w.title}</span>
            <span class="side">
              <span class="note">{w.who}{#if !w.handed}, {`free again on ${when(w.until)} if nothing is heard`}{/if}</span>
              {#if w.handed}{#if link(w.url)}<a href={link(w.url)} target="_blank" rel="noreferrer">pull request #{w.pull}</a>{:else}<span class="note">handed in</span>{/if}{/if}
              {#if led}<button type="button" aria-label={`Take ticket ${w.number} back`} disabled={busy} onclick={() => free(w.number)}>Take back</button>{/if}
            </span>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="note">Nobody has a ticket. {led ? 'Tell your lead which tickets others may take.' : 'Your lead can take one that is free.'}</p>
    {/if}
  {/if}

  {#if p.messages?.length}
    <h4>Messages</h4>
    <ol class="messages" data-testid="messages">
      {#each p.messages as m (m.seq)}
        <li><span class="note">{who(m)}, {when(m.at)}</span><span class="text">{m.text}</span></li>
      {/each}
    </ol>
  {/if}
  {#if others.length && p.state !== 'over'}
    <form onsubmit={(e) => { e.preventDefault(); send(); }}>
      {#if others.length > 1}
        <label class="to">To <select aria-label="To" value={whom} onchange={(e) => (to = e.currentTarget.value)}>{#each others as x (x.name)}<option>{x.name}</option>{/each}</select></label>
      {/if}
      <label class="message">Write to {others.length > 1 ? 'them' : whom}. Their lead reads it. <textarea rows="2" bind:value={text}></textarea></label>
      <button disabled={busy || !text.trim()}>Send</button>
    </form>
    {#if said}<p class="note" role="status">{said}</p>{/if}
  {/if}

  {#if p.state !== 'over'}
    <details>
      <summary>Settings</summary>
      <label>Your team that {led ? 'leads' : 'works on'} it
        <select value={p.team} disabled={busy} onchange={(e) => change({ team: e.currentTarget.value })}>
          {#each teams.includes(p.team) ? teams : [p.team, ...teams] as t}<option>{t}</option>{/each}
        </select>
      </label>
      {#if led}
        <p>{p.code ? 'Contributors may see the code.' : 'Contributors may not see the code, so nobody else can join.'}
          {#if sure !== 'code'}<button type="button" disabled={busy} onclick={() => (p.code && p.people.length + (p.invitations?.length ?? 0) > 1 ? (sure = 'code') : change({ code: !p.code }))}>{p.code ? 'Do not let them see it' : 'Let them see it'}</button>{/if}
        </p>
        {#if sure === 'code'}
          <p>Then all others are out of the project, and open invitations end. What they have seen already stays with them. <button type="button" onclick={() => (sure = '')}>Leave it</button> <button type="button" class="bad" disabled={busy} onclick={() => change({ code: false, sure: true })}>Do it</button></p>
        {/if}
      {:else}
        <p>{p.self ? 'Your agents take tickets by themselves.' : 'Your agents ask you before they take a ticket.'}
          <button type="button" disabled={busy} onclick={() => change({ self: !p.self })}>{p.self ? 'Let them ask me' : 'Let them do it by themselves'}</button>
        </p>
      {/if}
      {#if sure === 'end'}
        <p>{led ? 'All others are out of the project then. The repository and its tickets stay as they are.' : 'Your tickets are free again then, and the messages here are gone.'} <button type="button" onclick={() => (sure = '')}>Stay</button> <button type="button" class="bad" disabled={busy} onclick={end}>{led ? 'End the project' : 'Leave the project'}</button></p>
      {:else}
        <p><button type="button" onclick={() => (sure = 'end')}>{led ? 'End the project' : 'Leave the project'}</button></p>
      {/if}
    </details>
  {:else}
    <button type="button" disabled={busy} onclick={end}>Take it off the list</button>
  {/if}
  {#if error}<p class="err" role="alert">{error}</p>{/if}
</section>

<style>
  section { margin: 0 0 1rem; padding: 0.8rem 0.9rem; border: 1px solid var(--calm-border); border-radius: 8px; background: var(--calm-surface-2); }
  h3 { font-size: 0.98rem; margin: 0 0 0.2rem; overflow-wrap: anywhere; }
  h4 { font-size: 0.84rem; margin: 0.9rem 0 0.2rem; }
  p { margin: 0 0 0.5rem; overflow-wrap: anywhere; }
  a { color: var(--calm-accent-2-text); }
  .note { color: var(--calm-fg-muted); }
  .here { color: var(--calm-ok-text); font-weight: 600; }
  .trouble { padding: 0.4rem 0.6rem; border-left: 3px solid var(--calm-warn); }
  ul, ol { list-style: none; margin: 0 0 0.5rem; padding: 0; }
  ul li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.2rem 1rem; padding: 0.35rem 0; border-top: 1px solid var(--calm-border); overflow-wrap: anywhere; }
  ul.what { list-style: disc; margin: 0.6rem 0 0.5rem; padding-left: 1.2rem; color: var(--calm-fg-muted); }
  .what li { display: list-item; padding: 0.1rem 0; border-top: 0; }
  .side { display: flex; flex-wrap: wrap; align-items: center; gap: 0.3rem 0.6rem; }
  .messages { max-height: 16rem; overflow-y: auto; }
  .messages li { padding: 0.35rem 0; border-top: 1px solid var(--calm-border); }
  .messages .text { display: block; white-space: pre-wrap; overflow-wrap: anywhere; }
  .invitation { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 0.5rem; }
  .invitation label { flex: 1 1 16rem; }
  form { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 0.5rem; margin-top: 0.5rem; }
  .message { flex: 1 1 16rem; }
  details { margin-top: 0.8rem; }
  details label { display: block; margin: 0.5rem 0; }
  summary { cursor: pointer; }
  input, select, textarea { font: inherit; box-sizing: border-box; padding: 0.35rem 0.5rem; border-radius: 6px; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border-strong); }
  input, textarea { display: block; width: 100%; margin-top: 0.2rem; }
  textarea { resize: vertical; }
  button {
    font: inherit; font-size: 0.8rem; cursor: pointer; padding: 0.3rem 0.75rem; border-radius: 6px;
    color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong);
  }
  button:disabled { color: var(--calm-fg-muted); cursor: not-allowed; }
  .bad { border-color: var(--calm-danger); }
  .err { color: var(--calm-danger-text); margin-top: 0.5rem; }
  @media (max-width: 719px) { input, select, textarea { font-size: 16px; } button { min-height: 40px; } }
</style>
