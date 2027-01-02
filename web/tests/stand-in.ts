// A stand-in for the daemon: it serves the built page (web/dist) and answers the
// calls the page makes with fixed data. No daemon, no agent and no network.
import { createHash } from 'node:crypto';
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import { readFileSync } from 'node:fs';
import { readFile, stat } from 'node:fs/promises';
import { extname, join, normalize } from 'node:path';
import { fileURLToPath } from 'node:url';
import { PNG, sheetOf, tableOf, ticket } from './tickets';
import { sources, sourcesSay } from './sources-stand-in';
import { countsOf, inbox, inboxSays } from './stand-in/inbox';
import { plan, planSays } from './stand-in/plan';
import { epics, epicsSays } from './stand-in/epics';
import { artifacts, artifactsSays } from './stand-in/artifacts';
import { history, historySays } from './stand-in/history';
import { keys, keysSays } from './stand-in/keys';
import { limits, limitsSays } from './stand-in/limits';
import { texts, textsSays } from './stand-in/texts';
import { roles, rolesSays, runsOn } from './stand-in/roles';
import { loose, looseSays } from './stand-in/loose';
import { reader, readerSays } from './stand-in/reader';
import { rules, rulesSays } from './stand-in/rules';
import { connectors, connectorsSays, SERVICES } from './stand-in/connectors';
import { signIn, signInSays } from './stand-in/sign-in';
import { users, usersSays } from './stand-in/users';

const PARTS = [inboxSays, planSays, epicsSays, artifactsSays, historySays, rulesSays, rolesSays, limitsSays, textsSays, keysSays, looseSays, connectorsSays, signInSays, usersSays, readerSays];

const DIST = fileURLToPath(new URL('../dist/', import.meta.url));
const TYPES: Record<string, string> = {
  '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.json': 'application/json', '.woff2': 'font/woff2',
};

const REGISTER = JSON.parse(readFileSync(new URL('./register.json', import.meta.url), 'utf8'));
/** What the daemon says of the place here and of a program where none runs beside Agenity. */
const NOT_HERE = { ready: false, missing: 'No agent runs in the container of Agenity itself: each has one of its own.' };
const WAITS = { waits: 'Codex cannot run in a container of its own yet, and no agent runs in that of Agenity itself.' };
const MODELS = new Map<string, string>(REGISTER.providers.flatMap((p: any) => (p.models ?? []).flatMap((m: any) => [[m.id, m.name], [`${p.id}/${m.id}`, m.name]])));
const VOICES = JSON.parse(readFileSync(new URL('./voices.json', import.meta.url), 'utf8')); // before anybody has chosen
const BROUGHT = JSON.parse(readFileSync(new URL('./bring.json', import.meta.url), 'utf8'));
const SKILLS = ['Planning', 'Coding', 'Review'].map((name, i) => ({ id: name.toLowerCase(), name, description: name, read_only: true, sort_order: i, stat_sheet: {} }));
const ROLES = [['backend-developer', 'Backend developer'], ['frontend-developer', 'Frontend developer'], ['qa-engineer', 'QA engineer']]
  .map(([id, name]) => ({ id, name, default_skills: ['coding'] }));

export function agent(name: string, extra: object = {}) {
  return { id: name + '-1', name, agent: 'claude-code', agent_slug: 'claude-code', program_name: 'Claude Code', team: 'default', role: 'worker', live: true, exited: false, created_at: '2026-01-01T00:00:0' + name.length + 'Z', cwd: '/work', ...extra };
}

/** Why an agent cannot go on, as the daemon says it with each one (runtimehttp/alone.go). */
export function restOf(a: any) {
  if (!a.halt || a.exited || a.paused || a.continues || a.coming_back || a.live === false) return undefined;
  const { kind, until, of, most } = a.halt;
  return kind === 'limit' ? { why: 'rests', until } : { why: kind === 'day' ? 'rests' : 'halted', halt: kind, of, most, until };
}

export type StandIn = Awaited<ReturnType<typeof standIn>>;

/** Where the checks run, as the daemon says it (delivery.Where): on the computer of Agenity, or in a cluster that a person has chosen. */
const onComputer = () => ({ place: 'box', kind: 'computer', words: 'Each check runs in a box of its own on this computer, because podman is here.', cores: 4, most_cores: 8, tries: 4, memory_mib: 4096, disk_mib: 10240, at_once: 2, minutes: 10, most_mib: 16384 });
export const inCluster = ({ name, away }: { name: string; away?: string }) => (away
  ? { place: 'box', kind: 'building', words: `The checks wait. ${away}`, help: 'Look whether the cluster runs and gets out to Agenity. It calls again by itself, and then the checks go on. Or choose another place for them.', at_once: 1, minutes: 10 }
  : { place: 'box', kind: 'building', words: `Each check runs in a box of its own in the cluster ${name}, because you chose it.`, cores: 4, memory_mib: 4096, disk_mib: 10240, at_once: 2, minutes: 10, most_mib: 8192, most_disk_mib: 20480 });

