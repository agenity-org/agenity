// What the screens say.
const agents = (n: number) => `${n} ${n === 1 ? 'agent' : 'agents'}`;

/** The way to Agenity. */
export const line = { looks: 'Looking for your Agenity …' };

export const tabs = { home: 'Home', state: 'State', talk: 'Talk', board: 'Board', library: 'Library' };

/** The five places, where the page does not say it already (web/src/words). */
export const places = {
  menu: 'More', which: 'Project', all: 'All projects',
  old: 'Your Agenity is older than this app. It shows what it has. The rest comes when it is updated.',
  oldLibrary: 'This Agenity cannot show a phone what the project knows. That comes with one of its next versions.',
  comes: 'What is new comes in a moment.',
  noProject: 'No project yet', noProjectWhy: 'Tell Agenity what you want to get done. It makes the project and finds who does it.', talk: 'Talk to Agenity',
  waitsForYou: 'Waits for you', onlyComputer: (n: number) => `${n === 1 ? 'One file belongs' : `${n} files belong`} to it. Open Agenity on your computer to look at ${n === 1 ? 'it' : 'them'}.`,
  opens: 'Open it at the Git server', way: 'Its way', noTicket: 'This ticket is not on the board any more.',
  provenWhen: 'Proven when:', about: 'What it is about', looked: 'Who has looked', works: 'It works', worksNot: 'It does not work yet', you: 'You', said: 'What was said', words: 'its words',
  picture: 'there is a picture of it, which Agenity shows on a computer', noWords: (why: string) => `Its words are not here now. ${why}`,
  libraryNow: 'The library shows what is known now.',
};
export const library = {
  what: 'what your project knows', answer: 'what speaks of it', ask: 'Ask what the project knows',
  notYet: 'Not here yet', trouble: 'The library cannot be shown now',
  noRepo: 'Nothing to look in yet', noRepoWhy: 'This project has no repository at a Git server. What it knows is read from there.',
  nothing: 'Nothing speaks of this', nothingWhy: 'No text, no ticket and no commit of this project has these words.', near: 'Close to it',
  unknown: (all: string[]) => `No text of this project has ${all.map((x) => `“${x}”`).join(', ')}.`,
  newest: 'Decisions that hold', sources: 'Where it comes from',
  source: (is: string) => ({ repository: 'The repository', tickets: 'The tickets' } as Record<string, string>)[is] ?? is,
  count: (all: Record<string, number>) => Object.entries(all).filter(([, n]) => n).map(([kind, n]) => `${n} ${kind}${n === 1 ? '' : 's'}`).join(', '),
  read: (when: string) => `Read ${when}`, unread: 'Not read yet', old: 'An old version', replaced: (by: string) => `Replaced by “${by}”`,
};
export const menu = { title: 'More', chats: 'Chats', chatsWhy: 'With each agent, one by one', team: 'Team', teamWhy: 'Who does what, on which model, and what it has cost', settings: 'Settings', settingsWhy: 'Your Agenity, voice, lock' };

export const head = { back: 'Back', lead: 'Tech Lead', talk: 'Talk with Agenity live' };

export const chats = {
  title: 'Chats', others: (fresh: number) => (fresh ? `${fresh} new` : 'Chats'),
  what: 'your chats',
  trouble: 'Your chats could not be shown',
  none: 'Nobody to talk with yet',
  noneWhy: 'Open Agenity on your computer and tell it what you want to get done.',
  works: 'Working on it …',
  you: (text: string) => `You: ${text}`,
  firstItself: 'Ask me how far your projects are',
  first: 'Say what you need',
  /** What a reader of the screen says for one chat. */
  row: (title: string, team: string, fresh: number, last: string) => `${title}${team ? `, ${team}` : ''}. ${fresh ? `${fresh} new. ` : ''}${last}`,
};

export const chat = {
  what: 'what you wrote each other',
  above: 'Above all your projects',
  works: 'Working on it', writes: 'Agenity writes',
  hello: 'What shall we do?',
  helloWhy: 'I know how far your projects are. What is for a lead, I pass on, and I tell you the answer.',
  ideas: ['How far are my projects?', 'Start a new project: ', 'I want to speak with a lead myself'],
  begin: (who: string) => `Say what you need. ${who} answers here.`,
  yourLead: 'Your Tech Lead',
  newest: 'Newest',
  starts: 'Agenity is starting. You can write already.',
  off: (why = '') => `Agenity cannot answer now: ${why}`,
  stopped: (who: string) => `${who} is stopped and gets no messages. Start it on the page.`,
  messageLead: 'Message your Tech Lead', message: (who: string) => `Message ${who}`, to: (who: string) => `Message to ${who}`,
  speakLead: 'Speak with your lead', speak: (who: string) => `Speak with ${who}`,
  yes: 'Yes', no: 'No', saysYes: 'Yes.', saysNo: 'No.',
  you: 'You', said: (who: string, text: string) => `${who}: ${text}`, copy: 'Hold to copy',
  unsent: (why: string) => `Not sent. ${why}`, again: 'Send it again',
  missed: 'It did not get this message.', later: 'It gets this message as soon as it runs again.',
};

