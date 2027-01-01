<!--
  Field: at the bottom of Home, Agents, Board and Library one can say what one wants (docs/adr/0064). At its beginning stands with whom one speaks:
  Agenity itself, or one of the agents. What one sends opens the conversation beside the page, and the page stays; on a phone it leads into the
  conversation. What was begun here goes on there: both keep the same words.

  On the pages where one sets something up it would only take room, a conversation and the Inbox have fields of their own, and the terminals of Side
  by side need the height, so it does not stand there.
-->
<script module>
  import { PLACES } from '../lib/address.js';
  import { here } from '../lib/here.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { nowTalking } from '../lib/chats.svelte.js';
  import { beside } from './leads.svelte.js';
  const WHERE = ['home', 'agents', 'board', 'library']; // by the names of the menu
  /** In Agents the conversation and the Team room have their own. A terminal on a phone has the keyboard and all of the height. */
  const ofAgents = () => ['chat', 'room'].includes(here.tab) || (!size.rail && here.tab === 'terminal' && !!here.under.part);
  /** Whether the page where one is has it. */
  export const hasField = () => !beside() && !!nowTalking() && WHERE.includes(PLACES[here.under.place].bar) && here.under.place !== 'watch' && !(here.under.place === 'agents' && ofAgents());
</script>

<script>
  import Icon from '../components/Icon.svelte';
  import Face from '../components/chat/Face.svelte';
  import TalkButtons from '../components/ws/TalkButtons.svelte';
  import Button from '../parts/Button.svelte';
  import Menu from '../parts/Menu.svelte';
  import ProjectMark from '../parts/ProjectMark.svelte';
  import SayBox from '../parts/SayBox.svelte';
  import { aloud } from '../lib/aloud.svelte.js';
  import { byProject, chats, choose, fullTitle, itself, titleOf, wholeTitle } from '../lib/chats.svelte.js';
  import { to } from '../lib/here.svelte.js';
  import { project, projectName } from '../lib/project.svelte.js';
  import { draft, sends } from '../lib/written.svelte.js';
  import { w } from '../words/index.js';
  import { showTalk } from './leads.svelte.js';

  const f = w.frame, chat = $derived(nowTalking());
  const typed = draft(() => `to ${chat?.name ?? ''}`), name = $derived(chat?.itself ? 'Agenity' : titleOf(chat));
  // Every project can have a Tech Lead: unless it is the one of the project at the top, it also says of which one.
  const of = $derived(!chat || chat.itself || chat.team === here.project || project.all.length < 2 ? '' : chat.team), called = $derived(of ? wholeTitle(chat) : name);
  let menu = $state.raw(null), box = $state();

  const pick = (c) => ({ label: c.itself ? 'Agenity' : titleOf(c), more: c.itself ? f.knowsAll : projectName(c.team), face: c, checked: c === chat, onpick: () => { choose(c.name); box?.focus(); } });
  const whom = $derived([...(itself() ? [pick(itself())] : []), ...byProject(chats() || []).flatMap((p) => p.of.filter((c) => !c.itself).map(pick))]);
  function send(body) {
    // Which question it answers nobody has asked them here, so the agent hears that it is not said.
    sends({ to: chat.name, body: body.trim(), answers: chat.open?.length ? null : [] });
    showTalk(chat.name);
  }
</script>

{#snippet voice()}<TalkButtons {chat} rows={null} />{/snippet}

<section class="field" aria-label={f.sayTo(chat.itself ? 'Agenity' : fullTitle(chat))} data-testid="field">
  <div class="in">
    {#each aloud.lines as l (l.text)}
      <p role="status" data-testid="talk-line">{l.text} {#if l.close}<Button quiet onclick={l.close}>{w.parts.close}</Button>{:else if l.voice}<Button quiet href={to('me', 'voice')}>{w.aloud.toVoice}</Button>{/if}</p>
    {/each}
    <div class="line">
      <button type="button" class="whom" aria-label={f.whom(called)} title={f.whom(called)} aria-haspopup="menu" onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); menu = { x: r.left, y: r.top }; }} data-testid="field-whom"><span>{name}{#if of}<small><ProjectMark name={of} />{projectName(of)}</small>{/if}</span><Icon name="down" size={16} /></button>
      <div class="box"><SayBox bind:value={typed.value} bind:element={box} label={f.sayTo(wholeTitle(chat))} placeholder={(aloud.agent === chat.name && aloud.says) || (size.rail ? f.say : f.sayShort)} testid="field"
        onsend={send} onstop={aloud.speaks ? () => aloud.quiet() : undefined} stopLabel={w.chat.stopReading} stopTitle={w.chat.stopReadingKey} voice={aloud.listens ? voice : undefined} /></div>
    </div>
  </div>
</section>
{#if menu}<Menu label={f.chooseWhom} items={whom} at={menu} onclose={() => (menu = null)}>{#snippet face(c)}<Face chat={c} size={28} />{/snippet}</Menu>{/if}

<style>
  .field { flex: 0 0 auto; padding: var(--s2) var(--side) var(--s3); }
  .in { max-width: 820px; margin-inline: auto; }
  p { margin-bottom: var(--s1); color: var(--soft); font-size: var(--small); }
  .line { display: flex; align-items: flex-end; gap: var(--s2); }
  .whom { flex: 0 0 auto; display: inline-flex; align-items: center; gap: 6px; box-sizing: border-box; max-width: 11rem; min-height: 52px; padding: 0 14px; border: 1px solid var(--line); border-radius: 26px; background: var(--tint); color: var(--ink); font: inherit; font-weight: var(--w-strong); cursor: pointer; }
  .whom span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .whom small { display: flex; align-items: center; gap: 5px; overflow: hidden; text-overflow: ellipsis; font-size: var(--small); font-weight: var(--w-text, 400); color: var(--soft); text-align: start; }
  .whom small :global(.mark) { width: 9px; height: 9px; border-radius: 3px; }
  .box { flex: 1; min-width: 0; }
  @media (max-width: 719px) { .field { padding-block: var(--s1) var(--s2); } .line { gap: 6px; } .whom { max-width: 7.25rem; padding: 0 10px; font-size: var(--small); } }
</style>
