<!--
  LeadStart: work begins with a sentence. The person writes what they want, and below it stands what becomes of that: a small task, which Agenity itself
  does in its chat, a ticket in the project, a new project, or a routine (docs/adr/0083). lib/sentence.js takes it from the words, and a tap says it better.

  Work in a project goes to one agent, the lead. It asks, and starts others when the work needs them (docs/adr/0013, 0014). Without agents this stands in
  place of the empty panes; later the button in the top bar opens it.

  What the lead runs on, its account and the project have defaults. A person sees them in two
  lines and can change them. The project is the one that the page is about, never another one; while there
  is none, the one of their last work. It is a repository on one of the Git accounts, or a new one that is
  made there when the message is sent.

  When a lead works on that repository already, the wish is a ticket there at once and goes to it as one more message, and nothing new begins. Where no
  ticket can be made it is the message alone. A second project on the same repository exists only when the person says so.

  The words stay until they are sent, also when this is closed. Without a line they wait: a lead that is there gets them as a
  message that waits in its chat, and work that has to begin first does so when the line is back, as long as this is open.

  Props:
    sessions              as the workspace told them last
    onstarted(name, team) the lead runs and has the message
    inside                it lies on a sheet that has a name of its own
    onbring               they bring a project that runs already (Bring)
-->
<script>
  import Face from '../chat/Face.svelte';
  import RunsOn from './RunsOn.svelte';
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { EMPTY, leadOn, loadRegister } from '../../lib/register.js';
  import ProjectPicker from '../setup/ProjectPicker.svelte';
  import { ask, onSetupChanged } from '../../lib/setup.js';
  import { go, here, to } from '../../lib/here.svelte.js';
  import { AT_ONCE, free, startLead, takes, tellLead, there, trustFolder } from '../../lib/lead.js';
  import { haltAdvice } from '../../lib/agentHalt.js';
  import { calledOf, itself } from '../../lib/chats.svelte.js';
  import { ITSELF } from '../../lib/itself.svelte.js';
  import { becomes, nameIn, ticketOf, timesIn } from '../../lib/sentence.js';
  import { newTicket } from '../../lib/board.svelte.js';
  import { goesAlong, puts, staysHere } from '../../lib/loose.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { automations, readAutomations } from '../team/team.svelte.js';
  import NewAgent from '../team/NewAgent.svelte';
  import Switch from '../../parts/Switch.svelte';
  import { NO_ANSWER } from '../../lib/answer.js';
  import { isCut, line } from '../../lib/line.svelte.js';
  import { answeredAt, draft, idAt, sends } from '../../lib/written.svelte.js';
  import { EMBEDDED, agentsOn, choiceOf, pathOf, repositoriesOf } from '../../lib/git.js';
  import { project as standing, projectName } from '../../lib/project.svelte.js';
  import { onDestroy, onMount, untrack } from 'svelte';
  import { aloud, askWays, waysNow } from '../../lib/aloud.svelte.js';
  import { spokenLanguage } from '../../lib/talk.js';
  import { listenerSays } from '../../lib/voice.js';
  import MicButton from './MicButton.svelte';
  import { w } from '../../words/index.js';

  let { sessions = [], onstarted = () => {}, inside = false, onbring = undefined } = $props();
  const b = w.begin.lead;

  const ME = 'lead';

  const HERE = 'begin', wish = draft(HERE);
  let field = $state(); // with a keyboard one writes at once
  onMount(() => { if (inside && matchMedia('(pointer: fine)').matches) field.focus(); });
  let register = $state(EMPTY);
  let registerError = $state('');
  let read = $state(false);
  async function readRegister() {
    try { register = await loadRegister(); read = true; registerError = ''; } catch (e) { registerError = e?.message || String(e); }
  }
  $effect(() => { readRegister(); });

  let program = $state('');
  let model = $state('');
  let account = $state('');
  let runs = $state(false); // it can start with them
  let settled = $state(false);

  let git = $state(null);     // the accounts, as the setup says them
  let recent = $state([]);    // the projects of earlier work, the last one first
  let old = $state(null);     // the project that is there already, as ProjectPicker says one
  let fresh = $state(null);   // the new one
  let picks = $state(false);
  let gitError = $state('');
  async function readGit() {
    try {
      const [setup, earlier] = await Promise.all([ask('/setup'), ask('/repositories')]);
      git = setup.git;
      const on = (id) => git.accounts.find((a) => a.id === id);
      recent = (earlier.projects || []).filter((p) => on(p.account)).map((p) => {
        const full_name = pathOf(p.address);
        return { account: p.account, on: on(p.account).name, full_name, name: full_name.split('/').at(-1), clone_url: p.address };
      });
      const its = standing.first, there = standing.now ? its && choiceOf(its.repo_url || its.github_url, recent, git.accounts) : recent[0] && { ...recent[0] };
      if (!old || !on(old.account)) old = there || null;
      if (!fresh || !on(fresh.account)) fresh = { create: true, account: git.default, name: nameOfThese(), private: true };
      gitError = '';
    } catch (e) { gitError = e?.message || String(e); }
  }
  onMount(() => { readGit(); return onSetupChanged(() => { readGit(); readRegister(); }); });

  // What becomes of it: what the person has said, else what the words say, else a ticket where there is a project, and a project where there is none.
  let own = $state(goesAlong() ? 'project' : '');
  const can = $derived(['task', 'ticket', 'project', 'routine'].filter((one) => ({ task: !!itself(), ticket: !!old, project: true, routine: standing.all.some((p) => p !== 'default') })[one]));
  const kind = $derived([own, becomes(wish.value, !!here.project), 'ticket'].find((one) => can.includes(one)) ?? 'project');
  const begins = $derived(kind === 'ticket' || kind === 'project'); // for the others nobody has to know which project it is, nor who leads it
  const project = $derived(kind === 'project' ? fresh : old ?? fresh);
  function picked(p) { if (p.create) fresh = p; else old = p; own = p.create ? 'project' : 'ticket'; }

  // A phone begins a line with a capital letter, and people write spaces.
  const asName = (typed) => typed.trim().toLowerCase().replace(/[\s_]+/g, '-');
  const NAME = /^[a-z0-9][a-z0-9-]{2,39}$/;
  const newName = $derived(asName(project?.name || '') || nameFor(wish.value));
  const named = $derived(!!project && (!project.create || NAME.test(newName)));
  // What belongs to no project can go along (Library, Without a project). It moves when there is a project that it can lie in.
  const nameOfThese = () => { const name = asName(goesAlong()?.name || ''); return NAME.test(name) ? name : ''; };
  onDestroy(staysHere);
  async function bringsAlong(team) {
    const these = goesAlong()?.things;
    staysHere();
    if (these) try { await puts(these, { project: team }); } catch (e) { flash(w.loose.notAlong(e.message), { stays: true }); }
  }

  // Who has the project already. Several leads can be there: that of the project where one is goes first, then one that runs.
  const leadsOn = (all) => agentsOn(project, all).filter((s) => s.plan)
    .sort((a, b) => ((b.team === standing.now) - (a.team === standing.now)) || ((takes(a) === 'starts') - (takes(b) === 'starts')));
  const leads = $derived(leadsOn(sessions));
  let who = $state('');        // the one that the person took of several
  let second = $state(false);  // they want one more project on the same repository
  let asks = $state(false);
  const which = $derived(project && !project.create ? `${project.account} ${project.full_name}` : '');
  $effect(() => { which; untrack(() => { who = ''; second = asks = false; }); }); // it was about that project, not about the next one
  const nameOf = (s) => (w.home.agent(s.name, true) === s.name ? s.name : ''); // "lead-2" is no name that a person gave
  const goesTo = $derived(second ? undefined : leads.find((s) => s.name === who) || leads[0]);
  const ready = $derived(!!wish.value.trim() && (!begins || !!goesTo || (runs && named)));

  const mine = $derived(sessions.filter((s) => s.plan && s !== goesTo && (!here.project || s.team === here.project)).sort((a, b) => (b.team === standing.now) - (a.team === standing.now)));

  // The name of the new folder and of the team, out of the first words that say something.
  const EMPTY_WORDS = new Set('a an and are as at be can could do for from help i in is it me my of on our please so some that the this to us want we with would you your build create make need new'.split(' '));
  function nameFor(text) {
    const words = text.toLowerCase().normalize('NFKD').replace(/[^a-z0-9\s-]/g, '').split(/[\s-]+/).filter((w) => w && !EMPTY_WORDS.has(w));
    let name = '';
    for (const w of words) {
      if (name && name.length + w.length > 27) break;
      name = (name ? `${name}-${w}` : w).slice(0, 28);
    }
    return name.length < 3 || !/^[a-z]/.test(name) ? 'work' : name;
  }

  let busy = $state(false);
  let error = $state('');
  let trust = $state(''); // the folder whose settings the person has to allow first
  let anyway = $state(false); // what goes out when the person starts it all the same, false when they cannot

  // Who is quicker than the page: what is sent before the accounts and the project are known
  // goes out as soon as they are.
  let waits = $state(false);
  const looks = $derived(begins && !gitError && (!project || (!goesTo && !registerError && (!read || (!!leadOn(register) && !settled)))));
  $effect(() => {
    if (!waits || (looks && !ready)) return;
    waits = false;
    untrack(start); // without an account it does nothing, and the form asks for one
  });

  let held = $state(false); // nobody answered: it goes out when the line is back
  $effect(() => { if (held && !line.cut && ready && !busy && !writes) untrack(start); });
  const isSent = () => { wish.value = ''; answeredAt(HERE); };

  /** The wish as its lead hears it: with the number of the ticket that it is now. A second try makes no second ticket. */
  let made = { of: '', body: '' };
  async function asTicket(lead, words) {
    const of = `${lead.name} ${words}`;
    if (made.of === of) return made.body;
    try {
      const { number, error: lacks } = await newTicket(lead.repo_url || lead.github_url, ticketOf(words));
      made = { of, body: b.ticket(number, words) };
      flash(lacks || b.isTicket(number), { stays: !!lacks });
    } catch (e) {
      if (e.message === NO_ANSWER) throw e;
      made = { of, body: words };
      flash(b.noTicket(e.message), { stays: true });
    }
    return made.body;
  }

  /** It comes back: the form of a routine opens over this with what the words say, and they are gone from here when there is one. */
  let routine = $state(null);
  async function asRoutine(words) {
    busy = true; error = '';
    await readAutomations(); // what the form lets one choose
    busy = false;
    if (automations.trouble) { error = automations.trouble; return; }
    routine = { ...timesIn(words), does: words, name: nameIn(words) };
  }
  function hasRoutine(id) {
    routine = null;
    if (!id) return;
    isSent();
    go(to('agents', 'steps', id, {}));
  }

  async function start(all = {}) {
    if (!ready && looks && wish.value.trim()) waits = true;
    if (!ready || busy || writes) return;
    held = false;
    if (!begins) {
      const words = wish.value.trim(), spoken = !!ear;
      quiet();
      if (kind === 'routine') return asRoutine(words);
      sends({ to: ITSELF, body: words }, idAt(HERE, words));
      isSent();
      if (spoken) aloud.start(ITSELF, [], ITSELF);
      return onstarted(ITSELF, '');
    }
    busy = true;
    error = trust = '';
    anyway = false;
    const spoke = !!ear;
    quiet();
    const words = wish.value.trim(), id = idAt(HERE, words); // a second try is the same wish
    try {
      const { sessions: now, names, used } = await there(AT_ONCE); // what the page knows can be seconds old
      const has = second ? [] : leadsOn(now), lead = goesTo ? has.find((s) => s.name === goesTo.name) : has[0];
      if (goesTo && !lead) throw new Error(b.gone(nameOf(goesTo)));
      if (lead) {
        await tellLead(lead, await asTicket(lead, words), { anyway: all.anyway, id });
        isSent();
        await bringsAlong(lead.team);
        if (spoke) aloud.start(lead.name, [], b.leadSpoken(lead.team));
        return onstarted(lead.name, lead.team);
      }
      if (project.create) fresh = await make(used); // a second try goes on in it
      // Agents without a lead get one. Nobody meant a second project.
      const team = (!second && agentsOn(project, now).find((s) => s.team && s.team !== 'default')?.team) || free(nameFor(project.name), used);
      const name = free(ME, (n) => names.includes(n));
      await startLead({ name, team, goal: words, said: id, project, program, model, account, anyway: all.anyway });
      isSent();
      await bringsAlong(team);
      if (spoke) aloud.start(name, [], b.leadSpoken(team)); // the conversation goes on as it began
      onstarted(name, team);
    } catch (e) {
      if (e?.message === NO_ANSWER && await isCut()) {
        if (!goesTo || takes(goesTo) === 'starts') { held = true; return; }
        sends({ to: goesTo.name, body: made.of === `${goesTo.name} ${words}` ? made.body : words }, id);
        isSent();
        return onstarted(goesTo.name, goesTo.team);
      }
      if (e?.status < 500) answeredAt(HERE);
      error = e?.message || String(e);
      trust = e?.trust || '';
      anyway = e?.anyway || false;
    } finally {
      busy = false;
    }
  }

  /** The new project as a repository. A name that the person wrote is taken as it is; one that
      the page made up gets a number when it is taken. */
  async function make(used) {
    const { account, name: typed, private: closed } = project;
    const on = git.accounts.find((a) => a.id === account).name;
    if (account === EMBEDDED) { // it is made there when the lead starts
      const names = (await repositoriesOf({ id: account, name: on })).map((p) => p.name);
      if (typed.trim() && names.includes(newName)) throw new Error(b.isTaken(newName));
      const name = typed.trim() ? newName : free(newName, (n) => names.includes(n) || used(n));
      return { account, on, name, full_name: name, clone_url: '' };
    }
    for (let n = 1; ; n++) {
      const name = n === 1 ? newName : `${newName}-${n}`;
      try {
        const { repo } = await ask('/repositories', 'POST', { account, name, private: closed });
        return { account, on, name, full_name: repo.full_name, clone_url: repo.clone_url };
      } catch (e) {
        if (git.accounts.find((a) => a.id === account).app) picks = true; // it says where the project is made
        if (e.status !== 409 || typed.trim() || n > 8) throw e;
      }
    }
  }

  async function allow() {
    try { await trustFolder(trust); } catch (e) { error = e.message; return; }
    return start();
  }

  // Speaking instead of typing. The words stand in the field, and the person sends them.
  let ear = $state(null);
  let hearing = $state(''); // what the service of this installation does with the sound: listens, hears or writes
  let listener = $state('');
  let deafWhy = $state('');
  const ways = $derived(waysNow());
  onMount(() => { askWays(); });
  const canSpeak = $derived(!!ways?.canListen(spokenLanguage().now));
  function speak() {
    if (ear) return quiet();
    let typed = wish.value.trim();
    const write = (words) => { held = false; wish.value = [typed, words].filter(Boolean).join(' '); };
    deafWhy = hearing = '';
    ways.ready();
    ear = ways.listen({ language: spokenLanguage().now, onWords: write, onSaid: (words) => { write(words); typed = wish.value; deafWhy = ''; }, onListener: (name) => { listener = name; }, onState: (s) => { hearing = s; }, onNote: (words) => { hearing = ''; deafWhy = words; }, onQuiet: () => { ear = null; }, onTrouble: (why) => { ear = null; deafWhy = why; } });
  }
  const writes = $derived(!!ear && (hearing === 'hears' || hearing === 'writes')); // words are still to come
  function quiet() { ear?.(); ear = null; }
  onDestroy(quiet);

  function onkeydown(e) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); start(); }
  }
