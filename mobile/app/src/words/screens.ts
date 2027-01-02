// What the screens say.
import frame from '../../../../web/src/words/frame.js';


/** The way to Agenity. */
export const line = { looks: 'Looking for your Agenity …' };

export const tabs = { home: frame.home, inbox: frame.inbox, agents: frame.agents, board: frame.board, library: frame.library };

/** The five places, where the page does not say it already (web/src/words). */
export const places = {
  old: 'Your Agenity is older than this app. It shows what it has. The rest comes when it is updated.',
  oldMine: 'This Agenity cannot show a phone what you have said and kept. That comes when it is updated.',
  mineOnPage: 'To take all of it along in a file, or to forget all of it at once, open Agenity on your computer.',
  oldLibrary: 'This Agenity cannot show a phone what the project knows. That comes with one of its next versions.',
  comes: 'What is new comes in a moment.',
  noProject: 'No project yet', noProjectWhy: 'Tell Agenity what you want to get done. It makes the project and finds who does it.', talk: 'Talk to Agenity',
  waitsForYou: 'Waits for you', onlyComputer: (n: number) => `${n === 1 ? 'One file belongs' : `${n} files belong`} to it. Open Agenity on your computer to look at ${n === 1 ? 'it' : 'them'}.`,
  opens: 'Open it at the Git server', noTicket: 'This ticket is not on the board any more.',
  libraryNow: 'The library shows what is known now.', teamNow: 'Agents shows who is there now.', inboxNow: 'The Inbox shows what waits now.',
  needsYou: 'an agent needs you', atComputer: 'You do that in Agenity on your computer.',
};
export const library = { notYet: 'Not here yet', oldFiles: 'This Agenity cannot list the files for a phone. You can ask for what stands in them.', pageThere: 'You look at it as a page in Agenity on your computer.', tooLarge: 'It is too large to be shown here. You find it in Agenity on your computer.', noLook: 'This kind of file cannot be shown here. You load it in Agenity on your computer.' }; // the rest is the page's (web/src/words/library.js, artifacts.js)
export const more = { phone: 'This phone', onComputer: 'You find these in Agenity on your computer: this phone knows no address at which its browser could open them.', inBrowser: 'They open in the browser of this phone.' };
export const agents = { project: (name: string) => `${name}: who does what`, partsWhy: 'The goal, the roles and the cost', starts: 'Starting', rawThere: 'You read it, and load it as a file, in Agenity on your computer.', itselfOn: 'You change that in Agenity on your computer.' };
export const inbox = { weekLess: '7 days before', dayLess: 'The day before', dayMore: 'The day after', weekMore: '7 days later', fileThere: 'You give files in Agenity on your computer. You can also answer in words.' };

export const head = { back: 'Back', lead: 'Tech Lead', talk: 'Talk with Agenity live' };

export const chats = {
  what: 'your agents',
  trouble: 'Your agents could not be shown',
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
  agents: (n: number) => `${n} ${n === 1 ? 'agent' : 'agents'}`,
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
  line: 'The line goes from this phone to your Agenity, and nobody between can read it. You can remove this phone at any time on the page, behind your picture, under My devices.',
  sure: 'Disconnect this phone?', sureWhy: 'What it knows of your chats is deleted here. At your Agenity nothing changes. You need a new code to come back.', keep: 'Keep it', disconnect: 'Disconnect',
  tell: 'Tell me while the app is closed', kinds: 'What this phone tells you', kindsThere: 'For Home and the bell of the page you say it in Agenity on your computer.',
  tellLocked: 'The app is locked, so a notification says who has written and not what.',
  tellWhy: 'A question for you, and an answer that you wait for. You can answer right in the notification. The phone gets it from your Agenity itself, and no push service hears of it.',
  tellSeldom: 'You can answer right in the notification. It comes at once while you speak with Agenity, and for half a minute after you have left the app. Later an iPhone lets a closed app look only now and then, so a question can come minutes or hours after it was asked.',
  voice: 'Voice', listens: 'Turns your words into text', speaks: 'Reads the answers aloud', language: 'Language', asPhone: 'As this phone', usual: 'Its usual one',
  letters: 'How large the letters are you choose in the settings of your phone, for all its apps.',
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
  steps: ['Open Agenity on your computer.', 'Press your picture at the top right, then My devices, and choose “Connect a phone”.', 'Scan the code that you see there.'],
  scan: 'Scan the code', paste: 'Paste the link', cancel: 'Cancel', close: 'Close', closeCamera: 'Close the camera',
  goes: 'Connecting with your Agenity …', again: 'Trying it again …',
  point: 'Point it at the code on your computer',
  noCamera: 'The app may not use the camera. Allow it in the settings of the phone, or paste the link.',
  noPaste: 'The phone did not let the app read what you copied. Tap “Paste the link” again and allow it, or scan the code.',
  noLink: 'No link is copied. Copy the one below the code first.',
};
