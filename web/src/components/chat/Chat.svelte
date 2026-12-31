<!--
  Chat: one conversation with one agent at a time (docs/adr/0018). On the left stands everybody
  the person can talk to: Agenity itself (docs/adr/0019), then by project, its Tech Lead first; a phone shows either the list or the
  conversation. What the agents write each other is not here: that is the Team room.

  Props:
    sessions        of GET /api/v1/sessions
    list            the list alone: the conversation stands beside the page
    one             the agent whose conversation the address names, '' for none. Without it the page remembers by itself which one is open
    onopen(name)    the person wants this conversation, '' the list
    onwork(name)    the person wants to see what an agent does
    room            where one reads what the agents write each other
    corner          a snippet in the corner of the list, or of the only conversation: where a phone goes on to all else
-->
<script>
  import { aloud } from '../../lib/aloud.svelte.js';
  import { helpersOf } from '../../lib/agent.js';
  import { byProject, chatOf, chats, choose, nowTalking, showsOne, titleOf } from '../../lib/chats.svelte.js';
  import { inOneLine } from '../../lib/home.svelte.js';
  import { atWork as works } from '../../lib/lifecycle.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';
  import Conversation from './Conversation.svelte';
  import Face from './Face.svelte';

  let { sessions = [], list: alone = false, one: named = undefined, onopen = (name) => { choose(name); if (name) aloud.opens(name); }, onwork = () => {}, room = '', corner = null } = $props();
  const t = w.chat, id = $props.id();
  let wide = $state(1000);
  const narrow = $derived(alone || wide < 640);
  const list = $derived(chats());
  const above = $derived((list || []).find((c) => c.itself)); // Agenity itself
  const by = $derived(new Map(sessions.map((s) => [s.name, s])));
  const groups = $derived([...(above ? [{ team: '', of: [above] }] : []), ...byProject(list)]);

  const last = $derived(nowTalking()), only = $derived(list?.length === 1);
  const asked = $derived(named === undefined ? showsOne() : !!chatOf(named));
  const one = $derived(!alone && !!last && (!narrow || asked || only));
  const now = $derived((one && chatOf(named)) || last);

  function when(at) {
    const then = new Date(at), days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(then).setHours(0, 0, 0, 0)) / 864e5);
    return days === 0 ? then.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : days === 1 ? t.yesterday
      : days < 7 ? then.toLocaleDateString([], { weekday: 'short' }) : then.toLocaleDateString([], { day: 'numeric', month: 'short' });
  }
  const helpers = $derived(helpersOf(now, list, sessions));
  const plain = (text) => inOneLine(text.replace(/[*|]+/g, ' '));
</script>

<div class="chat" bind:clientWidth={wide} data-testid="chat">
  {#if !narrow || !one}
    <nav aria-label={t.yours} class:alone={narrow}>
      <h1>{w.frame.talk}</h1>
      {#if !one}{@render corner?.()}{/if}
      {#each groups as p, i (p.of[0].itself ? 'itself' : `in ${p.team}`)}
        {#if !p.of[0].itself}<h2 id={`${id}-${i}`}>{projectName(p.team)}</h2>{/if}
        <ul aria-labelledby={p.of[0].itself ? undefined : `${id}-${i}`}>
          {#each p.of as c (c.name)}
            {@const s = by.get(c.name)}
            <li>
              <button type="button" aria-current={(alone || !narrow) && now === c ? 'true' : undefined} onclick={() => onopen(c.name)} data-testid="chat-row">
                <Face chat={c} />
                <span class="text">
                  <span class="top"><strong>{titleOf(c)}</strong>{#if c.last}<time datetime={c.last.at}>{when(c.last.at)}</time>{/if}</span>
                  <span class="top">
                    <span class="last">{#if c.itself ? c.state === 'works' && c.last : c.state === 'works' || works(s)}{c.itself ? t.writing : t.working}{:else if c.state === 'off' || c.state === 'ended'}{t.cannot}{:else if c.last}{c.last.by_person ? `${c.last.by || t.you}: ` : ''}{plain(c.last.text)}{:else}{c.itself ? t.aboutAll : t.noMessages}{/if}</span>
                    {#if c.unread && !((one || alone) && now === c)}<b aria-label={t.fresh(c.unread)}>{c.unread > 99 ? '99+' : c.unread}</b>{/if}
                  </span>
                </span>
              </button>
            </li>
          {/each}
        </ul>
      {/each}
      {#if room && sessions.length}<a class="room" href={room}><b>{w.frame.room}</b><span>{w.frame.roomWhy}</span></a>{/if}
    </nav>
  {/if}
  {#if one}
    {#key now.name}<Conversation chat={now} session={by.get(now.name)} {helpers} back={narrow && list.length > 1} corner={narrow && list.length > 1 ? null : corner} onback={() => onopen('')} {onwork} />{/key}
  {/if}
</div>

<style>
  .chat { display: grid; grid-template-columns: minmax(0, auto) minmax(0, 1fr); height: 100%; min-height: 0; background: var(--ground); }
  .chat > :global(.conversation) { grid-column: 2; }
  nav { position: relative; box-sizing: border-box; width: 19.5rem; min-height: 0; overflow-y: auto; padding: 0 0 var(--s5); border-inline-end: 1px solid var(--line); }
  nav.alone { width: 100vw; max-width: 100%; grid-column: 1 / -1; border: 0; }
  h1 { display: flex; align-items: center; min-height: 60px; margin: 0; padding: 0 var(--side); font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  h2 { margin: var(--s4) var(--side) 2px; font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  ul { list-style: none; margin: 0; padding: 0; }
  button { display: flex; align-items: center; gap: var(--s3); width: 100%; min-height: 64px; padding: var(--s2) var(--side); border: 0; background: transparent; color: inherit; font: inherit; text-align: start; cursor: pointer; }
  @media (hover: hover) { button:hover { background: var(--tint); } }
  button[aria-current] { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  button:focus-visible { outline: 3px solid var(--ink); outline-offset: -3px; }
  .text { flex: 1; min-width: 0; display: grid; gap: 0.12rem; }
  .top { display: flex; align-items: center; gap: 0.5rem; min-width: 0; }
  strong, .last { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  strong { font-weight: var(--w-strong); }
  .last { font-size: var(--small); color: var(--soft); }
  time { flex: 0 0 auto; font-size: var(--small); color: var(--soft); }
  .room { display: grid; margin: var(--s4) var(--side) 0; padding: var(--s3) 0; min-height: 44px; border-top: 1px solid var(--line); color: var(--ink); text-decoration: none; }
  .room b { padding: 0; text-align: start; color: inherit; background: none; font-size: var(--text); font-weight: var(--w-strong); }
  .room span { color: var(--soft); font-size: var(--small); }
  .room:hover b { text-decoration: underline; text-underline-offset: 3px; }
  b { flex: 0 0 auto; min-width: 20px; box-sizing: border-box; padding: 0 0.4rem; line-height: 20px; border-radius: 10px; text-align: center; font-size: var(--tiny); font-weight: var(--w-strong); color: var(--ground); background: var(--ink); }
</style>
