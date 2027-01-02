// What the page says about what Agenity knows of the person themselves (docs/adr/0042).
const things = (n, number) => `${number} ${n === 1 ? 'thing' : 'things'}`;

export default {
  whose: 'What the library shows',
  ofProject: 'This project',
  mine: 'Mine',

  title: 'What you have said',
  how: 'Every agent that works for you gets the newest of this before it begins, and can look for the rest, also after a change of its program or its model. Nobody else sees it here.',
  shared: (projects, n) => `Not in ${projects}: others take part ${n === 1 ? 'in this project' : 'in these projects'}, so no agent there gets any of this. What is to hold there for everybody belongs into the rules of the project.`,
  about: 'What do agents get of this?',
  one: 'You have said',
  looking: 'what is yours',
  failed: 'What is yours cannot be shown now',
  none: 'Nothing is noted yet',
  noneWhy: 'Tell an agent how you want things, for example “Please write prices without cents”. It notes your sentence, and that stands under your message, where you can take it back.',
  everywhere: 'In all your projects',
  only: (project) => `Only in ${project}`,
  kept: 'Kept for you',

  ask: 'Look for something of yours',
  placeholder: 'What did I say about prices?',
  found: 'Found',
  nothing: 'You have said nothing about this',
  nothingWhy: 'Nothing that is yours here speaks of it.',
  near: 'Show what comes near',

  saidTo: (who, when) => (who ? `Said to ${who}, ${when}` : `Written here, ${when}`),
  changed: 'Changed by you',
  shownBy: (who, when) => `Shown by ${who || 'an agent'}, ${when}`,

  add: 'Write something down',
  addTitle: 'What should every agent know?',
  sentence: 'In one sentence',
  example: 'Write prices without cents.',
  holds: 'It holds',
  save: 'Save',
  saving: 'Saving …',
  cancel: 'Cancel',
  change: 'Change the words',
  saved: 'Saved. Agents get it with their next step.',
  notSaved: 'This was not saved',

  forget: 'Forget it',
  forgetSure: 'Forget this for good?',
  forgetHow: 'It is gone here at once, and no agent gets it again. Nobody can bring it back.',
  forgetYes: 'Forget it for good',
  forgetting: 'Forgetting it …',
  keepIt: 'Keep it',
  notForgotten: 'This was not forgotten',
  forgotten: 'Forgotten',
  gone: (n, files, number) => `${things(n, number(n))}${files ? ` with ${number(files)} ${files === 1 ? 'file' : 'files'}` : ''} ${n === 1 && !files ? 'is' : 'are'} gone here: the text, what finds it, and what agents get to read.`,
  stays: 'What Agenity could not reach',
  stay: {
    conversation: 'The message in which it was said. It stays in your conversation as long as the conversation does.',
    maker: 'What agents have read already: it can stand in the logs of their programs and with the makers of their models.',
    copies: 'Copies that somebody made of the folder of Agenity before. Whoever has one and the key can read it there.',
    sealed: 'Copies that somebody made of the folder of Agenity before. Nobody can open them any more, because the key is gone.',
  },
  good: 'Good',
  notThere: 'This is not here any more',
  notThereWhy: 'It was forgotten, here or on another device.',

  off: 'Off the record',
  offHow: 'While this is on, no agent notes what you say.',
  isOff: 'You speak off the record: no agent notes what you say, until you press it again. What was noted before still holds.',

  offHere: 'You speak off the record: no agent notes what you say.',
  offEnds: 'Let agents note again',

  lost: (at) => `What you had noted and kept for yourself before ${at} cannot be opened any more. Its key lay in the container of Agenity, and that is new after each update. From now on the key stays. What you kept for a project is all there.`,

  where: 'Where this lies',
  lies: {
    '': 'It will lie on the computer where Agenity runs, encrypted under a key of your own.',
    mounted: 'It lies encrypted on the computer where Agenity runs. The key comes from the place where this installation keeps its secrets.',
    keyring: 'It lies encrypted on the computer where Agenity runs. The key lies in the keyring of its user.',
    folder: 'It lies encrypted on the computer where Agenity runs. The key lies in another folder of the same computer: who has a copy of the whole disk has both.',
    beside: 'It is not protected yet: the key lies in the same folder. Who has a copy of that folder can read all of this. Whoever runs this Agenity can give the key a place of its own.',
  },
  /** The same in one line. others: more people use this Agenity. */
  inShort: (place, others) => (place === 'beside' ? 'Not protected yet: the key lies in the same folder.' : `Encrypted on the computer where Agenity runs. ${others ? 'Who rules it, or opens the terminal of an agent, can read it all the same.' : 'Who rules it can read it all the same.'}`),
  /** The key lies in the safe of a connector. */
  liesIn: (name) => `It lies encrypted on the computer where Agenity runs. The key lies in ${name || 'a safe that is not connected any more'}.`,
  limits: 'Agenity opens it to use it. So whoever rules that computer can read it while Agenity runs, and what an agent reads goes to the maker of its model.',
  others: 'Others use this Agenity too. This page is yours alone, but each of them can open the terminal of an agent, and it shows what the agent reads.',
  along: 'Take it along',
  all: 'Forget all about me',
  allSure: 'Forget all of this for good?',
  allHow: (n, number) => `All ${things(n, number(n))} on this page go at once, also what you kept. Take it along first if you want to have it somewhere.`,
  allYes: 'Forget all of it',

  // Under a message of the person in a conversation.
  noted: (project) => (project ? `Noted for ${project}` : 'Noted for all your projects'),
  notNoted: 'Not noted: this looks like a password or a key. Those belong in the settings of an agent, under “Keys of this installation”.',
  takeBack: 'Take it back',
  widen: 'For all my projects',
  tookBack: 'It is forgotten here. Your message stays.',
};