export const projects = {
  what: 'your projects',
  none: 'No project yet',
  noneWhy: 'Tell Agenity in the chat what you want to get done, and it starts one.',
  agents,
  done: (done: number, all: number, unit: string) => `${done} of ${all} ${unit} done`,
  working: (n: number) => `${n} in progress`,
  unread: 'Its tickets cannot be read now.',
  noTickets: 'No tickets yet',
  fresh: (n: number) => `${n} new ${n === 1 ? 'message' : 'messages'}`,
};

export const project = {
  write: 'Write to the Tech Lead',
  how: 'How far it is',
  pace: (pace: string, unit: string, each: string) => `About ${pace} ${unit} in ${each}.`,
  one: (each: string) => `one ${each}`,
  ends: (day: string) => `At this pace it is done around ${day}.`,
  early: 'It is too early to say when it is done.',
  all: 'Everything that is planned is done.',
  noTickets: 'There are no tickets yet. The Tech Lead writes them once the goal is clear.',
  left: (left: number, unit: string, all: number) => `${left} ${unit} are left of ${all}`, today: 'today',
  tickets: 'Tickets', more: (n: number) => `All ${n}`,
  team: 'Team', room: 'Team room', roomWhy: 'What they write each other', atWork: 'at work', stopped: 'stopped', waits: 'waits',
  parts: 'Who does what',
  cost: 'Cost', paid: 'Paid so far', worth: 'Worth on subscriptions', worthWhy: 'Your subscriptions cover this work. The worth is what it would have cost by use.',
};

export const room = {
  what: 'what they wrote', none: 'Nothing here yet', noneWhy: 'What the agents of this project write each other stands here.',
  you: 'You', to: (names: string[]) => `to ${names.join(', ')}`, toYou: 'you',
};

export const settings = {
  yours: 'Your Agenity',
  states: { up: 'Connected', calling: 'Looking for it …', away: 'Not reachable', out: 'Removed there' },
  version: (v: string) => `Version ${v}`,
  thisPhone: 'This phone is',
  leave: 'Disconnect this phone',
  line: 'The line goes from this phone to your Agenity, and nobody between can read it. You can remove this phone at any time on the page, in the settings.',
  sure: 'Disconnect this phone?', sureWhy: 'What it knows of your chats is deleted here. At your Agenity nothing changes. You need a new code to come back.', keep: 'Keep it', disconnect: 'Disconnect',
  messages: 'Messages', tell: 'Tell me while the app is closed',
  tellLocked: 'The app is locked, so a notification says who has written and not what.',
  tellWhy: 'A question for you, and an answer that you wait for. You can answer right in the notification. The phone gets it from your Agenity itself, and no push service hears of it.',
  tellSeldom: 'You can answer right in the notification. It comes at once while you speak with Agenity, and for half a minute after you have left the app. Later an iPhone lets a closed app look only now and then, so a question can come minutes or hours after it was asked.',
  voice: 'Voice', listens: 'Turns your words into text', speaks: 'Reads the answers aloud', language: 'Language', asPhone: 'As this phone', usual: 'Its usual one',
  speed: 'Speed', speeds: [{ id: 0.85, label: 'Slow' }, { id: 1, label: 'Usual' }, { id: 1.2, label: 'Fast' }],
  lock: 'Lock', lockFace: 'Open with Face ID or the code', lockFinger: 'Open with the finger or the code', lockLabel: 'Lock the app', lockWhy: 'After one minute away the app asks who you are.',
  about: 'About', app: 'This app', source: 'Source code',
  better: 'better quality', oneVoice: 'It has only one voice.', sample: 'Hello, this is how I sound.',
};

export const pick = { find: 'Find', nothing: 'Nothing has this name.' };

export const lock = { ask: 'Open Agenity', locked: 'Agenity is locked', open: 'Open' };

export const offer = {
  title: 'Shall I tell you when there is a question for you?', why: 'Also while the app is closed. You can answer right in the notification.',
  seldom: 'You can answer right in the notification. While the app is closed an iPhone lets it look only now and then, so a question can come later.', yes: 'Yes, tell me', no: 'Not now',
};

export const phone = {
  title: 'Your agents, wherever you are',
  why: 'Connect this phone with your Agenity once. After that you write and speak with your agents from here.',
  steps: ['Open Agenity on your computer.', 'Go to Settings, then Phones, and choose “Connect a phone”.', 'Scan the code that you see there.'],
  scan: 'Scan the code', paste: 'Paste the link', cancel: 'Cancel', close: 'Close', closeCamera: 'Close the camera',
  goes: 'Connecting with your Agenity …', again: 'Trying it again …',
  point: 'Point it at the code on your computer',
  noCamera: 'The app may not use the camera. Allow it in the settings of the phone, or paste the link.',
  noPaste: 'The phone did not let the app read what you copied. Tap “Paste the link” again and allow it, or scan the code.',
  noLink: 'No link is copied. Copy the one below the code first.',
};
