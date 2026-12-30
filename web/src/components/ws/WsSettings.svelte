<!--
  WsSettings: what a person sets, in four groups. What the agents do is seen in the views, not here.
  On a phone the list comes first, and a section takes the whole screen. Escape closes it (the page listens).
-->
<script>
  import { untrack } from 'svelte';
  import SetupModels from '../setup/SetupModels.svelte';
  import SetupGit from '../setup/SetupGit.svelte';
  import SetupPlaces from '../setup/SetupPlaces.svelte';
  import SetupVoice from '../setup/SetupVoice.svelte';
  import VoiceRows from './VoiceRows.svelte';
  import WsCosts from './WsCosts.svelte';
  import WsSkills from './WsSkills.svelte';
  import { STEPS, ask, setupChanged } from '../../lib/setup.js';
  import WsPhones from './WsPhones.svelte';
  import WsPeople from './WsPeople.svelte';
  import { people, tellsApart } from '../../lib/people.svelte.js';
  import WsRoles from './WsRoles.svelte';
  import WsTeamText from './WsTeamText.svelte';
  import Icon from '../Icon.svelte';

  let {
    theme = 'dark',
    fontSize = 14,
    ontheme = () => {},
    onfont = () => {},
    teams = [],
    team = '', // of the agent that is in front
    version = '',
    begin = 'appearance', // the section that is open first
    onclose = () => {},
  } = $props();

  const API = '/api/v1';
  let section = $state(untrack(() => begin));
  let voice = $state(); // the choice of a voice, which also keeps who listens
  let inside = $state(untrack(() => begin !== 'appearance')); // a phone shows the list or a section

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

  const GROUPS = [
    { title: 'This browser', items: [
      { id: 'appearance', label: 'Appearance', icon: 'sun' },
      { id: 'voice', label: 'Voice', icon: 'wave' },
    ] },
    { title: 'What you have', items: [
      { id: 'accounts', label: 'Accounts', icon: 'person' },
      { id: 'phones', label: 'Phones', icon: 'phone' },
      { id: 'people', label: 'People', icon: 'agents' },
      { id: 'costs', label: 'Costs and limits', icon: 'costs' },
    ] },
    { title: 'Your agents', items: [
      { id: 'runtime', label: 'All agents', icon: 'agents' },
      { id: 'roles', label: 'Roles', icon: 'role' },
      { id: 'skills', label: 'Skills', icon: 'skill' },
      { id: 'rules', label: 'Project rules', icon: 'text' },
    ] },
    { title: '', items: [{ id: 'about', label: 'About', icon: 'info' }] },
  ];
</script>

