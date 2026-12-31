<!--
  WsSettings: More, and what a person sets. The list stands at the left and the section that the address names beside it; where there is
  room for one only, #/more is the list and #/settings/<section> has the whole width. What the agents do is seen elsewhere, not here.

    section   the one that the address names, '' for none
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Switch from '../../parts/Switch.svelte';
  import SetupModels from '../setup/SetupModels.svelte';
  import SetupGit from '../setup/SetupGit.svelte';
  import SetupPlaces from '../setup/SetupPlaces.svelte';
  import SetupVoice from '../setup/SetupVoice.svelte';
  import VoiceRows from './VoiceRows.svelte';
  import WsCosts from './WsCosts.svelte';
  import WsSkills from './WsSkills.svelte';
  import { STEPS, ask, setupChanged } from '../../lib/setup.js';
  import WsPeople from './WsPeople.svelte';
  import WsPhones from './WsPhones.svelte';
  import WsRoles from './WsRoles.svelte';
  import WsChecks from './WsChecks.svelte';
  import WsClusters from './WsClusters.svelte';
  import WsTeamText from './WsTeamText.svelte';
  import Icon from '../Icon.svelte';
  import Head from '../../frame/Head.svelte';
  import { leave, newWork } from '../../frame/does.svelte.js';
  import { lastAgent } from '../../frame/last.svelte.js';
  import { appearance, applyFont, applyLetters, applyTheme, toggleTheme } from '../../lib/appearance.svelte.js';
  import { stays, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { people, tellsApart } from '../../lib/people.svelte.js';
  import { size } from '../../lib/size.svelte.js';
  import { w } from '../../words/index.js';

  let { section: asked = '' } = $props();
  const f = w.frame, theme = $derived(appearance.theme), team = $derived(live.sessions.find((s) => s.name === lastAgent())?.team ?? '');

  const API = '/api/v1';
  const GROUPS = [
    { title: 'This browser', items: [
      { id: 'appearance', label: 'Appearance', icon: 'sun' },
      { id: 'voice', label: 'Voice', icon: 'wave' },
    ] },
    { title: 'What you have', items: [
      { id: 'accounts', label: 'Accounts', icon: 'person' },
      { id: 'phones', label: 'Phones', icon: 'phone' },
      { id: 'clusters', label: 'Clusters', icon: 'cluster' },
      { id: 'people', label: 'People', icon: 'agents' },
      { id: 'costs', label: 'Costs and limits', icon: 'costs' },
    ] },
    { title: 'Your agents', items: [
      { id: 'runtime', label: 'All agents', icon: 'agents' },
      { id: 'roles', label: 'Roles', icon: 'role' },
      { id: 'skills', label: 'Skills', icon: 'skill' },
      { id: 'rules', label: 'Project rules', icon: 'text' },
      { id: 'checks', label: 'Checks', icon: 'check' },
    ] },
    { title: '', items: [{ id: 'about', label: 'About', icon: 'info' }] },
  ];
  const has = (id) => id !== 'people' || tellsApart(); // where Agenity asks nobody who they are, there is no list of them
  const section = $derived(GROUPS.some((g) => g.items.some((s) => s.id === asked)) && (has(asked) || !people().how) ? asked : 'appearance');

  let voice = $state(); // the choice of a voice, which also keeps who listens

  // The parts of the setup that stand together; the voice has a section of its own.
  const PARTS = [SetupModels, SetupGit, SetupPlaces];

  // ---- What holds for all agents ----
  let globalMd = $state('');
  let runtimeErr = $state('');
  let together = $state(null); // helpers of one lead at the same time
  let togetherSays = $state('');
  async function saveTogether(e) {
    togetherSays = '';
    try {
      together = (await ask('/setup', 'PUT', { together: Math.trunc(Number(e.currentTarget.value)) || 0 })).together;
      togetherSays = 'Saved. It holds from the next start of a helper on.';
    } catch (e) { togetherSays = e?.message || String(e); }
  }
  let asks = $state(false); // a lead waits for a yes before bigger work
  let asksSays = $state('');
  async function saveAsks(e) {
    const box = e.currentTarget;
    asksSays = '';
    try {
      asks = (await ask('/setup', 'PUT', { ask_first: box.checked })).ask_first;
      asksSays = asks ? 'Saved. A lead asks you before its next plan.' : 'Saved. The next plan of a lead holds at once.';
    } catch (e) { box.checked = asks; asksSays = e?.message || String(e); }
  }
  let house = $state(null); // what every agent hears about this place: { about, installation, tools }
  let aboutSays = $state('');
  async function saveAbout(e) {
    aboutSays = '';
    try {
      house = await ask('/setup', 'PUT', { about: e.currentTarget.value });
      aboutSays = 'Saved. An agent hears it from its next start on.';
    } catch (e) { aboutSays = e?.message || String(e); }
  }
  let runtimeLoaded = $state(false);
  async function loadRuntime() {
    runtimeErr = '';
    try {
      const r = await fetch(`${API}/runtime/global-md`);
      globalMd = (r.ok && (await r.json()).body) || '';
      house = await ask('/setup');
      together = house.together;
      asks = !!house.ask_first;
      runtimeLoaded = true;
    } catch (e) { runtimeErr = String(e); }
  }

  $effect(() => { if (section === 'runtime' && !runtimeLoaded) loadRuntime(); });
</script>

<section class="settings" class:inside={!!asked} aria-label={f.settings}>
  <div class="list" {@attach stays('more')}>
    <Head title={f.more} />
    <nav aria-label={f.settings}>
      {#if !size.rail}
        <button class="nav-item" type="button" onclick={newWork}><Icon name="plus" size={20} />{f.newWork}</button>
        <a class="nav-item" href={to('state')}><Icon name="state" size={20} />{f.state}<span class="go-in"><Icon name="next" size={16} /></span></a>
        <a class="nav-item" href={to('projects')}><Icon name="project" size={20} />{f.projects}<span class="go-in"><Icon name="next" size={16} /></span></a>
        <a class="nav-item" href={to('room')}><Icon name="room" size={20} />{f.room}<span class="go-in"><Icon name="next" size={16} /></span></a>
      {/if}
      {#each GROUPS as grp (grp.title)}
        {#if grp.title}<div class="nav-group">{grp.title}</div>{/if}
        {#each grp.items.filter((s) => has(s.id)) as s (s.id)}
          <a class="nav-item" class:active={section === s.id} aria-current={section === s.id ? 'page' : undefined} href={to('settings', s.id)}><Icon name={s.icon} size={20} />{s.label}<span class="go-in"><Icon name="next" size={16} /></span></a>
        {/each}
      {/each}
      <button class="nav-item" type="button" onclick={toggleTheme}><Icon name={theme === 'dark' ? 'sun' : 'moon'} size={20} />{theme === 'dark' ? f.lightTheme : f.darkTheme}</button>
      {#if tellsApart() && people().me?.name}<p class="version" data-testid="me">{w.people.signedInAs(people().me.shown)}</p>{/if}
      {#if live.takesToken}<button class="nav-item" type="button" onclick={leave}><Icon name="out" size={20} />{f.signOut}</button>{/if}
      {#if live.version}<p class="version">{f.version(live.version)}</p>{/if}
    </nav>
  </div>

  <div class="settings-body" {@attach stays('settings')}>
    <a class="up" href={to('more')}><Icon name="back" size={20} />{f.more}</a>
    {#if section === 'appearance'}
      <h2>Appearance</h2>
      <p class="lede">It holds in this browser only.</p>
      <div class="field">
        <div class="field-label">{f.look}</div>
        <Switch label={f.look} value={appearance.chosen} options={[{ id: '', label: f.asDevice }, { id: 'light', label: f.light }, { id: 'dark', label: f.dark }]} onchange={applyTheme} />
      </div>
      <div class="field">
        <div class="field-label" id="letters">{f.letters} <span class="fs-val">{appearance.letters}%</span></div>
        <div class="font-row">
          <Button label={f.smaller} onclick={() => applyLetters(appearance.letters - 10)}>A−</Button>
          <input type="range" min="80" max="160" step="10" aria-labelledby="letters" value={appearance.letters} oninput={(e) => applyLetters(Number(e.currentTarget.value))} />
          <Button label={f.larger} onclick={() => applyLetters(appearance.letters + 10)}>A+</Button>
        </div>
      </div>
      <div class="field">
        <div class="field-label" id="terminals">{f.lettersOfTerminals} <span class="fs-val">{appearance.size}px</span></div>
        <div class="font-row">
          <Button label={f.smallerTerminals} onclick={() => applyFont(-1)}>A−</Button>
          <input type="range" min="9" max="22" aria-labelledby="terminals" value={appearance.size} oninput={(e) => applyFont(Number(e.currentTarget.value) - appearance.size)} />
          <Button label={f.largerTerminals} onclick={() => applyFont(1)}>A+</Button>
        </div>
      </div>

    {:else if section === 'voice'}
      <h2>Voice</h2>
      <p class="lede">Speak with Agenity and with your agents, and let their answers be read to you.</p>
      <VoiceRows listener={voice?.whoListens()} onlisten={(browser) => voice.listenWith(browser)} />
      <SetupVoice bind:this={voice} onchange={setupChanged} />

    {:else if section === 'about'}
      <h2>About</h2>
      <p class="lede">Agenity runs your agents as a team: you say what you want, they share the work, and you stay the one who decides.</p>
      <dl>
        {#if live.version}<dt>Version</dt><dd>{live.version.replace(/^v/, '')}</dd>{/if}
        <dt>Source and guide</dt><dd><a href="https://github.com/agenity-org/agenity" target="_blank" rel="noreferrer noopener">github.com/agenity-org/agenity</a></dd>
        <dt>What is new</dt><dd><a href="https://github.com/agenity-org/agenity/releases" target="_blank" rel="noreferrer noopener">All releases</a></dd>
      </dl>
      <h3>Keys</h3>
      <dl>
        <dt><kbd>Ctrl</kbd> <kbd>1</kbd> to <kbd>5</kbd></dt><dd>Home, State, Board, Team, Library</dd>
        <dt><kbd>Ctrl</kbd> <kbd>`</kbd></dt><dd>Side by side: the next arrangement</dd>
        <dt><kbd>Ctrl</kbd> <kbd>Alt</kbd> and an arrow</dt><dd>Side by side: the pane beside</dd>
        <dt><kbd>Esc</kbd></dt><dd>Close what is open</dd>
      </dl>

    {:else if section === 'runtime'}
      <h2>All agents</h2>
      <p class="lede">What holds for every agent, whatever its model is.</p>
      {#if runtimeErr}<p class="bad" role="alert">{runtimeErr}</p>{/if}
      {#if together !== null}
        <div class="field">
          <Field label="Helpers of one lead at the same time, at most"><input type="number" min="1" max="50" step="1" value={together} onchange={saveTogether} /></Field>
          <p class="says" role="status">{togetherSays || 'A lead never goes over this number, also not after your yes to its plan.'}</p>
        </div>
        <div class="field">
          <label class="tick"><input type="checkbox" checked={asks} onchange={saveAsks} aria-describedby="asks-about" /> Ask me before bigger work</label>
          <p class="says" id="asks-about" role="status">{asksSays || 'Without it a lead begins at once and tells you its plan and what it has decided. You change that at any time with a word. It asks only when it wants more than you have set: helpers, the money of a day of a source of models, or a sum that you have named. With it, a lead waits for your yes when it needs more than three helpers or more money than it has.'}</p>
        </div>
      {/if}
      {#if house}
        <div class="field">
          <Field label="What every agent has to know about this place"><textarea rows="5" value={house.about ?? ''} onchange={saveAbout} placeholder="For example: the test server is staging.example.org. Never write to the production database."></textarea></Field>
          <p class="says" role="status">{aboutSays || 'Every agent reads it, whatever its model is. Never write a password here.'}</p>
        </div>
        {#if house.installation || house.tools?.length}
          <div class="field">
            <div class="field-label">What they hear from this installation{house.tools?.length ? `, with the tools of ${house.tools.join(', ')}` : ''}</div>
            {#if house.installation}<pre class="codeblock">{house.installation}</pre>{/if}
          </div>
        {/if}
      {/if}
      {#if globalMd}
        <div class="field">
          <div class="field-label">What you wrote for your own Claude Code <span class="fs-val">~/.claude/CLAUDE.md</span></div>
          <pre class="codeblock">{globalMd}</pre>
          <p class="says">Only to read here. The agents have instructions of their own.</p>
        </div>
      {/if}

    {:else if section === 'accounts'}
      <h2>Accounts</h2>
      <p class="lede">Your subscriptions, your Git accounts and the places where agents run.</p>
      {#each STEPS.slice(0, PARTS.length) as s, i (s.id)}
        {@const Part = PARTS[i]}
        <section class="setup-part" aria-labelledby={`settings-${s.id}`}>
          <h3 id={`settings-${s.id}`}>{s.name}</h3>
          <Part onchange={setupChanged} />
        </section>
      {/each}
    {:else if section === 'phones'}
      <WsPhones />
    {:else if section === 'clusters'}
      <WsClusters />
    {:else if section === 'people'}
      <WsPeople />

    {:else if section === 'costs'}
      <WsCosts />
    {:else if section === 'roles'}
      <WsRoles />
    {:else if section === 'skills'}
      <WsSkills />
    {:else if section === 'checks'}
      <WsChecks />
    {:else if section === 'rules'}
      <WsTeamText teams={live.teams} {team} />
    {/if}
  </div>
</section>

<style>
  .settings { flex: 1; min-height: 0; display: flex; container: settings / inline-size; }
  .list { flex: 0 0 auto; width: 15.5rem; min-height: 0; overflow-y: auto; border-inline-end: 1px solid var(--line); }
  nav { display: flex; flex-direction: column; gap: 2px; padding: 0 calc(var(--side) - 10px) var(--s5); }
  .nav-group { padding: var(--s4) 10px var(--s1); font-size: var(--small); font-weight: var(--w-strong); color: var(--soft); }
  .nav-item { flex: 0 0 auto; display: flex; align-items: center; gap: var(--s3); width: 100%; min-height: var(--size-tap); padding: 0 10px; border: 0; background: none; color: var(--ink); font: inherit; text-align: start; text-decoration: none; cursor: pointer; }
  @media (hover: hover) { .nav-item:hover { background: var(--tint); } }
  .nav-item.active { background: var(--ink); color: var(--ground); font-weight: var(--w-strong); }
  .go-in { display: none; margin-inline-start: auto; }
  .version { margin: 0; overflow-wrap: anywhere; padding: var(--s3) 10px; color: var(--soft); font-size: var(--small); }

  .settings-body { position: relative; flex: 1; min-width: 0; overflow: auto; padding: var(--s4) var(--side) var(--s6); }
  .up { display: none; }

  .settings-body :global(h2) { margin: 0 0 var(--s1); font-size: var(--title); }
  .settings-body :global(.lede) { max-width: 40rem; margin-bottom: var(--s4); color: var(--soft); }
  .setup-part { max-width: 44rem; margin-bottom: var(--s6); }
  h3 { margin-bottom: var(--s2); font-size: 1.0625rem; }
  .field { max-width: 40rem; margin-bottom: var(--s5); }
  .field-label { display: flex; gap: var(--s2); align-items: baseline; margin-bottom: var(--s2); font-weight: var(--w-strong); }
  .fs-val { font-weight: var(--w-text); color: var(--soft); }
  .font-row { display: flex; align-items: center; gap: var(--s3); }
  .font-row input { flex: 1; min-width: 0; accent-color: var(--ink); }
  .field :global(input[type='number']) { width: 7rem; }
  .says { margin-top: var(--s1); color: var(--soft); font-size: var(--small); }
  .bad { margin-bottom: var(--s4); color: var(--red); font-weight: var(--w-strong); }
  .tick { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); font-weight: var(--w-strong); cursor: pointer; }
  .tick input { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .codeblock { max-height: 18rem; margin: 0; padding: var(--s3); overflow: auto; background: var(--tint); color: var(--soft); font: inherit; font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }

  dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--s3) var(--s5); margin: 0 0 var(--s5); }
  dt { color: var(--soft); }
  dd { margin: 0; overflow-wrap: anywhere; }
  kbd { display: inline-block; min-width: 1.2em; padding: 1px 7px; border: 1px solid var(--edge); background: var(--tint); font: inherit; font-size: var(--small); text-align: center; }

  @container settings (max-width: 640px) {
    .list { width: 100%; border: 0; }
    .inside .list, .settings:not(.inside) .settings-body { display: none; }
    .nav-item, .nav-item.active { min-height: 50px; background: none; color: var(--ink); font-weight: var(--w-text); }
    .go-in { display: inline; color: var(--soft); }
    .up { display: inline-flex; align-items: center; gap: 2px; min-height: var(--size-tap); margin: 0 0 var(--s2) -6px; padding-inline-end: var(--s3); color: var(--ink); font-weight: var(--w-strong); text-decoration: none; }
    dl { grid-template-columns: 1fr; gap: 0.1rem; }
    dd { margin-bottom: 0.7rem; }
  }
</style>
