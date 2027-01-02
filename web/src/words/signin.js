// A service with which people sign in here (docs/adr/0084). None is named: what one is called comes from its file, or from whoever has connected it.
const names = (all) => new Intl.ListFormat('en').format(all);
const long = (n, what) => `${n} ${what}${n === 1 ? '' : 's'}`, days = (hours) => (hours % 24 ? long(hours, 'hour') : long(hours / 24, 'day'));

export default {
  // The way in
  with: (name) => `Sign in with ${name}`,
  orToken: 'With the token of this Agenity',
  /** How it was at the service, by the word of the daemon. */
  back: {
    again: 'This sign-in began in another browser, or too long ago. Begin it here again.',
    refused: 'The sign-in did not go through. Try it again.',
    unknown: 'You have signed in there, and nobody has added you here yet. Ask whoever this Agenity belongs to, and name the address with which you sign in.',
    out: 'You are not in this Agenity any more, or you are blocked for now. Ask whoever it belongs to.',
    other: 'You sign in here with another account of this service already. Sign out there, and try it again with that one.',
    away: 'The sign-in service does not answer. Try it again in a moment.',
    failed: 'This did not work. The log of Agenity says why.',
  },
  tried: 'Back from the sign-in service',
  triedWhy: 'What came of it stands in the tab in which you began. Go on there.',
  close: 'Close this tab',

  // Your own way in
  mine: 'How you sign in',
  isMine: (name) => `You sign in with ${name}, on each of your devices. Your name and your address come from there.`,
  joinsWhy: (name) => `Your projects and everything that is yours here stay yours. From then on you come in with ${name}.`,

  // The connector
  the: 'the sign-in',
  inUse: 'people sign in with it',
  set: 'Set by your installation',
  gate: (host) => `Your installation has set how people sign in here: ${host}. It cannot be changed on this page.`,
  onlyFirst: 'Only the person whose Agenity this is can say how people sign in.',
  isUsed: (name) => `People sign in here with ${name}.`,
  where: 'Address',
  registerAt: (host) => `Register Agenity at ${host}`,

  register: 'The service sends people back to',
  registerWhy: 'Enter this address there when you register Agenity. It gives you what stands below.',
  copy: 'Copy', copied: 'Copied',
  secretStays: 'Leave it empty to go on with the one from before.',
  try: 'Try it',
  tryAgain: 'Try it again',
  tryWhy: 'A second tab opens, and you sign in there once. Nothing changes here before you say so.',
  waits: 'Sign in in the other tab. What comes of it stands here then.',
  goes: 'Open the sign-in',
  failed: (why) => `It did not work: ${why}`,

  came: 'This came with your sign-in',
  name: 'Name', mail: 'E-mail', groups: 'Groups',
  nameless: 'It says none',
  checked: 'the service has checked it',
  unchecked: 'the service does not say that it has checked it, so nothing that waits for this address is given to them',
  noGroups: 'It names none',
  renewal: 'Each sign-in',
  /** minutes until the service is asked again, and hours for which a phone goes on without the page. Both are limits. */
  renews: (minutes, hours) => `Goes on by itself. Whoever is taken out there is out here within ${long(minutes, 'minute')}. Somebody who uses only a phone is out within ${days(hours)}.`,
  until: (when, hours) => `Ends with the service’s own, yours at ${when}. This service does not let it go on by itself. A phone goes on for ${days(hours)} after the last sign-in.`,
  ends: (hours) => `Ends with the service’s own. This service does not let it go on by itself. A phone goes on for ${days(hours)} after the last sign-in.`,

  who: 'Who may come in',
  anybody: 'Everybody there', known: 'Only whom I add',
  whoWhy: { true: 'Whoever can sign in there comes in. They begin nothing and see nothing of a project until they have a role. You give one under Users, to one of them or to a whole group of theirs.', false: 'Somebody comes in when you have made them a user before, with the address that the service has checked.' },
  worldWhy: 'Anybody in the world can have an account there, so anybody in the world comes in. They begin nothing and see nothing of a project until they have a role. You give one under Users, to one of them or to a whole group of theirs.',
  /** Comes after one of the two above, where agents have no place of their own. */
  beside: 'Agents run on this computer, so give one only to whom you trust with all that is on it.',
  whoFirst: 'Choose first who may come in.',
  comes: 'How users come here',
  atFirst: 'Each one appears when they first sign in.',
  // The service sends its users by itself
  sends: {
    title: 'Users come over by themselves',
    not: 'Not yet. Each one appears when they first sign in.',
    waits: (since) => `There is a key since ${since}. The service has sent nobody yet, so each one still appears when they first sign in.`,
    brings: (since, heard) => `There is a key since ${since}, and the service called last ${heard}. Of those who are new, only whom it sends comes in.`,
    goesOn: 'The service goes on sending them.',
    make: 'Make the key',
    address: 'Address to enter there', key: 'Key to enter there',
    once: 'It can be read only now. Keep it like a password: whoever has it says who is in your groups, and who somebody is that has a role here and has not come yet. As soon as the service has sent somebody, only whom it sends comes in of those who are new.',
    entered: 'I have entered it',
    again: 'New key',
    another: 'Make a new key?',
    anotherWhy: (name) => `The one from before ends at once. ${name} sends nobody any more until you have entered the new one there. Whoever is here stays.`,
    end: 'End it',
    ends: (name) => `Let ${name} send no users any more?`,
    /** open: whether everybody there comes in now. When only those did whom the service sends, nobody new does afterwards. */
    endsWhy: (open) => `Its key ends at once. Whoever is here stays. ${open ? 'Each new one appears when they first sign in.' : 'Of those who are new only whom you add comes in, until you open it for everybody there.'}`,
    ended: (name) => `${name} sends no users any more.`,
  },
  way: 'Your way back',
  wayWhy: (file) => `The token on the machine always lets you in, whatever this service does.${file ? ` It is in ${file}` : ''}`,

  use: 'Use it',
  instead: (name) => `People sign in with ${name} now. That ends when you use this one.`,
  outNow: (all) => `Out at once, because they have no other way in: ${names(all)}.`,
  outNone: 'Nobody loses their way in.',
  uses: (name) => `Use ${name}?`,
  usesYes: 'Use it',
  used: (name) => `People sign in with ${name} from now on.`,
  change: 'Change',
  takeAway: 'Take it away',
  takes: (name) => `Take ${name} away?`,
  takenAway: (name) => `Nobody signs in with ${name} any more.`,
  saved: 'Saved.',
};