<div class="settings-overlay" role="dialog" aria-label="Settings" aria-modal="true">
  <div class="settings-card" class:inside>
    <aside class="settings-nav">
      <h1>Settings <button class="x" onclick={onclose} aria-label="Close the settings"><Icon name="close" size={20} /></button></h1>
      <nav class="nav-scroll" aria-label="Settings">
        {#each GROUPS as grp (grp.title)}
          <div class="nav-group">{grp.title}</div>
          {#each grp.items.filter((s) => s.id !== 'people' || tellsApart()) as s (s.id)}
            <button class="nav-item {section === s.id ? 'active' : ''}" aria-current={section === s.id ? 'page' : undefined} onclick={() => { section = s.id; inside = true; }}>
              <Icon name={s.icon} />{s.label}<span class="go-in"><Icon name="next" size={16} /></span>
            </button>
          {/each}
        {/each}
      </nav>
      {#if tellsApart() && people().me?.name}<p class="me" data-testid="me">Signed in as {people().me.shown}</p>{/if}
    </aside>

    <main class="settings-body">
      <div class="over"><button class="up" onclick={() => (inside = false)}><Icon name="back" size={20} />Settings</button><button class="x" onclick={onclose} aria-label="Close the settings"><Icon name="close" size={20} /></button></div>
      {#if section === 'appearance'}
        <h2>Appearance</h2>
        <p class="lede">It holds in this browser only.</p>
        <div class="field">
          <div class="field-label">Theme</div>
          <div class="theme-toggle">
            <button class="theme-opt {theme === 'light' ? 'on' : ''}" onclick={() => ontheme('light')}><span class="swatch light"></span> Light</button>
            <button class="theme-opt {theme === 'dark' ? 'on' : ''}" onclick={() => ontheme('dark')}><span class="swatch dark"></span> Dark</button>
          </div>
        </div>
        <div class="field">
          <div class="field-label">Text size <span class="fs-val">{fontSize}px</span></div>
          <div class="font-row">
            <button class="fbtn" onclick={() => onfont(-1)} aria-label="Smaller text">A−</button>
            <input type="range" min="9" max="22" value={fontSize} oninput={(e) => onfont(Number(e.target.value) - fontSize)} />
            <button class="fbtn" onclick={() => onfont(1)} aria-label="Larger text">A+</button>
          </div>
          <p class="aaa">It holds everywhere, also in the terminals.</p>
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
          {#if version}<dt>Version</dt><dd>{version.replace(/^v/, '')}</dd>{/if}
          <dt>Source and guide</dt><dd><a href="https://github.com/agenity-org/agenity" target="_blank" rel="noreferrer noopener">github.com/agenity-org/agenity</a></dd>
          <dt>What is new</dt><dd><a href="https://github.com/agenity-org/agenity/releases" target="_blank" rel="noreferrer noopener">All releases</a></dd>
        </dl>
        <h3>Keys</h3>
        <dl>
          <dt><kbd>Ctrl</kbd> <kbd>1</kbd> to <kbd>9</kbd></dt><dd>Go to a view</dd>
          <dt><kbd>Ctrl</kbd> <kbd>`</kbd></dt><dd>The next view</dd>
          <dt><kbd>Esc</kbd></dt><dd>Close what is open</dd>
        </dl>

      {:else if section === 'runtime'}
        <h2>All agents</h2>
        <p class="lede">What holds for every agent, whatever its model is.</p>
        {#if runtimeErr}<p class="says" role="alert">{runtimeErr}</p>{/if}
        {#if together !== null}
          <div class="field">
            <label class="field-label" for="together">Helpers of one lead at the same time, at most</label>
            <input id="together" type="number" min="1" max="50" step="1" value={together} onchange={saveTogether} />
            <p class="says" role="status">{togetherSays || 'A lead never goes over this number, also not after your yes to its plan.'}</p>
          </div>
          <div class="field">
            <label class="tick"><input type="checkbox" checked={asks} onchange={saveAsks} aria-describedby="asks-about" /> Ask me before bigger work</label>
            <p class="says" id="asks-about" role="status">{asksSays || 'Without it a lead begins at once and tells you its plan and what it has decided. You change that at any time with a word. It asks only when it wants more than you have set: helpers, the money of a day of a source of models, or a sum that you have named. With it, a lead waits for your yes when it needs more than three helpers or more money than it has.'}</p>
          </div>
        {/if}
        {#if house}
          <div class="field">
            <label class="field-label" for="about-here">What every agent has to know about this place</label>
            <textarea id="about-here" rows="5" value={house.about ?? ''} onchange={saveAbout} placeholder="For example: the test server is staging.example.org. Never write to the production database."></textarea>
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
      {:else if section === 'people'}
        <WsPeople />

      {:else if section === 'costs'}
        <WsCosts />
      {:else if section === 'roles'}
        <WsRoles />
      {:else if section === 'skills'}
        <WsSkills />
      {:else if section === 'rules'}
        <WsTeamText {teams} {team} />
      {/if}
    </main>
  </div>
</div>

<style>
  .settings-overlay { position: fixed; inset: 0; z-index: 1200; display: flex; align-items: center; justify-content: center; padding: 2.5rem; background: color-mix(in srgb, #0b1220 42%, transparent); }
  .settings-card { width: 100%; max-width: 1040px; height: 100%; max-height: 800px; display: flex; overflow: hidden; border: 1px solid var(--calm-border); border-radius: 18px; background: var(--calm-surface); color: var(--calm-fg); box-shadow: var(--calm-shadow-lg); }
  .me { margin: 0.8rem 0.6rem 0; font-size: 0.8rem; color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  .settings-nav { flex: 0 0 auto; width: 15rem; box-sizing: border-box; min-height: 0; display: flex; flex-direction: column; padding: 1.3rem 0.8rem 1rem; background: var(--calm-surface-2); border-right: 1px solid var(--calm-border); }
  h1 { display: flex; align-items: center; justify-content: space-between; margin: 0; padding: 0 0.7rem 0.6rem; font-size: 1.15rem; font-weight: 700; letter-spacing: -0.01em; }
  h1 .x { display: none; }
  .nav-scroll { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 2px; }
  .nav-group { padding: 0.9rem 0.7rem 0.3rem; font-size: 0.78rem; font-weight: 600; color: var(--calm-fg-muted); }
  .nav-item { flex: 0 0 auto; display: flex; align-items: center; gap: 0.7rem; min-height: 38px; padding: 0 0.7rem; border: 0; border-radius: 10px; background: transparent; color: var(--calm-fg-muted); font: inherit; font-size: 0.92rem; text-align: left; cursor: pointer; }
  .nav-item:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  .nav-item.active { background: color-mix(in srgb, var(--calm-accent) 15%, transparent); color: var(--calm-fg); font-weight: 600; }
  .nav-item.active :global(.icon) { color: var(--calm-accent-text); }
  .go-in { display: none; margin-left: auto; }
  .x { flex: 0 0 auto; display: inline-grid; place-items: center; width: 40px; height: 40px; padding: 0; border: 0; border-radius: 10px; background: transparent; color: var(--calm-fg-muted); cursor: pointer; }
  .x:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }

  .settings-body { position: relative; flex: 1; min-width: 0; overflow: auto; padding: 1.5rem 2.2rem 2.2rem; }
  .over { position: sticky; top: 0; z-index: 3; float: right; margin: -0.5rem -1.2rem 0 0; }
  .up { display: none; }

  .settings-body :global(h2) { margin: 0 0 0.25rem; font-size: 1.4rem; font-weight: 700; letter-spacing: -0.01em; }
  .settings-body :global(.lede) { max-width: 40rem; margin: 0 0 1.4rem; color: var(--calm-fg-muted); font-size: 0.92rem; line-height: 1.5; }
  .setup-part { margin: 0 0 1.8rem; }
  h3 { margin: 0 0 0.6rem; font-size: 1rem; }
  .field { max-width: 40rem; margin-bottom: 1.7rem; }
  .field-label { display: flex; gap: 0.5rem; align-items: baseline; margin-bottom: 0.55rem; font-size: 0.9rem; font-weight: 600; }
  .fs-val { font-weight: 400; font-size: 0.84rem; color: var(--calm-fg-muted); }

  .theme-toggle { display: flex; gap: 0.7rem; }
  .theme-opt { display: flex; align-items: center; gap: 0.6rem; min-height: 44px; padding: 0 1.1rem; border: 1px solid var(--calm-border-strong); border-radius: 12px; background: var(--calm-surface); color: var(--calm-fg); font: inherit; font-size: 0.92rem; font-weight: 500; cursor: pointer; }
  .theme-opt:hover { background: var(--calm-chip-hover); }
  .theme-opt.on { border-color: var(--calm-accent); box-shadow: 0 0 0 1px var(--calm-accent); font-weight: 600; }
  .swatch { width: 18px; height: 18px; border-radius: 6px; border: 1px solid var(--calm-border-strong); }
  .swatch.light { background: #fff; }
  .swatch.dark { background: #14181f; }

  .font-row { display: flex; align-items: center; gap: 0.8rem; }
  .font-row input[type='range'] { flex: 1; min-width: 0; accent-color: var(--calm-primary); }
  .fbtn { width: 44px; height: 38px; padding: 0; border: 1px solid var(--calm-border-strong); border-radius: 10px; background: var(--calm-surface); color: var(--calm-fg); font: inherit; font-size: 0.88rem; font-weight: 600; cursor: pointer; }
  .fbtn:hover { background: var(--calm-chip-hover); }
  .aaa, .says { margin: 0.45rem 0 0; color: var(--calm-fg-muted); font-size: 0.86rem; }

  #together, #about-here { box-sizing: border-box; padding: 0.6rem 0.8rem; border: 1px solid var(--calm-border-strong); border-radius: 10px; background: var(--calm-input); color: var(--calm-fg); font: inherit; font-size: 0.92rem; }
  #together { width: 5.5rem; }
  .tick { display: flex; align-items: center; gap: 0.6rem; font-size: 0.92rem; font-weight: 600; }
  #about-here { display: block; width: 100%; resize: vertical; line-height: 1.5; }
  :is(#together, #about-here):focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  #about-here::placeholder { color: var(--calm-fg-muted); opacity: 1; }
  .codeblock { max-height: 18rem; margin: 0; padding: 0.8rem 0.9rem; overflow: auto; border-radius: 10px; background: var(--calm-surface-2); color: var(--calm-fg-muted); font: inherit; font-size: 0.84rem; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; }

  dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 0.7rem 2rem; margin: 0 0 1.8rem; font-size: 0.92rem; }
  dt { color: var(--calm-fg-muted); }
  dd { margin: 0; overflow-wrap: anywhere; }
  dd a { color: var(--calm-accent-text); }
  kbd { display: inline-block; min-width: 1.2em; padding: 0.1rem 0.45rem; border: 1px solid var(--calm-border-strong); border-radius: 6px; background: var(--calm-surface-2); color: var(--calm-fg); font: inherit; font-size: 0.82rem; text-align: center; }

  @media (max-width: 700px) {
    .settings-overlay { padding: 0; }
    .settings-card { max-height: none; border: 0; border-radius: 0; }
    .settings-nav { width: 100%; padding: 0.6rem 0.6rem 1rem; border-right: 0; background: var(--calm-surface); }
    .inside .settings-nav, .settings-card:not(.inside) .settings-body { display: none; }
    h1 { padding: 0 0 0 0.7rem; font-size: 1.4rem; }
    h1 .x { display: inline-grid; width: 44px; height: 44px; }
    .nav-item, .nav-item.active { min-height: 50px; background: transparent; color: var(--calm-fg); font-size: 1rem; font-weight: 500; }
    .go-in { display: inline; color: var(--calm-fg-muted); }
    .settings-body { padding: 0 1rem 1.5rem; }
    .over { float: none; display: flex; align-items: center; justify-content: space-between; margin: 0 -0.8rem 0.6rem; padding: 0.4rem 0; background: var(--calm-surface); }
    .over .x { width: 44px; height: 44px; }
    .up { display: inline-flex; align-items: center; gap: 0.2rem; min-height: 44px; padding: 0 0.7rem 0 0.3rem; border: 0; border-radius: 10px; background: transparent; color: var(--calm-accent-text); font: inherit; font-size: 1rem; cursor: pointer; }
    #together, #about-here { font-size: 16px; }
    dl { grid-template-columns: 1fr; gap: 0.1rem; }
    dd { margin-bottom: 0.7rem; }
  }
</style>
