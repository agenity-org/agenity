<!--
  Agents: whoever works for this person, on one page (docs/adr/0078). In the middle stands the conversation with one of them, or its terminal, or what it
  did, made and wrote down; at the right everybody else. Without somebody in the address the chat is the one with whom they spoke last, and the
  terminals are all of them as tiles. A phone shows the middle alone, and the list opens from the name in the head.

    project   '' for all of them
    tab       chat, terminal, steps, results, record; room, the Team room; list, all of them in full, or those of a state that has a view of its own
    id        who it is, by name or ID; in the Team room the number of a ticket
    onwork    begins new work
-->
<script>
  import { untrack } from 'svelte';
  import Icon from '../Icon.svelte';
  import Conversation from '../chat/Conversation.svelte';
  import Everybody from '../team/Agents.svelte';
  import Automations from '../team/Automations.svelte';
  import Finished from '../team/Finished.svelte';
  import NewAgent from '../team/NewAgent.svelte';
  import One from '../team/One.svelte';
  import OneAutomation from '../team/OneAutomation.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Page from '../../parts/Page.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { helpersOf } from '../../lib/agent.js';
  import { aloud } from '../../lib/aloud.svelte.js';
  import { calledOf, chatOf, chats, choose, nowTalking } from '../../lib/chats.svelte.js';
  import { followCrew } from '../../lib/crew.svelte.js';
  import { aboutOne, offers } from '../../lib/filter.svelte.js';
  import { go, here, sift, stays, to } from '../../lib/here.svelte.js';
  import { live, onAgents } from '../../lib/live.svelte.js';
  import { pauseOf, pausedSince, pauses } from '../../lib/pause.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import { showAgent } from '../../frame/does.svelte.js';
  import Later from '../../frame/Later.svelte';
  import { w } from '../../words/index.js';
  import { automations, followAutomations, tabOf } from '../team/team.svelte.js';
  import AgentList from './AgentList.svelte';
  import Room from './Room.svelte';
  import { OVER, STATES, countsOf, viewsOf, whoIs } from './who.svelte.js';

  let { project = '', tab = 'chat', id = '', onwork = () => {} } = $props();
  const t = w.agents, f = w.frame;
  $effect(followCrew);
  $effect(() => followAutomations(project));

  // ---- who stands in the middle ----
  const talk = $derived(tab === 'chat' ? chatOf(id) || nowTalking() : null);
  const who = $derived(tab === 'room' || tab === 'list' ? null : whoIs(talk?.name ?? id));
  // One that ends while somebody looks at it stays there: what it did stands under its ID.
  const ids = new Map();
  const whose = $derived.by(() => { if (who?.session) ids.set(id, who.id); return ids.get(id) || who?.id || id; });
  const key = $derived(who ? who.name || who.id : ''), called = $derived(!who ? '' : who.of?.name ?? (who.name ? calledOf(who.name, true) : ''));
  $effect(() => { if (here.place === 'agents' && tab === 'chat' && id) choose(id); });
  // Its name changes when a person gives it another one, or a lead hands over: the address goes with it.
  $effect(() => onAgents(({ renamed }) => { if (tab !== 'chat' && renamed.has(id)) go(to('agents', tab, renamed.get(id)), { replace: true }); }));
  const helpers = $derived(talk ? helpersOf(talk, chats(), live.shown) : []);

  // ---- the filter ----
  aboutOne(() => tab === 'room');
  const state = $derived(STATES.includes(here.asks.state) ? here.asks.state : '');
  const counts = $derived(countsOf(project));
  offers(() => (tab === 'room' ? [] : [{ id: 'state', label: t.state, every: t.every, first: true, options: STATES.map((is) => ({ id: is, label: t.states[is], count: counts[is] })), onchange: chooses }]));
  const chooses = (is) => { if (OVER.includes(is) && tab !== 'list') go(to('agents', 'list', '', { state: is })); else sift({ state: is }); };
  // An address that somebody has written: what has a view of its own is shown there.
  $effect(() => { if (here.place === 'agents' && !['list', 'room'].includes(tab) && !id && OVER.includes(state)) untrack(() => chooses(state)); });

  // ---- the head ----
  const link = (view) => to('agents', tab === 'room' && view === 'chat' ? 'room' : view, view === 'terminal' ? '' : key, OVER.includes(state) ? {} : undefined); // the terminals begin as all of them
  const tabs = $derived(viewsOf(who).map((view) => ({ id: view, label: t.tabs[view], href: link(view) })));
  let makes = $state(null); // { kind, of }
  function made(is) { makes = null; const it = is && automations.one(is); if (it) go(to('agents', 'steps', it.id, {})); }

  // ---- the pause of the project ----
  const paused = $derived(pauseOf(project));
  let turning = $state(false);
  async function turnsPause() {
    const on = !paused;
    turning = true;
    try { await pauses(project, on); flash((on ? t.isPaused : t.goesOn)(projectName(project))); } catch (e) { flash(e.message); }
    turning = false;
  }

  // ---- the list ----
  const KEY = 'ws-agents-list';
  let fold = $state((() => { try { return localStorage.getItem(KEY) || ''; } catch { return ''; } })()), opens = $state(false);
  const folded = $derived(fold ? fold === 'folded' : !size.beside);
  function turns() { fold = folded ? 'open' : 'folded'; try { localStorage.setItem(KEY, fold); } catch { /* it holds until the page is loaded again */ } }
  const aside = $derived(size.rail && !live.none && tab !== 'list' && !(tab === 'terminal' && !id));
  const list = $derived({ project, state: OVER.includes(state) ? '' : state, tab: tab === 'terminal' && !id ? 'tiles' : tab, now: tab === 'room' ? 'room' : key });
  const picks = (name) => { opens = false; if (tab === 'chat' && name !== 'room' && name) aloud.opens(name); };