</script>

<section class="start" class:inside aria-labelledby="ws-start-title" data-testid="ws-start">
  <svelte:element this={inside ? 'h3' : 'h1'} id="ws-start-title">{b.ask}</svelte:element>

  <div class="say">
    <textarea bind:this={field} rows="4" aria-labelledby="ws-start-title" bind:value={wish.value} oninput={() => (held = false)} {onkeydown} disabled={busy || waits} placeholder={b.example}></textarea>
    {#if canSpeak}<MicButton label={ear ? b.stopListening : b.speak} pressed={!!ear} onclick={speak} disabled={busy} />{/if}
  </div>
  {#if canSpeak}<p class="tells" role="status">{deafWhy} {#if ear}{hearing === 'hears' ? b.hears : hearing === 'writes' ? b.writes : b.listens} {listenerSays(listener)}{/if}</p>{/if}

  {#if project || gitError}
    {#if can.length > 1}<div class="becomes"><Switch quiet label={b.becomes} options={can.map((id) => ({ id, label: b.kinds[id] }))} value={kind} disabled={busy || waits} onchange={(id) => { own = id; picks = false; held = false; }} data-testid="becomes" /></div>{/if}
    <p class="why" role="status" data-testid="as">{kind === 'task' ? b.asTask : kind === 'routine' ? b.asRoutine(timesIn(wish.value)) : kind === 'ticket' && goesTo ? b.asTicket(w.parts.kinds[ticketOf(wish.value).kind]) : b.why}</p>
  {/if}

  {#if !begins}
    <!-- It is for no project, or its form asks for which one. -->
  {:else if gitError}
    <p class="bad" role="alert">{b.gitUnknown(gitError)} <Button quiet onclick={readGit}>{w.parts.tryAgain}</Button></p>
  {:else if project}
    <p class="project">
      <span>{#if project.create}
        {#if wish.value.trim() || project.name}{b.newProject}, <b>{newName}</b>,{:else}{b.newProject}{/if} {b.onAccount(git.accounts.find((a) => a.id === project.account)?.name)}.
      {:else}
        {b.project} <b>{project.full_name}</b>{git.accounts.length > 1 ? ` ${b.onAccount(project.on)}` : ''}.
      {/if}</span>
      <Button quiet aria-expanded={picks} label={picks ? b.doneProject : b.changeProject} onclick={() => (picks = !picks)} disabled={busy}>{picks ? w.begin.done : w.begin.change}</Button>
    </p>
    {#if !named}<p class="bad" role="status">{b.nameFault}</p>{/if}
    {#if goesAlong()}<p class="goes" data-testid="along"><span>{w.loose.along(goesAlong().things.length)}</span><Button quiet onclick={() => { staysHere(); field.focus(); }} disabled={busy}>{w.loose.leave}</Button></p>{/if}
    {#if picks}<ProjectPicker {git} {recent} bind:choice={() => project, picked} suggested={nameFor(wish.value)} onaccounts={readGit} />{/if}
  {/if}

  {#if begins && leads.length}
    <p class="goes" data-testid="goes-to">
      <span role="status">{goesTo ? b.goesTo(nameOf(goesTo), goesTo.team) : b.second(leads[0].team)}
        {goesTo && (haltAdvice(goesTo, calledOf) || { starts: b.startsAgain(nameOf(goesTo)), later: b.readsLater(nameOf(goesTo)) }[takes(goesTo)] || '')}</span>
      <Button quiet aria-expanded={asks} label={asks ? b.doneWho : b.changeWho} onclick={() => (asks = !asks)} disabled={busy}>{asks ? w.begin.done : w.begin.change}</Button>
    </p>
    {#if asks}
      <fieldset class="setup who">
        <legend>{b.who}</legend>
        {#each leads as s (s.name)}
          <label class="tick"><input type="radio" name="who" checked={s === goesTo} onchange={() => { who = s.name; second = false; }} disabled={busy} /> <b>{b.leadOf(nameOf(s), s.team)}</b></label>
        {/each}
        <label class="tick"><input type="radio" name="who" checked={second} onchange={() => { second = true; }} disabled={busy} /> <span><b>{b.asSecond}</b><small>{b.whatSecond(leads[0].team)}</small></span></label>
      </fieldset>
    {/if}
  {/if}
  {#if goesTo || !begins}
    <!-- What it runs on is settled. -->
  {:else if registerError}
    <p class="bad" role="alert">{w.begin.notSaid(registerError)} <Button quiet onclick={readRegister}>{w.parts.tryAgain}</Button></p>
  {:else}
    <RunsOn chooses who={ME} says={b.is} what={b.what} {register} {readRegister} bind:program bind:model bind:account bind:ready={runs} bind:settled />
  {/if}

  {#if held || (waits && line.cut)}
    <p class="tells" role="status" data-testid="held">{b.held} <Button quiet onclick={() => (held = waits = false)}>{b.notYet}</Button></p>
  {/if}
  {#if error}
    <p class="bad" role="alert">{error}{#if trust} <Button quiet onclick={allow} disabled={busy}>{w.begin.trust}</Button>{/if}{#if anyway} <Button quiet onclick={() => start({ anyway })} disabled={busy}>{w.begin.anyway}</Button>{/if}</p>
  {/if}
  <div class="go"><Button full onclick={() => start()} disabled={!ready || writes} busy={busy || waits}>{kind === 'routine' ? b.further : busy || waits ? (goesTo ? b.sending : b.starting) : b.send}</Button></div>

  {#if onbring}<Rows label={w.bring.offer}><Row title={w.bring.offer} more={w.bring.offerWhy} onclick={onbring} data-testid="bring-offer" /></Rows>{/if}

  {#if mine.length}
    <svelte:element this={inside ? 'h4' : 'h2'}>{b.orGoOn}</svelte:element>
    <Rows label={b.orGoOn}>
      {#each mine as s (s.name)}<Row title={b.goOn(nameOf(s), projectName(s.team))} onclick={() => onstarted(s.name, s.team)}>{#snippet lead()}<Face chat={{ ...s, lead: true }} size={32} />{/snippet}</Row>{/each}
    </Rows>
  {/if}
  {#if routine}<NewAgent kind="scheduled" project={here.project} from={routine} onclose={hasRoutine} />{/if}
</section>

<style>
  .start { box-sizing: border-box; width: 100%; max-width: 44rem; margin: 0 auto; padding: var(--s5) var(--side, 0px) var(--s6); }
  .inside { padding: 0; }
  h1 { font-size: var(--title); }
  h2, h4 { margin: var(--s5) 0 var(--s1); font-size: 1rem; }
  #ws-start-title { margin-bottom: var(--s3); }
  .becomes { margin-top: var(--s3); }
  .why { margin: var(--s2) 0 0; color: var(--soft); }
  /* The microphone lies in the corner of the field. */
  .say { position: relative; }
  textarea { display: block; width: 100%; padding: var(--s3); border: var(--size-stroke) solid var(--ink); border-radius: 0; resize: vertical; background: var(--ground); color: var(--ink); font-size: max(1rem, 16px); line-height: 1.45; }
  .say:has(:global(.mic)) textarea { padding-inline-end: 54px; }
  .say > :global(.mic) { position: absolute; inset-block-end: 5px; inset-inline-end: 5px; }
  textarea::placeholder { color: var(--soft); opacity: 1; }
  textarea:focus-visible { outline: var(--size-ring) solid var(--ink); outline-offset: 0; }
  .tells { min-height: 1.45em; margin: var(--s1) 0 0; color: var(--soft); font-size: var(--small); }
  .project, .goes { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); min-height: 52px; margin-top: var(--s2); }
  .project span, .goes span { min-width: 0; overflow-wrap: anywhere; }
  .project > :global(.button), .goes > :global(.button) { flex: 0 0 auto; margin: 0; }
  .who { min-width: 0; margin: var(--s1) 0 var(--s4); padding: var(--s4); border: 0; background: var(--tint); }
  .who legend { float: inline-start; width: 100%; padding: 0; margin-bottom: var(--s2); font-weight: var(--w-strong); }
  .who legend + label { clear: both; }
  .who small { display: block; color: var(--soft); }
  .bad { margin: var(--s2) 0; color: var(--red); font-weight: var(--w-strong); }
  .bad :global(.button) { color: var(--ink); }
  .go { margin-top: var(--s3); }
  @media (max-width: 759px) { .go > :global(.button) { width: 100%; } }
</style>