export async function standIn() {
  const s = {
    url: '',
    of: { inbox: inbox(), plan: plan(), epics: epics(), artifacts: artifacts(), history: history(), rules: rules(), roles: roles(), limits: limits(), texts: texts(), keys: keys(), loose: loose(), connectors: connectors(), signIn: signIn(), users: users(), reader: reader() }, // the state of the parts, each in stand-in/<part>.ts
    stars: null as string[] | null, // the projects that this person keeps at the top; null: never chosen
    starsNo: '', // why they cannot be kept
    calls: [] as string[], // "METHOD /path" of every call to the API
    sent: [] as any[], // what the person has sent to an agent, as it came
    asked: [] as string[], // the full address of every request, terminals too
    tokens: [] as string[], // what came with them as a token, in a header or in the address
    gate: null as { user: string; email: string; preferredUsername?: string } | null, // a sign-in gate in front, and whom it lets in
    gateNo: false, // it cannot sign out
    auth: 'local', // CHEPHERD_AUTH_MODE: "local" takes the token below, "none" checks nobody
    token: 'x',
    referers: [] as string[], // the page that a call named as its own
    healthTakes: 0, // milliseconds until /healthz answers
    instead: null as ((res: ServerResponse<IncomingMessage>) => unknown) | null, // answers all but the files in the daemon's place, unless it returns false
    answers: [] as any[], // to agents that have used their money
    launched: [] as any[], // bodies of the calls that start an agent
    sessions: [] as any[],
    vault: [] as any[],
    claude: [] as any[], // the Claude accounts
    logins: [] as any[], // the windows in which a person signs in to one
    handOver: true, // agents hand over to the next subscription by themselves
    accountInUse: '', // why the daemon does not remove a Claude account
    refused: [] as string[], // the messages of which something was not noted
    messages: [] as any[], // of the team, in the Team room, and with one agent in the Chat
    seen: {} as Record<string, string>, // until when the person has read, by agent
    talks: 0, // the number of the last conversation aloud, on whatever device
    voice: structuredClone(VOICES) as any, // what there is to choose, and who listens and speaks
    voices: [] as any[], // bodies of the calls that choose a voice
    voiceWaits: '', // why the chosen one cannot begin yet
    says: undefined as ((text: string, res: ServerResponse) => unknown) | undefined, // a voice that reads out, and sends its sound as it likes
    /** The person answers on the page of ioGrid. */
    connects(answer: 'yes' | 'no') {
      for (const p of s.voice.voices.flatMap((v: any) => v.at)) if (p.connect?.url) {
        if (answer === 'no') p.connect = { reason: 'The answer at ioGrid was no.' };
        else { delete p.connect; delete p.needs_key; }
      }
    },
    views: {} as Record<string, unknown>, // the saved ones, by name
    git: '', // the address of the built-in Git server
    changes: {} as Record<string, { list: any; files?: Record<string, any>; whole?: Record<string, any>; saved?: Record<string, string | Buffer> }>, // by the name of the agent; the others do not run
    providers: [{ id: 'github-1', kind: 'github', repo_url: 'https://github.com', display_name: 'example', registered_at: '2026-01-01T00:00:00Z' }] as any[],
    // What the setup says. An installation has all that a lead needs, unless it is a new one.
    isNew: false,
    waits: '', // why the person begins nothing here yet
    chosen: { places: ['here'] as string[], git_account: '', finished: false },
    builtin: true, // it has a Git server of its own
    builtinTrouble: undefined as string | undefined, // why that one does not run
    gitServers: [] as any[], // that it knows, without an account
    services: structuredClone(SERVICES) as any[], // the Git services that there are
    signInAs: 'ada', // who signs in at one of them, '' when that does not work there
    signInNo: '', // why nobody can begin to
    gitOf: {} as Record<string, any[]> | null, // what a person has connected at Git servers, by their ID: GET /people/{id}/git
    tookOut: null as any, // who was taken out last, and what stays of theirs
    beside: false, // agents have no container of their own
    apps: [] as any[], // the Apps at a Git service, as GET /api/v1/git-apps says them; each has its account among the providers
    appNext: null as any, // the one that is there once the person has been at GitHub
    appSilent: false, // GitHub does not answer when they come back
    appAsked: null as any, // what the page wanted to connect
    ownPlaces: [] as any[], // places that it brings
    apart: false, // no agent runs beside Agenity (docs/adr/0094)
    ownModels: [] as any[], // sources of models that a person added by their address
    earlier: [] as any[], // of earlier work, the last one first
    repos: {} as Record<string, string[]>, // full names, by the ID of an account; else those of "example"
    addresses: {} as Record<string, any>, // what the daemon says to the address of a repository
    installed: [] as any[], // sources of models that the installation has a key for, for OpenCode
    boardError: '', // why the Board has no issues, or why one stays where it is
    board: { server: 'GitHub', cards: [ticket(7, 'The first issue', 'ready')] } as any, // tickets.ts says what a card and a sheet are
    sheets: {} as Record<number, any>, // what a ticket has besides its card
    lands: {} as Record<number, string>, // where a ticket lies that was moved, when it is not where it was put
    told: '', // who has what the person said of a ticket that does not work
    named: {} as Record<string, number>, // how often the team room names a ticket: { '#7': 2 }
    moved: [] as any[], // bodies of the calls that move a ticket
    sized: [] as any[], // what the person has said how big it is
    phones: [] as any[],
    clusters: { clusters: [] as any[], to: 'agenity.example.org:443', from: ['ghcr.io'], images: ['ghcr.io/agenity-org/agenity:v0.36.0', 'ghcr.io/agenity-org/agenity-agent:v0.36.0'], version: '0.36.0' } as
      { clusters: any[]; to?: string; from?: string[]; images?: string[]; version?: string; why?: string },
    newCluster: {} as { file?: string; unseen?: string }, // what stands beside the command of a new one
    people: null as any, // the answer of GET /people; null = this Agenity asks nobody who they are
    owners: {} as Record<string, string>, // who else has connected a subscription
    left: [] as string[], // of somebody who was taken out
    rules: true, // who looks may change what holds for everybody
    rights: null as Record<string, { may: string; can: string[]; people: any[] }> | null, // who is in which project, and what whoever asks may do there; null = one person
    paused: {} as Record<string, { by?: string; since: string }>, // the projects that are paused
    pauseNo: '', // why one cannot be
    elsewhere: [] as any[], // the projects of others, for the first person: { name, owners, pass_on }
    inProject: {} as Record<string, any>, // the answer of GET /teams/{name}/people
    refused: [] as any[], // the agents that do not get what is written in the team room: { agent, says, take_over }
    inProjectNo: '', // why the daemon does not do that with the people of a project
    aboutPeople: [] as any[], // [method, project or agent, what, body] of the calls about who is in a project and who does its work
    closed: null as { error: string; out: boolean } | null, // the daemon does not let this person in, and why
    hub: 'https://hub.example' as string, // where phones find this Agenity
    phoneCode: null as any, // the one on the screen
    /** A phone uses the code that is on the screen. */
    phoneComes(name: string) { s.phones.unshift({ id: s.phoneCode.id, name, added: new Date().toISOString(), seen: new Date().toISOString(), here: true }); s.phoneCode = null; },
    economy: { now: '2026-01-01T10:00:00Z', hands_over_by_itself: true, subscriptions: [], agents: [] } as any,
    skillFit: { skills: [], models: [], checks: true } as any,
    itself: null as { state?: 'starts' | 'works' | 'off'; why?: string; program?: string; model?: string; account?: string; paid?: boolean; used?: number; reset?: string } | null, // Agenity itself, when it is there
    itselfOptions: [] as any[], // the models that it can answer on here
    itselfSteps: [] as any[], // what it did on one that is paid by use
    itselfChosen: [] as any[], // bodies of the calls that choose one
    itselfNo: '', // why it cannot answer on the chosen one
    onto: {} as Record<string, any>, // what an agent can go on with, by its name; else only what it runs on
    continued: [] as any[], // [name, body] of the calls that choose something there
    continueNo: '', // why it cannot go on with that
    continueReads: '', // what stands against it until a person has read that
    raci: {} as Record<string, any>, // who does what, by project
    tasks: [] as any[], // what agents wrote to each other, the newest first
    peers: [] as any[], // programs from elsewhere
    progress: {} as Record<string, any>, // its tickets and costs
    ways: [] as Record<string, string>[], // what was asked over several steps
    library: {} as Record<string, any>, // what it knows: library.json, which the program itself writes
    libraryTakes: 0, // milliseconds until it answers
    sources: sources(), // the folders that the person has connected
    items: [] as any[], // what waits for the person and what was done for them, as the daemon keeps it (docs/adr/0031)
    asks: { open: [], over: [], circles: [], offers: [], for: [], short: null } as any, asksOf: {} as Record<string, any>, // what projects want of each other; and of one of them
    home: {} as Record<string, any>, // what the first page says of a project beside that; '' for all of them
    homeThen: null as null | ((at: number) => any), // and what it says of a moment that is over
    visits: [] as any[], // the projects at whose first page somebody was
    forYouNo: '', // why an answer does not go out
    shown: {} as Record<string, Record<string, string | Buffer>>, // the files of what there is to look at, by its ID
    // A project that runs already comes along (docs/adr/0056): bring.json is what the daemon says about the made-up one of internal/arrive/arrivetest.
    arrival: null as any, // the draft
    arrivalHere: [] as any[], // what lies on this computer
    arrivalWork: null as any, // what happens to it now
    arrivalNo: '', // why it does not take the files
    brought: [] as string[], // what came with each call, as it was sent
    saidOf: [] as any[], // bodies of the calls that say something about a thing or a question
    arrivalPublic: false as boolean | null, // whether others can read the repository
    arrivalHeld: '', // what stands in a line that is held back
    arrivalSays: null as any, // what "Begin" sent
    arrivalFile: '', // what stands in each file of it
    kept: [] as any[], // for the person themselves
    mine: [] as any[], // what they have said (docs/adr/0042), the newest first
    minePlace: 'folder', // where the key of it lies
    mineSafe: '', // what people call that place, when a connector is it
    mineLost: undefined as undefined | string, // when the key of what was there before was found to be gone
    mineOff: false, // they speak off the record
    mineShared: [] as string[], // the projects in which others take part
    mineSeveral: false, // more than one person uses this Agenity
    mineNo: null as null | [number, string], // why nothing of it can be read or changed now
    mineFinds: {} as Record<string, any>, // what a search in it answers, by the question
    mineTakes: 0, // milliseconds until it answers
    roundLogs: {} as Record<string, string>, // of the checks after each push
    rounds: { rounds: [], where: onComputer(), own: 'computer', settings: {}, usual_hosts: ['github.com', 'registry.npmjs.org', 'proxy.golang.org'] } as any,
    boxes: null as any, // how full they are, when somebody waits for one
    again: [] as string[], // the rounds that somebody asked for once more
    allowed: [] as string[], // the rounds whose change of the checks may stay
    steps: { steps: [], proposals: [], runs: [], me: '', keys: [], mounted: [], git: true, tools: ['helm', 'crane'], templates: [] } as any, // what needs a key, see internal/runtimehttp/steps.go
    stepRuns: {} as Record<string, any>, // what the question about one says, by the ID of the run
    stepSaid: [] as any[], // [path, body] of what the person did there
    stepNo: '', // why that is not taken
    course: {} as Record<string, any>, // how it stood at each moment; or a function that gives what is new since a mark
    found: {} as Record<string, any>, // what is not safe, by the project
    waited: (_at: string | null): any => ({ open: 0, days: [] }), // the questions to the person, at a moment
    projects: [] as any[], // with other Agenities
    projectCalls: [] as any[], // what was asked to change there
    invitation: '', // with which it was started
    projectSays: { ok: true } as any, // the answer to that
    projectNo: '', // or why not
    runtime: 'bare',
    version: '1.2.3',
    failLaunchOf: '', // the name of an agent whose launch fails
    launchError: 'the folder of this agent cannot be used',
    noMemory: null as { error: string; anyway: boolean | string } | null, // for one more agent, or what else stands against it. anyway is what to send with the next try
    notKept: '', // why the container of an agent does not end
    memoryLow: '', // what a person reads while the memory is nearly used up
    asksThere: [] as any[], // the accounts of subscriptions that nobody has signed in to in the cluster yet
    moves: null as null | { place: string; on: boolean; share: number }, // who shares the one container
    untrusted: '', // a folder in which no agent starts before a person trusts it
    launchTakes: 0, // milliseconds
    startTakes: 0, // milliseconds of a restart, a start and a start fresh
    refuses: null as { code: number; error: string } | null, // answers all that is done with an agent
    beginWaits: undefined as Promise<void> | undefined, // the window of a sign-in opens after that
    /** The command in the window of a sign-in ends, and somebody is signed in or not. */
    ends(id: string, signedIn: boolean) {
      const login = s.logins.find((l) => l.id === id);
      Object.assign(login, { over: true, signed_in: signedIn });
      if (!signedIn) return;
      if (login.there) { s.asksThere = s.asksThere.filter((a) => a.account !== login.account); return; }
      const before = s.claude.find((a) => a.id === login.account);
      if (before) { delete before.ended; delete before.barred; }
      else s.claude.push({ id: login.account, label: 'work', ...(login.account.startsWith('chatgpt') ? { maker: 'chatgpt', sign_in: true, alone: true, plan: 'ChatGPT Plus' } : {}) });
    },
    /** Keeps files whose name contains `text` back until the returned function is called. */
    holdFile(text: string) { let release = () => {}; held = { text, until: new Promise<void>((r) => { release = r; }) }; return release; },
    /** What the person and one agent wrote each other, as the daemon says it. */
    chat(name: string) {
      const it = s.sessions.find((x) => x.name === name), lead = name === leadOf(it?.team);
      return s.messages.filter((m) => (m.author === 'operator' ? (m.recipients ?? m.delivered ?? m.undelivered ?? (lead ? [name] : [])).includes(name) : m.author === name && !(m.delivered ?? m.undelivered)?.length))
        .map((m) => ({ id: m.id, by_person: m.author === 'operator', body: m.body.replace(`@${name} `, ''), at: m.created_at, kind: m.kind?.startsWith('alert:') ? m.kind.slice(6) : m.kind === 'theirs' ? m.kind : undefined, answers: m.answers, at_once: m.at_once, item: s.items.find((i) => i.id === m.id), apart: s.items.some((i) => i.apart && [m.id, m.answers].includes(i.id)) || undefined, more: s.items.some((i) => i.with === m.id) ? s.items.filter((i) => i.with === m.id) : undefined, missed: !!m.undelivered?.includes(name), later: m.later, repo: m.team_repo_url, by: m.by, not_noted: s.refused.includes(m.id) || undefined, noted: m.author === 'operator' && s.mine.some((x) => x.message === m.id) ? s.mine.filter((x) => x.message === m.id) : undefined }));
    },
    /** An agent tells the person something of a kind. */
    tells(from: string, kind: string, text: string, more: object = {}) {
      const id = `msg-${s.items.length + 1}`, at = new Date().toISOString(), team = s.sessions.find((x) => x.name === from)?.team ?? '';
      const item = { id, kind, team, by: from, from, text, at, asked: at, ...more };
      s.items.push(item);
      if (!(more as any).with) s.messages.push({ id, author: from, body: text, created_at: item.at, kind: `alert:${kind}` }); // else it stands on the card of that one
      return item;
    },
    openOnes: (kind: string, team?: string) => s.items.filter((i) => i.kind === kind && !i.ended && (team === undefined || i.team === team)),
    /** The person has answered it, on whatever way. */
    answered(id: string, words: string, how = 'answered', as?: string) {
      const item = s.items.find((i) => i.id === id);
      Object.assign(item, { ended: new Date().toISOString(), how, said: words });
      s.messages.push({ id: as || `sent-${s.messages.length}`, author: 'operator', body: words, created_at: new Date().toISOString(), delivered: [item.from], answers: id });
      s.news();
    },
    /** Says to every open page that there is something new. */
    courseNews: () => ticks.forEach((r) => r.write('event: course\ndata: {}\n\n')),
    news: () => ticks.forEach((r) => r.write('event: tick\ndata: {}\n\nevent: chats\ndata: {}\n\n')),
    /** Agenity itself opens the chat with this agent. */
    opensChat: (agent: string) => ticks.forEach((r) => r.write(`event: connect\ndata: ${JSON.stringify({ kind: 'connect', meta: { agent } })}\n\n`)),
    /** Ends every connection, the streams too. */
    cut: () => server.closeAllConnections(),
    close: () => new Promise<void>((done) => { server.close(() => done()); server.closeAllConnections(); }),
  };
  const later = (ms: number) => new Promise((r) => setTimeout(r, ms));
  const ticks: ServerResponse<IncomingMessage>[] = [];
  const leadOf = (team?: string) => { const all = s.sessions.filter((x) => x.team === team); return (all.find((x) => x.plan) ?? all.find((x) => x.role === 'orchestrator') ?? all[0])?.name; };
  let runs = 1; // the number of the last run of an agent
  const seen = () => { const runsNow = !s.itself!.paid && s.itself!.state !== 'off'; return { name: 'Agenity', itself: true, live: runsNow, ...(runsNow ? { id: `Agenity-${runs}`, agent: 'claude-code' } : {}), ...s.itself }; };
  let accounts = 1;
  let held: { text: string; until: Promise<void> } | null = null;

  const placesNow = () => [...REGISTER.places.map((p: any) => (s.apart && p.id === 'here' ? { ...p, ...NOT_HERE } : p)), ...s.ownPlaces];
  function setup() {
    const models = [...REGISTER.providers, ...s.installed, ...s.ownModels];
    const subscriptions = [
      ...s.claude.map((a) => ({ id: a.id, name: 'Claude subscription', label: a.label, ended: a.ended })),
      ...s.vault.flatMap((v) => models.filter((p) => p.account === v.provider).map((p) => ({ id: v.id, name: p.name, label: v.label }))),
      ...s.installed.map((p) => ({ id: 'installation:' + p.account, name: p.name, label: 'The key of this installation', installation: true })),
    ];
    const accounts = [
      ...(s.builtin ? [{ id: 'embedded', kind: 'embedded', name: 'The built-in Git server', installation: true, trouble: s.builtinTrouble }] : []),
      ...s.providers.filter((p) => p.kind !== 'embedded').map((p) => ({ id: p.id, kind: p.kind, name: p.display_name, login: p.login, address: p.repo_url, installation: p.installation, sign_in: p.sign_in, ended: p.ended, rests: p.rests, app: p.app, new: p.app ? s.apps.find((a) => a.id === p.id)?.create ?? `${p.repo_url}/new` : undefined })),
    ];
    const places = placesNow().map((p: any) => ({ id: p.id, name: p.name, about: p.about, trust: p.trust, usd_per_hour: p.usd_per_hour, ready: p.ready, chosen: p.ready && s.chosen.places.includes(p.id), installation: s.ownPlaces.includes(p) || undefined }));
    const missing = s.isNew ? [['subscriptions', subscriptions], ['git', accounts], ['places', places.filter((p) => p.chosen)]].filter(([, has]) => !has.length).map(([step]) => step) : [];
    return {
      waits: s.waits || undefined, done: !missing.length, finished: s.chosen.finished, missing,
      subscriptions: { done: !missing.includes('subscriptions'), accounts: subscriptions },
      git: { ...(s.beside ? { beside: true } : {}), done: !missing.includes('git'), accounts, servers: s.gitServers, services: s.services, default: (accounts.find((a) => a.id === s.chosen.git_account) ?? accounts.find((a) => a.id !== 'embedded') ?? accounts[0])?.id ?? '' },
      places: { done: !missing.includes('places'), all: places, ...(s.asksThere.length ? { sign_ins: s.asksThere } : {}), ...(s.moves ? { moves: s.moves } : {}) },
      voice: { listen: s.voice.listen, speak: s.voice.speak },
    };
  }

  async function api(path: string, method: string, body: any, res: ServerResponse, query: URLSearchParams) {
    // What a person reads for a program and a model the daemon makes once and hands on (internal/register, NameOf).
    const called = (v: any): any => {
      if (Array.isArray(v)) return v.map(called);
      if (!v || typeof v !== 'object') return v;
      const o = Object.fromEntries(Object.entries(v).map(([k, x]) => [k, called(x)])) as any, program = o.program ?? o.agent, model = o.model || o.stat_sheet?.model_tier;
      if (typeof program !== 'string') return o;
      const nameOf = MODELS.get(model) ?? model, programOf = REGISTER.programs.find((p: any) => p.id === program)?.name ?? program;
      if ('does' in o) return { ...o, runs: [programOf, nameOf].filter(Boolean).join(', ') };
      return { ...o, program_name: programOf, ...(model && !o.model_name && { model_name: nameOf }) };
    };
    const json = (v: unknown, code = 200) => { res.writeHead(code, { 'content-type': 'application/json' }); res.end(JSON.stringify(v)); };
    const text = (t: string, code: number) => { res.writeHead(code, { 'content-type': 'text/plain' }); res.end(t); };
    if (s.closed && path !== '/healthz') return json({ ...s.closed, closed: true }, 403);
    const [, project, about] = path.match(/^\/api\/v1\/teams\/([^/]+)\/(people|open)$/) ?? [];
    if (project) {
      const all = s.inProject[project], since = new Date().toISOString();
      const prepared = s.of.users.grants.filter((g: any) => g.kind === 'mail' && (g.scope === 'all' || g.project === project));
      if (method === 'GET') return all ? json({ ...all, asked: [...(all.asked ?? []), ...prepared.map((g: any) => ({ mail: g.who, may: g.role, since: g.since }))] }) : json({ error: 'There is no project with this name here.' }, 404);
      s.aboutPeople.push([method, project, about, method === 'DELETE' ? query.toString() : body]);
      if (s.inProjectNo) return json({ error: s.inProjectNo }, 409);
      if (about === 'open') {
        s.elsewhere = s.elsewhere.filter((p) => p.name !== project);
        s.rights = { ...s.rights, [project]: { may: '', can: ['project.see', 'history.read'], people: [{ name: 'Grace', may: 'owns' }] } };
        return json({ ok: true, until: since });
      }
      if (method === 'DELETE') {
        const who = query.get('who'), mail = query.get('mail'), gone = all.people.find((p: any) => p.id === who);
        s.inProject[project] = { ...all, people: all.people.filter((p: any) => p !== gone), asked: all.asked.filter((p: any) => p.mail !== mail), others: [...(all.others ?? []), ...(gone ? [gone] : [])] };
        return json({ ok: true, name: gone?.name ?? mail });
      }
      if (body.mail) { s.inProject[project] = { ...all, asked: [...all.asked, { mail: body.mail, may: body.may, since, by: 'Ada' }] }; return json({ ok: true, name: body.mail, waits: true }); }
      const known = [...all.people, ...(all.others ?? []), ...(s.people?.people ?? [])].find((p: any) => p.id === body.who);
      s.inProject[project] = { ...all, pass_on: false, people: [...all.people.filter((p: any) => p.id !== body.who), { ...known, may: body.may, since: known.since ?? since, by: 'Ada' }], others: (all.others ?? []).filter((p: any) => p.id !== body.who) };
      return json({ ok: true, name: known.name });
    }
    const [, taken] = path.match(/^\/api\/v1\/sessions\/([^/]+)\/take-over$/) ?? [];
    if (taken && method === 'POST') {
      s.aboutPeople.push([method, taken, 'take-over', undefined]);
      if (s.inProjectNo) return json({ error: s.inProjectNo }, 409);
      s.sessions = s.sessions.map((a) => (a.name === taken ? { ...a, works_for: undefined, works_for_all: undefined } : a));
      return json({ ok: true, agents: [taken] });
    }
    const [, browser] = path.match(/^\/api\/v1\/people\/browsers\/([^/]+)$/) ?? [];
    if (browser && method === 'DELETE') { s.people.browsers = s.people.browsers.filter((b: any) => b.id !== browser); return json({ ok: true }); }
    const [, link] = path.match(/^\/api\/v1\/people\/links(?:\/([^/]+))?$/) ?? [];
    if (link && method === 'DELETE') { s.people.links = (s.people.links ?? []).filter((l: any) => l.id !== link); return json({ ok: true }); }
    if (path === '/api/v1/people/links' && method === 'POST') {
      const made = { id: `link-${(s.people.links ?? []).length + 1}`, for: body.for ?? '', until: new Date(Date.now() + 86_400_000).toISOString() };
      s.people.links = [...(s.people.links ?? []), made];
      return json({ ...made, code: 'opens-once' });
    }
    const [, leaver, ofGit] = path.match(/^\/api\/v1\/people\/([^/]+)(\/git)?$/) ?? [];
    if (ofGit) return s.gitOf ? json({ accounts: s.gitOf[leaver] ?? [] }) : json({ error: 'No answer about Grace.' }, 500);
    if (leaver && leaver !== 'me' && method === 'DELETE') { s.tookOut = { id: leaver, ...body }; s.people.people = s.people.people.map((p: any) => (p.id === leaver ? { ...p, out: true } : p)); return json({ ok: true }); }
    if (path === '/api/v1/setup') {
      if (method === 'PUT') {
        if (body.places && !body.places.length) return json({ error: 'One place has to stay ticked, because an agent has to run somewhere. To leave this one, tick another one first.' }, 422);
        if (s.moves && body.moves !== undefined) s.moves.on = body.moves;
        Object.assign(s.chosen, body);
      }
      return json(setup());
    }
    if (path === '/api/v1/setup/models') {
      if (body.address.includes('nowhere')) return json({ error: 'This address does not answer. Check it and try again.' }, 422);
      if (!body.model) return json({ models: ['small', 'big'] });
      const id = 'own-' + body.name.toLowerCase().replaceAll(' ', '-');
      s.ownModels.push({ id, name: body.name, account: id, offers: { 'openai-chat': body.address }, models: [{ id: body.model, name: body.model, leads: true, limits: {} }] });
      s.vault.push({ id: 'key-' + id, label: body.name, provider: id });
      return json({ id, model: body.model }, 201);
    }
    if (method === 'DELETE') {
      const last = decodeURIComponent(path.split('/').pop()!);
      if (path.startsWith('/api/v1/setup/models/')) { s.ownModels = s.ownModels.filter((m) => m.id !== last); s.vault = s.vault.filter((v) => v.provider !== last); return json({ ok: true }); }
      if (path.startsWith('/api/v1/vault/')) { s.vault = s.vault.filter((v) => v.id !== last); return json({ ok: true }); }
      if (path === '/api/v1/git-providers/') { const id = query.get('id'); s.apps = s.apps.filter((a) => a.id !== id); s.providers = s.providers.filter((p) => p.id !== id); s.earlier = s.earlier.filter((p) => p.account !== id); return json({ ok: true }); }
    }
    if (path === '/api/v1/repositories') {
      if (method !== 'POST') return json({ projects: s.earlier });
      const on = s.providers.find((p) => p.id === body.account), full = `${on.login}/${body.name}`;
      if (on.app) return json({ error: `A new project at ${on.display_name} is made there: ${on.repo_url}/new?name=${body.name}. Then Agenity is let in there, under your picture, My accounts, and the project is chosen in the list.` }, 422);
      if (s.repos[on.id]?.includes(full)) return json({ error: `${on.display_name} has a project ${body.name} already. Choose it in the list, or take another name.` }, 409);
      (s.repos[on.id] ??= []).push(full);
      return json({ account: on.id, repo: { name: body.name, full_name: full, clone_url: `${on.repo_url}/${full}.git`, visibility: body.private ? 'private' : 'public' } }, 201);
    }
    if (path.startsWith('/api/v1/arrivals')) {
      const says = () => json({ id: 'brought-1', public: s.arrivalPublic, arrival: s.arrival, work: s.arrivalWork, here: query.get('here') ? s.arrivalHere : [] });
      if (path.endsWith('/sort')) { s.arrivalWork = null; if (s.arrival) s.arrival.state = 'look'; return json({ ok: true }); }
      if (path.endsWith('/begin')) { s.arrivalSays = body; if (!s.arrivalWork) Object.assign(s.arrival, { state: 'begun', begun: '2026-01-02T10:00:00Z', became: { pull: 12, pull_link: 'https://git.example.org/pulls/12', inside: 2 } }); return json({ work: s.arrivalWork }); }
      if (path.includes('/held/')) return json({ text: s.arrivalHeld });
      if (path.includes('/files/')) return json({ name: s.arrival.files[Number(path.split('/').pop())].name, text: s.arrivalFile });
      if (method === 'PATCH') {
        s.saidOf.push(body);
        if (body.let) {
          const f = s.arrival.files[body.let.file];
          f.out = f.out.filter((n: number) => n < body.let.line || n > Math.max(body.let.line, body.let.to ?? 0));
          return json({ arrival: s.arrival, work: s.arrivalWork });
        }
        if (/password is/.test(body.text ?? '') && !body.sure) return json({ error: 'These words could hold a password or a key. Others can read them later.', held: true }, 422);
        const t = s.arrival.things.find((one: any) => one.id === body.thing), q = (s.arrival.asks ?? []).find((one: any) => one.id === body.ask);
        if (!t && !q) return json({ error: 'This is not there any more. Look at the page again.' }, 404);
        if (q) q.answer = body.says;
        if (t) for (const key of ['take', 'kind', 'text', 'nobody']) if (body[key] !== undefined) t[key] = body[key];
        if (t && body.nobody !== undefined) Object.assign(t, { names: !body.nobody, way: body.nobody ? 'ticket' : 'inside' });
        return json({ arrival: s.arrival });
      }
      if (method === 'DELETE') { s.arrival = null; return json({ ok: true }); }
      if (method === 'POST') {
        if (s.arrivalNo) return json({ error: s.arrivalNo }, 422);
        s.arrival = structuredClone(BROUGHT);
        if (s.arrivalWork) s.arrival.state = 'reads';
      }
      return says();
    }
    if (path === '/healthz') await later(s.healthTakes);
    if (path === '/healthz') return json({ ok: true, sessions: s.sessions.length, container_runtime: s.runtime, version: s.version, profile: { auth: s.auth } });
    const [, spender] = path.match(/^\/api\/v1\/sessions\/([^/]+)\/money$/) ?? [];
    if (spender) {
      s.answers.push(body);
      if (body.usd <= 2) return json({ error: '$2.10 are used already. Say more than that' }, 400);
      s.sessions = s.sessions.map((x) => (x.name === spender ? { ...x, stat_sheet: { token_budget_usd: body.usd } } : x));
      return json({ delivered: true });
    }
    if (path === '/api/v1/sessions' && method === 'POST') {
      const has = body.said && s.messages.find((m) => m.id === body.said); // the same wish a second time, as once.go
      if (has) return json(s.sessions.find((x) => x.name === has.delivered[0]), 200);
      s.launched.push(body);
      await later(s.launchTakes);
      if (res.destroyed) return; // the page went away: the daemon starts no agent then
      if (body.name === s.failLaunchOf) return json({ error: s.launchError }, 400);
      if (s.untrusted) return json({ error: s.launchError, trust: s.untrusted }, 400);
      if (s.noMemory && !(body.anyway && s.noMemory.anyway === body.anyway)) return json(s.noMemory, 409);
      if (body.goal) {
        const address = body.clone_url || `http://git.here/agenity/${body.cwd.split('/').pop()}.git`;
        s.earlier = [{ account: body.provider_id, address, folder: body.name, used: new Date().toISOString() }, ...s.earlier.filter((p) => p.address !== address || p.account !== body.provider_id)];
      }
      s.sessions.push(agent(body.name, body.goal ? { team: body.team, role: 'orchestrator', plan: { goal: body.goal } } : { team: body.team || 'default', roles: body.roles }));
      if (body.goal) s.messages.push({ id: body.said || 'm1', author: 'operator', body: `@${body.name} ${body.goal}`, created_at: new Date().toISOString(), delivered: [body.name] });
      if (body.goal) s.news(); // as the daemon does when somebody was told something: a page that has read its list already reads it anew
      return json(agent(body.name), 201);
    }
    if (path === '/api/v1/speech/say' && s.says) return s.says(body.text, res);
    if (path === '/api/v1/speech/begin') return json({ since: ++s.talks });
    if (path === '/api/v1/speech') return json({ listen: s.voice.listen, speak: s.voice.speak });
    if (path === '/api/v1/voice/connect') {
      const place = s.voice.voices.find((v: any) => v.id === body.voice).at.find((p: any) => p.place === body.place);
      return json((place.connect = { url: 'https://iogrid.example/yes?code=ABCD', code: 'ABCD' }));
    }
    if (path === '/api/v1/voice' && method === 'PUT') {
      s.voices.push(body);
      const who = (half: 'listens' | 'speaks', p: any) => {
        if (!p.voice) return { ...p, name: '', languages: [], state: 'off' };
        const v = s.voice.voices.find((v: any) => v.id === p.voice);
        return { ...p, name: p.voice === 'browser' ? '' : v.name, languages: v[half].languages ?? [], voices: v[half].voices, files: v.at.find((a: any) => a.place === p.place)?.files, by: v.at.find((a: any) => a.place === p.place)?.by, ...(p.place === 'here' || s.voiceWaits ? { state: 'starting', reason: s.voiceWaits || 'It fetches its models, only this once: 12 of 708 MB are here.' } : { state: 'ready' }) };
      };
      const { key, ...own } = body.own ?? {};
      s.voice = { ...s.voice, chosen: true, listen: who('listens', body.listen), speak: who('speaks', body.speak), ...(body.own ? { own: { ...own, key_id: key ? 'k1' : s.voice.own?.key_id } } : {}) };
    }
    if (path === '/api/v1/voice') return json(s.voice);
    if (path === '/api/v1/tasks') return json({ tasks: s.tasks.filter((t) => !query.get('to') || t.to === query.get('to')) });
    if (path.startsWith('/api/v1/tasks/')) return json({ input: { parts: [{ kind: 'text', text: s.tasks.find((t) => t.id === path.split('/').pop())?.whole }] } });
    if (path === '/api/v1/peers') return json({ peers: s.peers });
    if (path === '/api/v1/projects' && method === 'GET') return json({ hub: '', projects: s.projects, invitation: s.invitation || undefined });
    if (path.startsWith('/api/v1/projects')) {
      s.projectCalls.push({ method, path: path.slice('/api/v1/projects'.length), ...body });
      return s.projectNo ? json({ error: s.projectNo }, 409) : json(s.projectSays);
    }
    if (path === '/api/v1/folders/trusted') {
      if (body.folder !== s.untrusted) return json({ error: 'no such folder' }, 400);
      s.untrusted = '';
      return json({ trusted: body.folder });
    }
    const [, whose] = path.match(/^\/api\/v1\/sessions\/([^/]+)\/changes$/) ?? [];
    if (whose) {
      res.setHeader('cache-control', 'no-store'); // as the daemon: a browser keeps a 410 for good
      const found = s.changes[decodeURIComponent(whose)], file = query.get('file');
      if (!found) return json({ error: 'the agent is not running', live: false }, 410);
      const answer = file ? (query.get('whole') ? found.whole : found.files)?.[file] : found.list;
      return answer ? json(answer) : json({ error: 'no such file' }, 404);
    }
    const [, goesOn] = path.match(/^\/api\/v1\/sessions\/([^/]+)\/continue$/) ?? [];
    if (goesOn) {
      const runs = { program: 'claude-code', model: 'claude-sonnet-5-6', account: 'work', name: 'Sonnet 5.6', runs: 'Claude Code', from: 'ann@example.org', now: true };
      if (method !== 'POST') return json(s.onto[goesOn] ?? { now: runs, options: [runs] });
      s.continued.push([goesOn, body]);
      if (s.continueReads && body.anyway !== 'reads') return json({ error: s.continueReads, anyway: 'reads' }, 409);
      return s.continueNo ? json({ error: s.continueNo }, 422) : json({ ok: true, name: goesOn });
    }
    const [, from] = path.match(/^\/api\/v1\/sessions\/([^/]+)\/files$/) ?? [];
    if (from) {
      const saved = s.changes[decodeURIComponent(from)]?.saved?.[query.get('file') ?? 'all'];
      if (saved === undefined) return json({ error: 'there is no such file' }, 404);
      if (saved === 'too big') return json({ error: 'this file is too big to download here' }, 413);
      res.writeHead(200, { 'content-type': 'application/octet-stream', 'content-disposition': 'attachment' });
      return void res.end(saved);
    }
    const [, one, call] = path.match(/^\/api\/v1\/sessions\/([^/]+)(?:\/(start|start-fresh|restart|stop))?$/) ?? [];
    const now = (state: object) => { s.sessions = s.sessions.map((x) => (x.name === one ? { ...x, coming_back: undefined, note: undefined, exited: false, chat: undefined, ...state } : x)); };
    if (one && s.refuses) return json({ error: s.refuses.error }, s.refuses.code);
    if (one && s.notKept && (call || method === 'DELETE') && query.get('anyway') !== 'true' && s.sessions.find((x) => x.name === one)?.where) return json({ error: s.notKept, anyway: true }, 409);
    if (one === 'Agenity' && s.itself) {
      if (call !== 'restart') return json({ error: 'Agenity itself is always here, so that you have somebody to speak with. You can start it again and choose its model.' }, 409);
      runs++;
      return json(seen());
    }
    if (path === '/api/v1/me') {
      if (method === 'PUT' && s.starsNo) return json({ error: s.starsNo }, 422);
      if (method === 'PUT') s.stars = body.stars;
      return json({ stars: s.stars });
    }
    if (path === '/api/v1/itself') {
      if (method !== 'PUT') return json({ options: s.itselfOptions, steps: s.itselfSteps });
      s.itselfChosen.push(body);
      if (s.itselfNo) return json({ error: s.itselfNo }, 422);
      const now = s.itselfOptions.find((o) => o.program === body.program && o.model === body.model);
      s.itselfOptions = s.itselfOptions.map((o) => ({ ...o, chosen: o === now || undefined }));
      s.itself = { untried: now.untried, ...(now.program ? { program: now.runs, model: now.name, account: now.account ?? 'my plan' } : { paid: true, model: now.name, account: now.from }) };
      return json({ itself: seen() });
    }
    if (call === 'stop') { now({ live: false, coming_back: { state: 'stopped' } }); return json({ stopped: one }); }
    if (call) {
      if (s.noMemory && call !== 'restart' && !(s.noMemory.anyway && query.get('anyway') === String(s.noMemory.anyway))) return json(s.noMemory, 409);
      if (s.startTakes) now({ live: false, coming_back: { state: 'starting' } });
      await later(s.startTakes);
      now({ id: `${one}-${++runs}`, live: true, created_at: new Date().toISOString() });
      return json(s.sessions.find((x) => x.name === one) ?? {});
    }
    if (one && method === 'DELETE') { s.sessions = s.sessions.filter((x) => x.name !== one); return json({ stopped: one }); }
    if (path === '/api/v1/claude-logins') {
      const login = { id: 'login-' + (s.logins.length + 1), account: body.account || (body.kind === 'chatgpt' ? 'chatgpt-1' : 'account-1'), kind: body.kind, there: body.there, over: false, signed_in: false };
      s.logins.push(login);
      await s.beginWaits;
      return json({ id: login.id, account: login.account });
    }
    const [, window] = path.match(/^\/api\/v1\/claude-logins\/([^/]+)$/) ?? [];
    if (window) return json(s.logins.find((l) => l.id === window) ?? { error: 'This window has ended. Start again.' }, s.logins.some((l) => l.id === window) ? 200 : 404);
    const [, whom] = path.match(/^\/api\/v1\/claude-accounts\/([^/]+)$/) ?? [];
    if (whom && method === 'PATCH') { Object.assign(s.claude.find((a) => a.id === whom), 'use' in body ? { use: body.use } : { name: body.name, label: body.name }); return json({ id: whom }); }
    if (path === '/api/v1/people/me' && method === 'PATCH') {
      if (body.read) s.people.found = false;
      if (body.browsers) s.people.browsers = s.people.browsers.map(({ new: _, ...b }: any) => b);
      return json({ ok: true });
    }
    const release = (id: string) => `agenity-${id}`;
    if (path === '/api/v1/clusters' && method === 'GET') return json({ ...s.clusters, clusters: s.clusters.clusters.map((c) => ({ ...c, remove: `helm uninstall ${release(c.id)} --namespace agenity` })) });
    const [, cluster = '', anew] = path.match(/^\/api\/v1\/clusters(?:\/([^/]+?)(\/again)?)?$/) ?? [];
    if (path === '/api/v1/clusters' || anew) { // as internal/runtimehttp/clusters.go answers
      const until = new Date(Date.now() + 3_600_000).toISOString();
      if (!anew && !/^[a-z0-9][a-z0-9 .-]{0,39}$/i.test(body.name)) return json({ error: 'A name has up to 40 letters, digits, spaces, dots and dashes, and begins with a letter or a digit.' }, 400);
      const one = s.clusters.clusters.find((c) => c.id === cluster) ?? { id: `c-${s.clusters.clusters.length + 9}`, name: body.name, state: 'expected', since: until };
      if (!anew) s.clusters.clusters.push(one);
      one.awaited = true;
      return json({ id: one.id, name: one.name, until, look: `kubectl --namespace agenity logs deployment/${release(one.id)}-pods`, ...s.newCluster,
        command: `helm upgrade --install ${release(one.id)} ${s.newCluster.file ? './agenity-0.36.0.tgz' : 'https://agenity.example.org/building/agenity-0.36.0.tgz'} --namespace agenity --create-namespace --reset-then-reuse-values --set-string home.line=${'bWFkZS11cA'.repeat(24)}` });
    }
    if (cluster && method === 'DELETE') { s.clusters.clusters = s.clusters.clusters.filter((c) => c.id !== cluster); return json({ ok: true }); }
    if (path === '/api/v1/phones' && method === 'POST') {
      const door = Buffer.from(JSON.stringify({ to: 'hub+' + s.hub, as: 'p' + s.calls.length, token: 'k'.repeat(43), key: 'SHA256:' + 'f'.repeat(43) })).toString('base64url');
      s.phoneCode = { id: 'p' + s.calls.length, link: s.hub + '/phone#' + door, until: new Date(Date.now() + 600_000).toISOString() };
      return json(s.phoneCode, 201);
    }
    const [, phone] = path.match(/^\/api\/v1\/phones\/([^/]+)$/) ?? [];
    if (phone && method === 'DELETE') { s.phones = s.phones.filter((p) => p.id !== phone); return json({ ok: true }); }
    if (path === '/api/v1/claude-accounts' && method === 'PATCH') { s.handOver = body.hand_over; return json({}); }
    const [, moves] = path.match(/^\/api\/v1\/claude-accounts\/([^/]+)\/hand-over$/) ?? [];
    if (moves && s.accountInUse) return json({ error: s.accountInUse }, 400);
    if (moves) { s.claude.find((a) => a.id === moves).moves = true; return json({ id: moves }); }
    if (whom && s.accountInUse) return json({ error: s.accountInUse }, 409);
    if (whom) { s.claude = s.claude.filter((a) => a.id !== whom); return json({ id: whom }); }
    if (path === '/api/v1/git-providers' && method === 'POST') {
      if (body.repo_url.includes('nowhere')) return json({ error: 'nowhere.example.com does not answer.' }, 422);
      const login = ({ good: 'ada', 'good of bob': 'bob' } as Record<string, string>)[body.token]; // a token is that of a person
      if (!login) return json({ error: 'the token was refused' }, 422);
      const there = s.services.find((one) => one.kind === body.kind);
      if (body.stands && body.stands !== there?.stands) return json({ error: `${there?.name} has changed since this page was opened. Look at it once more, then connect the account.` }, 409);
      const known = s.providers.find((p) => p.repo_url === body.repo_url && p.login === login);
      const saved = { id: known?.id ?? body.kind + '-' + ++accounts, kind: body.kind, repo_url: body.repo_url, login, display_name: `${login} at ${new URL(body.repo_url).host}`, commit_name: login === 'ada' ? 'Ada Lovelace' : 'Bob', registered_at: `2026-01-0${accounts}T00:00:00Z` };
      s.providers = [...s.providers.filter((p) => p !== known), saved];
      return json({ ok: true, id: saved.id, login, name: saved.display_name });
    }
    if (path === '/api/v1/git-apps' && method === 'POST') {
      if (body.server.startsWith('http:')) return json({ error: 'This server has to be reached over https://, because GitHub sends a key over it.' }, 422);
      s.appAsked = body;
      return json({ action: `${s.url}/their-github?state=word`, manifest: '{"name":"agenity-x"}' });
    }
    if (path === '/api/v1/git-apps' && method === 'PATCH') s.apps = s.apps.map((a) => (a.id === body.id ? { ...a, workflows: body.workflows } : a));
    if (path === '/api/v1/git-apps' || path === '/api/v1/git-apps/look') return json({ apps: s.apps });
    if (path === '/api/v1/git-accounts/sign-in') {
      return s.signInNo ? json({ error: s.signInNo }, 422) : json({ address: `${s.url}/their-git-server?server=${body.server}&to=${body.from === 'setup' ? 'setup=git' : 'settings=accounts'}` });
    }
    if (path === '/api/v1/repo-address') {
      const says = s.addresses[body.address] ?? { address: body.address, provider_id: '' };
      return json(says, says.error ? 422 : 200);
    }
    // What has not changed says so by its tag, as writePacked does it.
    const tagged = (v: unknown) => { const all = JSON.stringify(v); res.writeHead(200, { 'content-type': 'application/json', etag: `"${createHash('sha1').update(all).digest('hex')}"` }); res.end(all); };
    if (path === '/api/v1/kanban/move') {
      s.moved.push(body);
      if (s.boardError) return json({ error: s.boardError }, 422);
      const card = s.board.cards.find((c: any) => c.number === body.number), column = s.lands[body.number] ?? body.to;
      Object.assign(card, { column, updated: new Date().toISOString() }, column === 'proven' ? { asked: undefined } : {});
      if (column === 'proven') delete s.sheets[body.number]?.asked;
      const passed = column === 'proven', failed = !!body.said && column === 'work';
      for (const q of s.openOnes('question').filter((q) => q.proof && q.ticket === body.number)) { // as Server.tellsOf
        if (passed || failed) s.answered(q.id, passed ? 'It works' : `It does not work: ${body.said}`);
        else Object.assign(q, { ended: new Date().toISOString(), how: 'closed', said: `Ticket #${body.number} does not wait for its proof any more.` });
      }
      s.news();
      return json({ ok: true, column, ...(body.said && s.told ? { told: s.told } : {}) });
    }
    if (path === '/api/v1/kanban/size') {
      if (s.boardError) return json({ error: s.boardError }, 422);
      s.sized.push(body);
      const card = s.board.cards.find((c: any) => c.number === body.number);
      card.points = body.points;
      delete card.guessed;
      delete card.dealt;
      if (card.column === 'wishes' && card.named) card.column = 'ready';
      s.sheets[body.number] = { ...s.sheets[body.number], yours: true };
      s.news();
      return json({ ok: true });
    }
    if (path === '/api/v1/asks') return tagged(s.asksOf[query.get('project') ?? ''] ?? s.asks);
    if (path === '/api/v1/kanban') return s.boardError ? json({ error: s.boardError }, 422) : tagged(tableOf(query.get('repo')!, s.board, query.has('all')));
    const [, ofTeam, number, proof] = path.match(/^\/api\/v1\/teams\/([^/]+)\/tickets\/(\d+)(?:\/pictures\/([^/]+))?$/) ?? [];
    if (ofTeam) {
      const at = s.sessions.find((x) => (query.get('agent') ? x.name === query.get('agent') : x.team === decodeURIComponent(ofTeam)) && x.repo_url);
      const card = s.board.cards.find((c: any) => c.number === Number(number));
      if (!at || !card) return json({ error: at ? `There is no issue #${number}.` : 'There is no project with this name here, or it is at no Git server.' }, 404);
      if (proof) { res.writeHead(200, { 'content-type': 'image/png' }); return res.end(PNG); }
      return tagged(sheetOf(at.repo_url, card, s.sheets[card.number], s.board.server, s.board.epics));
    }
    if (/^\/api\/v1\/teams\/[^/]+\/ticket-mentions$/.test(path)) return json(s.named);
    if (path === '/api/v1/register') { // what the daemon says (web/tests/register.json), with the accounts of the test
      const may = (a: any) => !s.owners[a.id]; // theirs
      const accounts = (kind: string) => (kind === 'claude-oauth' ? s.claude.filter((a) => !a.maker) : kind === 'chatgpt' ? s.claude.filter((a) => a.maker === kind) : s.vault.filter((v) => v.provider === kind)).filter(may).map(({ id, label }) => ({ id, label }));
      const programs = REGISTER.programs.map((p: any) => (p.id === 'opencode' ? { ...p, providers: { ...p.providers, ...Object.fromEntries([...s.installed, ...s.ownModels].map((i) => [i.id, 'openai-chat'])) } } : s.apart && p.id === 'codex' ? { ...p, ...WAITS } : p));
      return json({ ...REGISTER, lead: runsOn(s.of.roles, 'tech-lead'), roles: REGISTER.roles.map((r: any) => ({ ...r, runs_on: runsOn(s.of.roles, r.id) })), programs, providers: [...[...REGISTER.providers, ...s.ownModels].map((p: any) => ({ ...p, accounts: accounts(p.account) })), ...s.installed.map((p) => ({ ...p, accounts: [...accounts(p.account), { id: 'installation:' + p.account, label: 'The key of this installation' }] }))], places: placesNow().map((p: any) => ({ ...p, accounts: accounts(p.account) })) });
    }
    if (path === '/api/v1/vault' && method === 'POST') {
      if (body.value !== 'good') return text('the key was refused', 400);
      s.vault.push({ id: 'key-' + body.provider, label: body.provider, provider: body.provider });
      return json({ id: 'key-' + body.provider }, 201);
    }
    const view = path.startsWith('/api/v1/workspaces/') && path.split('/').pop()!;
    if (view) return s.views[view] ? json(s.views[view]) : json({ error: 'not found' }, 404);
    if (path === '/api/v1/chats') {
      return json({ inbox: countsOf(s), talks: s.talks, for_you: s.openOnes('question').length, to_look_at: s.openOnes('look').length, chats: [...(s.itself ? [{ name: 'Agenity', team: 'Agenity' }] : []), ...s.sessions].map((x) => {
        const all = s.chat(x.name).filter((m) => m.kind !== 'shift' && m.kind !== 'theirs'), last = all.at(-1);
        const is = x as any, needs = is.exited ? undefined : is.far?.state === 'sign_in' ? 'sign_in' : ['sign_in', 'plan'].includes(is.halt?.kind) ? is.halt.kind : undefined; // as needsOf in needs.go
        return { needs, ...(x.name === 'Agenity' ? { itself: true, ...s.itself } : is.chat), name: x.name, team: x.team, lead: x.name === leadOf(x.team), last: last && { by_person: last.by_person, by: last.by, text: last.body, at: last.at }, open: s.openOnes('question').filter((q) => q.from === x.name), unread: all.filter((m) => !m.by_person && (!m.kind || ['question', 'answer'].includes(m.kind)) && m.at > (s.seen[x.name] ?? '')).length };
      }).sort((a, b) => (b.last?.at ?? '').localeCompare(a.last?.at ?? '')), git: s.git });
    }
    if (path === '/api/v1/home/visit') { s.visits.push(body.project); return json({ ok: true }); }
    if (path === '/api/v1/home') {
      const names = [...new Set(s.sessions.map((x) => x.team).filter(Boolean))].sort() as string[];
      const all = !query.has('project') && names.length !== 1, of = query.get('project') ?? names[0] ?? '', mine = all ? undefined : of;
      if (query.has('project') && !names.includes(of)) return json({ error: `There is no project "${of}" any more.` }, 404);
      const then = query.has('at') ? { past: true, now: query.get('at'), for_you: 0, questions: [], look: [], kept: 0, decided: [], ...s.homeThen?.(Date.parse(query.get('at')!)) } : {};
      const line = (name: string) => ({ name, says: 'Nobody is at work now.', proven: 0, of: 0, ...s.home[name], for_you: s.openOnes('question', name).length, at_work: s.home[name]?.work?.length ?? 0, to_look_at: s.openOnes('look', name).length });
      const work = all ? names.flatMap((t) => s.home[t]?.work ?? []) : s.home[of]?.work ?? [];
      const here = s.sessions.filter((a) => all || a.team === of), rest = here.flatMap((a) => (restOf(a) ? [{ team: a.team, who: a.name, lead: a.name === leadOf(a.team) || undefined, ...restOf(a) }] : [])).sort((a, b) => Number(!!b.lead) - Number(!!a.lead));
      return json({
        all: all || undefined, names, waited: [], kept: s.kept.length, news: [], more_news: 0, since: new Date(Date.now() - 864e5).toISOString(), first: false, tickets: '', now: new Date().toISOString(), ...line(all ? '' : of),
        work, at_work: work.length, rest, all_rest: rest.length > 0 && rest.length === here.length, questions: s.openOnes('question', mine), look: s.openOnes('look', mine), decided: s.openOnes('decision', mine), projects: all ? names.map(line) : [], for_you: s.openOnes('question', mine).length, to_look_at: s.openOnes('look', mine).length, ...(s.home[of]?.past ? s.home[of] : {}), ...then,
      });
    }
    const [, shown, which] = path.match(/^\/api\/v1\/(?:for-you|kept)\/([^/]+)\/files\/(\d+)$/) ?? [];
    if (shown) {
      const file = Object.values(s.shown[shown] ?? {})[+which];
      if (file === undefined) return json({ error: 'This file is not there any more.' }, 404);
      res.writeHead(200, { 'content-type': 'application/octet-stream', 'content-disposition': 'attachment', 'content-length': Buffer.byteLength(file) });
      return res.end(file);
    }
    const [, looked] = path.match(/^\/api\/v1\/for-you\/([^/]+)\/keep$/) ?? [];
    if (looked) {
      const item = s.items.find((i) => i.id === looked);
      if (s.forYouNo) return json({ error: s.forYouNo }, 422);
      if (item.ended) return json({ error: 'You have kept this already.', item }, 409);
      s.sent.push(body);
      Object.assign(item, { ended: new Date().toISOString() }, { project: { how: 'kept', where: 'docs/kept/order.html', link: 'https://git.example.org/ada/shop/blob/main/docs/kept/order.html' }, me: { how: 'kept for me', where: '' }, nobody: { how: 'not kept' } }[body.for as string]);
      if (body.for === 'me') s.kept.unshift({ ...item, kind: 'kept', noted: item.ended });
      s.news();
      return json({ item });
    }
    if (path === '/api/v1/kept') return json({ kept: s.kept });
    if (/^\/api\/v1\/mine(\/|$)/.test(path)) {
      if (s.mineTakes) await new Promise((r) => setTimeout(r, s.mineTakes));
      if (s.mineNo) return json({ error: s.mineNo[1] }, s.mineNo[0]);
      const which = decodeURIComponent(path.split('/')[4] ?? ''), all = [...s.mine, ...s.kept], it = all.find((x) => x.id === which);
      const repo = s.sessions.find((x) => x.team === body?.team && x.repo_url);
      const nowhere = { error: 'This project has no repository at a Git server, so nothing can hold only there. Say it for all your projects, or give the project a repository first.' };
      const holds = body?.team ? { project: repo?.repo_url, team: body.team } : { project: undefined, team: undefined };
      const receipt = (of: any[], copies: string) => ({ things: of.length, files: of.reduce((n, x) => n + (x.files?.length ?? 0), 0), stays: [...(of.some((x) => x.message) ? ['conversation'] : []), 'maker', copies] });
      if (method !== 'GET') s.sent.push([method, path.replace('/api/v1/mine', ''), body]);
      if (which === 'search') return json(s.mineFinds[query.get('q')!] ?? { results: [], near: [] });
      if (which === 'along') { res.writeHead(200, { 'content-type': 'application/zip', 'content-disposition': 'attachment; filename="agenity-mine-2027-01-06.zip"' }); return res.end('PK'); }
      if (which === 'off-the-record') { s.mineOff = body.off; s.news(); return json({ off: s.mineOff }); }
      if (!which && method === 'GET') return json({ things: all, place: all.length ? s.minePlace : '', safe: s.mineSafe, lost: s.mineLost, off: s.mineOff, shared: s.mineShared, several: s.mineSeveral });
      if (body?.team && !repo) return json(nowhere, 422);
      if (!which && method === 'POST') { s.mine.unshift({ id: `own-${s.mine.length + 1}`, kind: 'said', text: body.text, ...holds, at: new Date().toISOString(), noted: new Date().toISOString() }); return json(s.mine[0], 201); }
      if (!which) { const r = receipt(all, 'sealed'); s.mine = []; s.kept = []; s.news(); return json(r); }
      if (!it) return json({ error: 'There is nothing at this place that you can read.' }, 404);
      if (method === 'DELETE') { s.mine = s.mine.filter((x) => x !== it); s.kept = s.kept.filter((x) => x !== it); s.news(); return json(receipt([it], 'copies')); }
      Object.assign(it, body.team === undefined ? {} : holds, body.text ? { text: body.text } : {}, { changed: new Date().toISOString() });
      return json(it);
    }
    if (path.startsWith('/api/v1/kept/') && method === 'DELETE') { s.kept = s.kept.filter((k) => k.id !== path.split('/').at(-1)); s.news(); return json({ ok: true }); }
    const [, thing, does] = path.match(/^\/api\/v1\/for-you\/([^/]+)\/(answer|take-back)$/) ?? [];
    if (thing) {
      const item = s.items.find((i) => i.id === thing);
      if (s.forYouNo) return json({ error: s.forYouNo }, 500);
      if (!item) return json({ error: 'This is not there any more.' }, 404);
      if (item.ended) return json({ error: `This is answered already: “${item.said}”`, item }, 409);
      s.sent.push(body);
      s.answered(thing, body.text || 'I take this back.', does === 'answer' ? 'answered' : 'taken back');
      return json({ id: s.messages.at(-1).id, at: s.messages.at(-1).created_at, to: item.from }, 201);
    }
    const [, talker, asked] = path.match(/^\/api\/v1\/chats\/([^/]+)\/(messages|read)$/) ?? [];
    if (talker) {
      const name = decodeURIComponent(talker);
      if (!s.sessions.some((x) => x.name === name) && !(s.itself && name === 'Agenity')) return json({ error: `There is no agent with the name "${name}" any more.` }, 404);
      if (asked === 'read') { s.seen[name] = body.at; return json({ ok: true }); }
      if (method === 'GET') return json({ messages: s.chat(name), off: s.mineOff });
      if (body.by && body.by !== s.people?.me?.id) return json({ error: 'Somebody else is signed in here now.', other: true }, 409); // as fromPage
      const has = body.id && s.messages.find((m) => m.id === body.id);
      if (has) return json({ id: has.id, at: has.created_at }); // it came already, and only the answer was lost
      s.sent.push(body);
      const ended = s.openOnes('question').filter((q) => body.answers?.includes(q.id));
      if (ended.length) for (const q of ended) s.answered(q.id, body.body, 'answered', body.id);
      else s.messages.push({ id: body.id || `sent-${s.messages.length}`, author: 'operator', body: body.body, created_at: new Date().toISOString(), delivered: [name] });
      return json({ id: s.messages.at(-1).id, at: s.messages.at(-1).created_at }, 201);
    }
    if (/^\/api\/v1\/teams\/[^/]+\/stream$/.test(path)) { res.writeHead(200, { 'content-type': 'text/event-stream' }); res.write(': hello\n\n'); ticks.push(res); return; }
    if (path === '/api/v1/events/stream') { res.writeHead(200, { 'content-type': 'text/event-stream' }); res.write(': hello\n\n'); ticks.push(res); return; }
    if (path.startsWith('/api/v1/skill-fit')) {
      if (method === 'PUT' && body.checks !== undefined) s.skillFit.checks = body.checks;
      else if (method === 'PUT') s.skillFit.models.find((m: any) => m.model === body.model).fits[body.skill] = body.level ? { level: body.level, by: 'person', on: '2026-03-10', models: [body.model] } : { level: 'full', by: '' };
      else if (method === 'POST') s.skillFit.trial = { program: body.program, model: body.model, since: '2026-03-10T12:00:00Z', step: 1, of: 3, skill: 'code-review' };
      return json(called(s.skillFit));
    }
    const [, rests] = path.match(/^\/api\/v1\/teams\/([^/]+)\/pause$/) ?? [];
    if (rests && method === 'POST') {
      if (s.pauseNo) return json({ error: s.pauseNo }, 403);
      if (body.paused) s.paused[rests] ??= { by: 'Ada', since: new Date().toISOString() }; else delete s.paused[rests];
      return json({ paused: s.paused[rests] ?? null });
    }
    const [, run] = path.match(/^\/api\/v1\/teams\/([^/]+)\/course$/) ?? [];
    const [, waits] = path.match(/^\/api\/v1\/teams\/([^/]+)\/waited$/) ?? [];
    if (waits) return json(s.waited(query.get('at')));
    const [, leaks] = path.match(/^\/api\/v1\/teams\/([^/]+)\/found$/) ?? [];
    if (leaks) return json(s.found[leaks] ?? {});
    if (run) {
      const is = s.course[run], answer = (typeof is === 'function' ? is(query.get('since') ?? '') : is) ?? { cards: [], course: { at: [], lines: {}, ways: [] } }, tag = `"${answer.mark}"`;
      if (answer.mark) res.setHeader('etag', tag);
      if (answer.mark && res.req.headers['if-none-match'] === tag) { res.writeHead(304); res.end(); return; }
      return json(answer);
    }
    const [, of, what] = path.match(/^\/api\/v1\/teams\/([^/]+)\/(raci|progress)$/) ?? [];
    if (of) return json((what === 'raci' ? called(s.raci[of]) : s.progress[of]) ?? { team: of, who: [{ name: 'person' }], rows: [], tickets: [], agents: [] });
    if (path === '/api/v1/crew') return json({ agents: s.sessions.map((x) => ({ name: x.name, team: x.team, roles: x.name === leadOf(x.team) ? ['Tech Lead'] : [], ...x.crew })), ...(s.boxes && { boxes: s.boxes }) });
    const [, step] = path.match(/^\/api\/v1\/steps(\/.*)?$/) ? [0, path.slice('/api/v1/steps'.length)] : [];
    if (step !== undefined) { // as internal/runtimehttp/steps.go answers
      if (method === 'POST') {
        s.stepSaid.push([step, body]);
        if (s.stepNo) return json({ error: s.stepNo }, 422);
        if (step === '/keys') { const key = { id: 'k-new', label: body.label }; s.steps.keys.push(key); return json(key); }
        const [, id, what] = step.match(/^\/runs\/([^/]+)\/(yes|stop)$/) ?? [];
        if (id) {
          s.stepRuns[id].run.state = { yes: 'waits', stop: 'stopped' }[what];
          const thing = s.of.inbox.list.find((i: any) => i.run === id);
          if (thing) Object.assign(thing, { ended: new Date().toISOString(), how: 'answered', said: what === 'yes' ? thing.choices[0] : 'Stopped', chose: what === 'yes' ? [thing.choices[0]] : [], did: what, acts: false });
        }
        return json({ ok: true });
      }
      if (!step) return json({ sums: Object.fromEntries(s.steps.steps.map((one: any) => [one.name, `sum-${one.name}`])), ...s.steps });
      if (step === '/file') return json({ text: 'echo from the file\n', commit: 'c'.repeat(40) });
      const [, id, log] = step.match(/^\/runs\/([^/]+)(\/log)?$/) ?? [];
      if (log) return s.roundLogs[id] ? json({ log: s.roundLogs[id] }) : json({ error: 'There is no log of this run.' }, 404);
      return s.stepRuns[id] ? json(s.stepRuns[id]) : json({ error: 'There is no such run.' }, 404);
    }
    if (path === '/api/v1/rounds') return json(s.rounds);
    if (path === '/api/v1/rounds/settings') { // as delivery.Set answers
      const bad = (body.hosts ?? []).find((h: string) => h.includes('/'));
      if (bad) return json({ error: `"${bad}" is no name of a host. Write it like registry.example.org, without a path` }, 400);
      const { hosts, at = '', ...sizes } = body;
      const its = (s.rounds.clusters ?? []).find((c: { id: string }) => c.id === at);
      if (at && !its) return json({ error: 'There is no such cluster (any more).' }, 400);
      if (at !== (s.rounds.settings.at ?? '')) s.rounds.where = its ? inCluster(its) : onComputer();
      s.rounds.settings = { ...body, ...(body.hosts_of && { hosts_of: Object.fromEntries(Object.entries(body.hosts_of as Record<string, string[]>).filter(([, its]) => its.length)) }) };
      if (s.rounds.where.cores) Object.assign(s.rounds.where, { memory_mib: sizes.memory_mib || 4096, disk_mib: sizes.disk_mib || 10240, at_once: sizes.at_once || 2, cores: sizes.cores || 4, tries: sizes.tries || 4, minutes: sizes.minutes || 10 });
      return json({ ...s.rounds, rounds: [] });
    }
    const [, once] = path.match(/^\/api\/v1\/rounds\/([^/]+)\/again$/) ?? [];
    if (once) { s.again.push(once); return json({ ok: true }); }
    const [, stays] = path.match(/^\/api\/v1\/rounds\/([^/]+)\/allow$/) ?? [];
    if (stays) { s.allowed.push(stays); return json({ ok: true }); }
    const [, knows, part = ''] = path.match(/^\/api\/v1\/teams\/([^/]+)\/memory(?:\/(search|open|related|ways|stores|read|scans))?$/) ?? [];
    if (knows) {
      const is = s.library[decodeURIComponent(knows)];
      await later(s.libraryTakes);
      if (is?.error) return json({ error: is.error }, 500);
      if (!is) return part ? json({ error: 'This project has no repository at a Git server, so there is nothing to look in.' }, 404) : json({ repo: '', sources: [], newest: [] });
      if (part === 'read') { is.reads?.(); return json(is.library); }
      if (part === 'scans') { is.fetches?.(); return json(is.library); }
      if (part === 'stores') return json({ stores: is.stores ?? [] });
      if (part === 'ways') { s.ways.push(Object.fromEntries(query)); return json(is.ways[[query.get('id'), query.get('to'), query.get('through') ?? ''].join('|')] ?? { thing: is.related[query.get('id')!]?.thing, ways: [] }); }
      const found = !part ? is.library : part === 'search' ? is.search[query.get('q')!] ?? { results: [], unknown: [query.get('q')] } : is[part][query.get('id')!];
      return found ? json(found) : json({ error: 'There is nothing at this place that you can read.' }, 404);
    }
    if (path === '/api/v1/sources' || path.startsWith('/api/v1/sources/')) return json(...sourcesSay(s.sources, method, path.slice('/api/v1/sources'.length), query, body));
    const [, round] = path.match(/^\/api\/v1\/rounds\/([^/]+)\/log$/) ?? [];
    if (round) return s.roundLogs[round] ? json({ log: s.roundLogs[round] }) : json({ error: 'There is no log of this round.' }, 404);
    const [, talk] = path.match(/^\/api\/v1\/teams\/([^/]+)\/messages$/) ?? [];
    if (talk && method === 'POST') {
      if (!s.messages.some((m) => m.id === body.id)) { s.sent.push(body); s.messages.push({ id: body.id, author: 'operator', body: body.body, created_at: new Date().toISOString(), delivered: [] }); }
      return json({ ...s.messages.find((m) => m.id === body.id), ...(s.refused.length ? { refused: s.refused } : {}) }, 201);
    }
    const fixed: Record<string, unknown> = {
      '/api/v1/sessions': { sessions: called(s.sessions.map((a) => ({ rest: restOf(a), ...a }))), ...(s.memoryLow ? { memory_is_low: s.memoryLow } : {}), ...(s.asksThere.length ? { sign_ins_there: s.asksThere } : {}), ...(s.itself ? { itself: seen() } : {}) },
      '/api/v1/teams': { teams: [...new Set(['default', ...s.sessions.map((x) => x.team).filter(Boolean)])].map((name) => ({ name, ...(s.paused[name as string] ? { paused: s.paused[name as string] } : {}) })), ...(s.rights ? { rights: s.rights, elsewhere: s.elsewhere } : {}) },
      '/api/v1/economy': called(s.economy),
      '/api/v1/phones': { phones: s.phones, hub: s.hub, trouble: '' },
      '/api/v1/skills': { skills: SKILLS },
      '/api/v1/roles': { roles: ROLES },
      '/api/v1/vault': s.vault,
      '/api/v1/claude-accounts': { accounts: s.claude, hand_over: s.handOver, owners: s.owners, yours: s.claude.map((a) => a.id).filter((id) => !s.owners[id]), left: s.left, rules: s.rules },
      '/api/v1/people': s.people ?? { how: 'alone', people: [] },
      [`/api/v1/teams/${talk}/messages`]: { channel: { name: talk, members: s.sessions.filter((x) => x.team === talk && talk !== 'default').map((x) => x.name) }, messages: s.messages },
      '/api/v1/git-providers': { providers: s.providers },
    };
    const lists = path.startsWith('/api/v1/discovery/') && (query.get('token-id') ?? decodeURIComponent(path.split('/')[4]));
    if (lists && (s.repos[lists] || lists === 'embedded')) {
      const who = s.providers.find((p) => p.id === lists), all = s.repos[lists] ?? [];
      return json({ identity: { login: who?.login ?? 'agenity' }, orgs: [...new Set(all.map((r) => r.split('/')[0]))].map((name) => ({ name, repos: all.filter((r) => r.startsWith(name + '/')).map((r) => ({ name: r.split('/')[1], full_name: r, visibility: 'private', default_branch: 'main', clone_url: `${who?.repo_url ?? 'http://git.here'}/${r}.git` })) })) });
    }
    if (lists) {
      return json({
        identity: { login: 'example', display_name: 'An Example' },
        orgs: [{ name: 'example', repos: [
          { name: 'one', full_name: 'example/one', visibility: 'public', default_branch: 'main', clone_url: 'https://git.example.org/one.git' },
          { name: 'two', full_name: 'example/two', visibility: 'private', default_branch: 'main', clone_url: 'https://git.example.org/two.git' },
        ] }],
      });
    }
    return json(fixed[path] ?? {});
  }

  async function file(path: string, res: ServerResponse) {
    let name = join(DIST, normalize(decodeURIComponent(path)));
    if (await stat(name).then((f) => f.isDirectory(), () => false)) name = join(name, 'index.html');
    if (held && name.includes(held.text)) await held.until;
    try {
      const content = await readFile(name);
      res.writeHead(200, { 'content-type': TYPES[extname(name)] || 'application/octet-stream', 'cache-control': 'no-store', 'content-security-policy': "frame-ancestors 'none'; frame-src about:" }); // as the daemon
      res.end(content);
    } catch { res.writeHead(404); res.end(); }
  }

  /** oauth2-proxy v7.15.6 in front (oauthproxy.go, UserInfo, SignOut, Proxy), whose sign-in service still knows the person: it signs in again without a question. */
  function atGate(req: IncomingMessage, res: ServerResponse, path: string) {
    const isIn = /gate=in/.test(req.headers.cookie ?? ''), says = (code: number, head: Record<string, string>, body = '') => { res.writeHead(code, head); res.end(body); return true; };
    if (path === '/oauth2/sign_out') return s.gateNo ? says(500, {}) : says(302, { location: '/', 'set-cookie': 'gate=; Path=/; Max-Age=0' });
    if (path === '/oauth2/userinfo') return isIn ? says(200, { 'content-type': 'application/json' }, JSON.stringify(s.gate)) : says(401, {}, 'Unauthorized\n');
    if (!isIn) return path.startsWith('/api') ? says(401, { 'content-type': 'application/json' }, '{}') : says(302, { location: req.url!, 'set-cookie': 'gate=in; Path=/; HttpOnly; SameSite=Lax' });
    res.setHeader('GAP-Auth', s.gate!.email || s.gate!.user);
    return false;
  }

  const server = createServer(async (req, res) => {
    const { pathname: path, searchParams } = new URL(req.url!, 'http://x');
    const token = req.headers.authorization?.replace('Bearer ', '') || searchParams.get('token');
    s.asked.push(req.url!);
    if (token) s.tokens.push(token);
    if (s.gate && atGate(req, res, path)) return;
    if (path === '/') { res.writeHead(302, { location: '/app/?token=word' }); return res.end(); } // as some installations do
    if (path === '/their-github') { // the page that makes an App, and the one that installs it
      const at = searchParams.get('at'), to = '/app/?' + (s.appAsked?.from === 'setup' ? 'setup=git' : 'settings=accounts') + '&git=';
      const page = (h: string, a: string, href: string) => { res.writeHead(200, { 'content-type': 'text/html' }); res.end(`<h1>${h}</h1><a href="${href}">${a}</a>`); };
      if (!at) return req.method === 'POST' ? page('Create GitHub App', 'Create', '/api/v1/git-apps/made?code=c&state=word') : page('Nothing was posted', 'Back', '/app/');
      const { account, ...app } = s.appNext;
      s.apps = [...s.apps.filter((a) => a.id !== app.id), app];
      s.providers = [...s.providers.filter((p) => p.id !== app.id), account];
      res.writeHead(303, { location: to + 'app' });
      return res.end();
    }
    if (path === '/api/v1/git-apps/made') {
      res.writeHead(303, { location: s.appSilent ? `/app/?${s.appAsked.from === 'setup' ? 'setup=git' : 'settings=accounts'}&git=silent` : '/their-github?at=install' });
      return res.end();
    }
    if (path === '/their-git-server') { // it asks the person, and sends them to Agenity, which sends them on
      const at = s.gitServers.find((g) => g.id === searchParams.get('server')), says = searchParams.get('says'), to = '/app/?' + searchParams.get('to');
      if (!says) { res.writeHead(200, { 'content-type': 'text/html' }); return res.end(`<h1>Authorize Agenity?</h1><a href="${req.url}&says=yes">Authorize</a> <a href="${req.url}&says=no">Cancel</a>`.replaceAll('&', '&amp;')); }
      if (says === 'yes' && s.signInAs) s.providers = [...s.providers.filter((p) => p.repo_url !== at.address || p.login !== s.signInAs), { id: `gitea-${s.signInAs}`, kind: at.kind, repo_url: at.address, login: s.signInAs, display_name: `${s.signInAs} at ${new URL(at.address).host}`, sign_in: true, registered_at: '2026-01-02T00:00:00Z' }];
      res.writeHead(303, { location: `${to}&git=${says === 'no' ? 'refused' : s.signInAs ? 'connected' : 'failed'}` });
      return res.end();
    }
    if (!path.startsWith('/api') && path !== '/healthz') return file(path, res);
    s.calls.push(req.method + ' ' + path);
    s.referers.push(req.headers.referer || '');
    if (s.instead && s.instead(res) !== false) return;
    const anybody = ['/healthz', '/api/v1/sign-in', '/api/v1/sign-in/begin', '/api/v1/sign-in/session'].includes(path); // as the daemon has it: nobody is in yet
    if (s.auth === 'local' && !anybody && token !== s.token) {
      res.writeHead(401, { 'content-type': 'application/json' });
      return res.end(JSON.stringify({ error: (token ? 'invalid' : 'missing') + ' Bearer token' }));
    }
    let raw = '';
    for await (const part of req) raw += part;
    if (req.headers['content-type']?.startsWith('multipart/')) { s.brought.push(raw); raw = ''; }
    const body = raw ? JSON.parse(raw) : {};
    for (const says of PARTS) {
      const said = says(s, { method: req.method!, path: path.replace(/^\/api(-v08)?\/v1/, ''), query: searchParams, body, req, res });
      if (said === true) return;
      if (said) { res.writeHead(said[1] ?? 200, { 'content-type': 'application/json' }); return res.end(JSON.stringify(said[0])); }
    }
    return api(path.replace('/api-v08/', '/api/'), req.method!, body, res, searchParams);
  });
  await new Promise<void>((ready) => server.listen(0, '127.0.0.1', ready));
  s.url = 'http://127.0.0.1:' + (server.address() as { port: number }).port;
  return s;
}