</script>

{#snippet name()}<button type="button" class="whom" aria-haspopup="dialog" aria-label={t.choose(tab === 'room' ? f.room : called || f.agents)} onclick={() => (opens = true)}><span>{tab === 'room' ? f.room : called || f.agents}</span><Icon name="down" size={20} /></button>{/snippet}
{#snippet says()}{paused ? t.goOn : t.pause}{/snippet}
{#snippet actions()}
  {#if mayIn(project, 'work.order')}
    {#if project && live.teams.some((one) => one.name === project)}<Button sign={paused ? 'begin' : 'pause'} label={(paused ? t.goOnOf : t.pauseOf)(projectName(project))} busy={turning} onclick={turnsPause} data-testid="pause" children={paused || size.rail ? says : undefined} />{/if}
    <Button full sign="plus" label={t.new} onclick={() => (makes = { kind: OVER.includes(state) && state !== 'finished' ? state : '' })}>{size.beside ? t.new : t.newShort}</Button>
  {/if}
{/snippet}
{#snippet files()}<Later is="work" view="files" name={who.name} session={who.session} />{/snippet}
{#snippet about()}<Later is="work" view="about" name={who.name} session={who.session} />{/snippet}

<Page title={f.agents} name={size.rail ? undefined : name} says={paused && size.rail ? pausedSince(paused) : ''} {tabs} tab={tab === 'room' ? 'chat' : tab} {actions} fits wide flush data-testid="agents">
  <div class="agents" class:aside class:folded>
    <div class="middle" data-testid={tab === 'chat' ? 'chat' : undefined}>
      {#if tab === 'room'}<Room only={Number(id) || 0} />
      {:else if tab === 'list'}
        <div class="scrolls" {@attach stays(`agents ${state}`)}>
          {#if state === 'finished'}<Finished {project} />
          {:else if OVER.includes(state)}<Automations tab={state} />
          {:else}<Everybody {project} {state} {onwork} />{/if}
        </div>
      {:else if tab === 'chat'}
        {#if talk}{#key talk.name}<Conversation bare chat={talk} session={live.shown.find((s) => s.name === talk.name)} {helpers} onwork={showAgent} />{/key}
        {:else if chats()}<div class="scrolls"><Empty title={f.nobodyToTalk}>{#snippet action()}<Button full onclick={onwork}>{f.newWork}</Button>{/snippet}</Empty></div>{/if}
      {:else if tab === 'terminal'}<Later is="work" view={id ? 'terminal' : 'tiles'} name={who?.name || id} session={who?.session} {project} {state} />
      {:else if !id}<div class="scrolls"><Empty title={w.team.one.gone}>{w.team.one.goneWhy}</Empty></div>
      {:else if who.kind === 'auto'}<div class="scrolls"><div class="reads"><OneAutomation of={who.of} onedit={() => (makes = { of: who.of })} onclose={() => go(to('agents', 'list', '', { state: tabOf(who.of) }))} /></div></div>
      {:else if who.kind === 'itself'}<div class="scrolls"><div class="reads">{@render about()}</div></div>
      {:else}<div class="scrolls" {@attach stays(`agents ${tab} ${key}`)}><div class="reads"><One id={whose} view={tab} {files} {about} /></div></div>{/if}
    </div>
    {#if aside}<AgentList {...list} {folded} onfold={turns} onpick={picks} />{/if}
  </div>
</Page>
{#if opens}<Sheet title={t.list} onclose={() => (opens = false)}><AgentList {...list} onpick={picks} /></Sheet>{/if}
{#if makes}<NewAgent {...makes} {project} onclose={made} />{/if}

<style>
  .agents { display: grid; grid-template-columns: minmax(0, 1fr); height: 100%; min-height: 0; }
  .aside { grid-template-columns: minmax(0, 1fr) 285px; }
  .aside.folded { grid-template-columns: minmax(0, 1fr) 72px; }
  .aside > :global(.list) { border-inline-start: 1px solid var(--line); }
  .middle { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
  .middle > :global(*) { flex: 1; min-height: 0; }
  .scrolls { overflow-y: auto; padding: var(--s4) var(--side) var(--s6); }
  .reads { max-width: 60rem; margin-inline: auto; }
  .whom { display: inline-flex; align-items: center; gap: var(--s1); min-width: 0; max-width: 100%; min-height: 44px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: start; cursor: pointer; }
  .whom span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
