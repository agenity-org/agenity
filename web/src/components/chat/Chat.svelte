<!--
  Chat: one conversation with one agent at a time (docs/adr/0018). On the left stands everybody
  the person can talk to: Agenity itself (docs/adr/0019), then by project, its Tech Lead first; a phone shows either the list or the
  conversation. What the agents write each other is not here: that is the Team room.

  Props:
    sessions        of GET /api/v1/sessions
    onwork(name)    the person wants to see what an agent does
-->
<script>
  import { aloud } from '../../lib/aloud.svelte.js';
  import { chats, choose, openChat, showsOne, titleOf } from '../../lib/chats.svelte.js';
  import Conversation from './Conversation.svelte';
  import Face from './Face.svelte';

  let { sessions = [], onwork = () => {} } = $props();
  let wide = $state(1000);
  const narrow = $derived(wide < 640);
  const list = $derived(chats());
  const above = $derived((list || []).find((c) => c.itself)); // Agenity itself
  const by = $derived(new Map(sessions.map((s) => [s.name, s])));

  // The project with the newest message comes first. In it the lead does, then whoever wrote last.
  const projects = $derived.by(() => {
    const all = new Map();
    for (const c of list || []) if (!c.itself) all.set(c.team, [...(all.get(c.team) || []), c]);
    return [...all].map(([team, of]) => ({ team, of: of.slice().sort((a, b) => (b.lead ? 1 : 0) - (a.lead ? 1 : 0)) }));
  });
  const now = $derived((list || []).find((c) => c.name === openChat()) || (narrow && list?.length !== 1 ? null : (above && above.state !== 'off' && above) || projects[0]?.of[0] || above) || null);
  const groups = $derived([...(above ? [{ team: '', of: [above] }] : []), ...projects]);
  const one = $derived(!!now && (!narrow || showsOne() || list?.length === 1));

  function when(at) {
    const t = new Date(at), days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(t).setHours(0, 0, 0, 0)) / 864e5);
    return days === 0 ? t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : days === 1 ? 'Yesterday'
      : days < 7 ? t.toLocaleDateString([], { weekday: 'short' }) : t.toLocaleDateString([], { day: 'numeric', month: 'short' });
  }
  const works = (s) => !!s && !s.exited && s.live !== false && s.idle_seconds < 6 && s.bytes_5m > 0;
  // A lead that waits for its helpers looks idle. Its chat says who works meanwhile.
  const helpers = $derived(now?.lead ? list.filter((c) => c !== now && c.team === now.team && (c.state === 'works' || works(by.get(c.name)))) : []);
  const plain = (text) => text.replace(/[*_`#>|]+/g, '').trim();
</script>

<div class="chat" bind:clientWidth={wide} data-testid="chat">
  {#if !narrow || !one}
    <nav aria-label="Your conversations" class:alone={narrow}>
      <h1>Chat</h1>
      {#each groups as p (p.of[0].itself ? 'itself' : `in ${p.team}`)}
        {#if !p.of[0].itself}<h2>{p.team || 'Without a project'}</h2>{/if}
        <ul>
          {#each p.of as c (c.name)}
            {@const s = by.get(c.name)}
            <li>
              <button type="button" aria-current={!narrow && now === c ? 'true' : undefined} onclick={() => { choose(c.name); aloud.opens(c.name); }} data-testid="chat-row">
                <Face chat={c} />
                <span class="text">
                  <span class="top"><strong>{titleOf(c)}</strong>{#if c.last}<time datetime={c.last.at}>{when(c.last.at)}</time>{/if}</span>
                  <span class="top">
                    <span class="last">{#if c.state === 'works' || works(s)}{c.itself ? 'writing' : 'working on it'} …{:else if c.state === 'off' || c.state === 'ended'}cannot answer now{:else if c.last}{c.last.by_person ? `${c.last.by || 'You'}: ` : ''}{plain(c.last.text)}{:else}{c.itself ? 'Speak with me about all your projects' : 'No messages yet'}{/if}</span>
                    {#if c.unread && !(one && now === c)}<b aria-label={`${c.unread} new`}>{c.unread > 99 ? '99+' : c.unread}</b>{/if}
                  </span>
                </span>
              </button>
            </li>
          {/each}
        </ul>
      {/each}
    </nav>
  {/if}
  {#if one}
    {#key now.name}<Conversation chat={now} session={by.get(now.name)} {helpers} back={narrow && list.length > 1} onback={() => choose()} {onwork} />{/key}
  {/if}
</div>

<style>
  .chat { display: grid; grid-template-columns: minmax(0, auto) minmax(0, 1fr); height: 100%; min-height: 0; background: var(--calm-surface); color: var(--calm-fg); }
  .chat > :global(.conversation) { grid-column: 2; }
  nav { box-sizing: border-box; width: 19.5rem; min-height: 0; overflow-y: auto; padding: 0.9rem 0.6rem 1rem; background: var(--calm-surface-2); border-right: 1px solid var(--calm-border); }
  nav.alone { width: 100vw; max-width: 100%; grid-column: 1 / -1; border: 0; background: var(--calm-surface); }
  h1 { margin: 0 0.6rem 0.4rem; font-size: 1.25rem; font-weight: 700; letter-spacing: -0.01em; }
  h2 { margin: 1.1rem 0.6rem 0.25rem; font-size: 0.8rem; font-weight: 650; color: var(--calm-fg-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  ul { list-style: none; margin: 0; padding: 0; }
  button { display: flex; align-items: center; gap: 0.7rem; width: 100%; min-height: 60px; padding: 0.45rem 0.6rem; border: 0; border-radius: 12px; background: transparent; color: inherit; font: inherit; text-align: left; cursor: pointer; }
  button:hover { background: var(--calm-chip-hover); }
  button[aria-current] { background: color-mix(in srgb, var(--calm-accent) 16%, var(--calm-surface-2)); }
  button:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: -3px; }
  .text { flex: 1; min-width: 0; display: grid; gap: 0.12rem; }
  .top { display: flex; align-items: center; gap: 0.5rem; min-width: 0; }
  strong, .last { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  strong { font-size: 0.95rem; font-weight: 600; }
  .last { font-size: 0.85rem; color: var(--calm-fg-muted); }
  time { flex: 0 0 auto; font-size: 0.75rem; color: var(--calm-fg-muted); }
  b { flex: 0 0 auto; min-width: 20px; box-sizing: border-box; padding: 0 0.4rem; line-height: 20px; border-radius: 10px; text-align: center; font-size: 0.75rem; font-weight: 700; color: var(--calm-on-primary); background: var(--calm-primary); }
  @media (max-width: 719px) { nav.alone { padding: 0.8rem 0.35rem; } nav.alone button { min-height: 66px; } }
</style>
