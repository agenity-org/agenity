// Users, their groups and their roles (docs/adr/0076). What a role of an agent is stands in rules.js.

const one = (n, is, are) => (n === 1 ? is : are);
/** What each right is called, and in a few words what comes with it. The IDs are the daemon's. */
const rights = {
  'project.see': ['See the project', 'Tickets, how it stands, who is in it'],
  'history.read': ['Read the agents', 'What they say and do'],
  'project.comment': ['Comment', 'Gives no work'],
  'work.order': ['Order work', 'On their own subscriptions'],
  'project.change': ['Change the project', 'Its name, its end, with whom it is shared'],
  'people.change': ['Say who is in it', 'Let users in and take them out'],
  'machine.use': ['Use this computer', 'Name a folder or file of it: agents and pages then read it'],
  'installation.change': ['Change the settings', 'What counts for all projects'],
  'project.open': ['Look into any project', 'For a while, and its owners read it'],
  'users.change': ['Change users', 'Also groups, roles, and what is given for all projects'],
};
export default {
  title: 'Users',
  tabs: { users: 'Users', groups: 'Groups', roles: 'Roles' },
  the: 'the users', failed: 'The users cannot be read now',
  now: 'This is how it is now. Who had which role then stands in the records.',
  alone: 'Nobody signs in here',
  aloneWhy: 'Agenity asks nobody who they are: whoever opens this page is you. As soon as people sign in as themselves, they stand here with their groups and roles.',
  log: 'Who changed what, and when',
  right: (id) => rights[id]?.[0] ?? id,
  rightWhy: (id) => rights[id]?.[1] ?? '',
  /** The roles that Agenity brings. */
  role: (role) => ({ owns: 'Owner', orders: 'Builder', looks: 'Viewer' })[role?.id] ?? role?.name ?? '',

  // The list
  you: (name) => `${name} (you)`,
  more: (n) => `+${n}`,
  noRole: 'nothing given yet',
  elsewhere: (n) => `in ${n} ${one(n, 'project', 'projects')} that you do not see`,
  waits: 'has not signed in yet',
  blocked: (until) => (until ? `blocked until ${until}` : 'blocked'),
  lastHere: (when) => `last here ${when}`,
  filter: { role: 'Role', everyRole: 'Every role', state: 'State', everyState: 'Every state', find: 'Word in it' },
  states: { here: 'Signs in here', waits: 'Has not signed in yet', blocked: 'Blocked', none: 'Nothing given yet' },
  nobody: 'Nobody fits the filter',
  nobodyWhy: 'Take something out of the filter at the top.',
  gone: 'Not here any more',
  back: 'Let back in', backOf: (name) => `Let ${name} back in`,
  oldLinks: 'Links that nobody has used yet',
  everybody: 'All users of this Agenity',

  // What is given
  given: 'What is given',
  nothing: 'Nothing is given yet.',
  another: 'Another right', first: 'Give a role',
  give: 'Give',
  whichRole: 'Role', where: 'Where', untilWhen: 'Until when',
  all: 'All projects',
  noEnd: 'No end', until: (day) => `Until ${day}`,
  ends: { 1: 'For a day', 7: 'For a week', 30: 'For a month' }, otherDay: 'Another day', lastDay: 'The last day',
  take: (what) => `Take it away: ${what}`,
  /** "Builder in shop", "Viewer in all projects until 31 Jan". */
  is: (role, project, until) => `${role} in ${project || 'all projects'}${until ? ` until ${until}` : ''}`,
  by: (what, group) => `${what}, by the group`, // and its name, as a link
  notFor: (name) => `${name} gave it, so it does not count for them.`, notForYou: 'You gave it, so it does not count for you.',
  ownSelf: 'Nobody gives themselves more. What you have you can give away.',
  first1: 'This Agenity belongs to them: nobody takes anything from them.',
  first1You: 'This Agenity belongs to you: nobody takes anything from you.',
  hidden: (n) => `And something in ${n} ${one(n, 'project', 'projects')} that you do not see.`,

  // What comes out of it
  comes: 'What comes out of it',
  nowhere: 'nowhere', no: 'no', yes: 'yes', everywhere: 'all projects',
  andMore: (n) => `+${n}`,
  others: (n) => `${n} more that you do not see`,

  // One user
  name: 'Name', mail: 'E-mail', save: 'Save',
  inGroups: 'Groups',
  groupOfSignIn: 'your sign-in says it',
  devices: 'Signed in on',
  device: 'A browser', phone: 'Phone',
  since: (when) => `since ${when}`,
  never: 'Signed in nowhere now.',
  prepared: 'They have not come in yet. All of this holds as soon as they use their link.',
  preparedMail: 'All of this holds as soon as somebody signs in with this address.',
  preparedThere: (service) => `They have not come in yet. All of this holds as soon as they sign in with ${service}.`,
  isBlocked: (until) => `${until ? `Blocked until ${until}` : 'Blocked'}. What is given stays and does not count until then.`,
  newLink: 'New link', unblock: 'Let back in',
  linkOver: 'The link from before no longer works. Send a new one.',
  waitingLink: (until) => `A link for them waits until ${until}.`,
  from: { link: 'They come in by a link that somebody here has made.', company: 'The name and the address come from your sign-in. Whoever is taken out there cannot sign in here any more.' },

  fromService: (service) => `Name and address come from ${service}, and are changed there. Whoever is taken out there is out here too.`,

  // A new one
  newUser: 'New user',
  newMailWhy: 'The one they sign in with. All of this waits for it.',
  mailWhy: 'Only so that the others know it. Nothing is sent there.',
  makesLink: 'Make the link', prepares: 'Prepare it',

  // Block and remove
  block: 'Block', remove: 'Remove',
  blocks: (name) => `Block ${name}?`, removes: (name) => `Remove ${name}?`,
  blockWhy: 'What they have open here ends at once, and their agents wait. What is given to them stays for when they come back.',
  removeWhy: 'They are signed out at once, and all that is given to them ends. What they wrote and what was done stays.',
  waitsWhy: 'All that waits for them is taken back.',
  how: 'How long?', open: 'Until somebody lets them back in',
  heirs: 'They alone own this. Who owns it from now on?',
  heirOf: (project) => `Who owns ${project} from now on?`,
  choose: 'Choose',
  nobodyElse: 'Nobody else is here who could own it. Make a new user first.',
  keep: 'Cancel',

  // Groups
  newGroup: 'New group',
  noGroups: 'No groups yet',
  noGroupsWhy: 'What is given to a group, all of its members have. Whoever leaves it loses only that.',
  here: 'kept here', signIn: 'named by your sign-in', signInAway: 'of another sign-in',
  members: 'Members', many: (n) => `${n} ${one(n, 'member', 'members')}`,
  noMembers: 'Nobody is in it yet.',
  add: 'Add somebody', out: (name) => `Take ${name} out of the group`,
  signInWhy: 'Your sign-in says who is in this group, each time they sign in. Here you say which role it has.',
  signInAwayWhy: 'A sign-in that is not connected now has named this group. Nobody is in it, also when another sign-in has one with the same name. Take its role away, and the group goes too.',
  removesGroup: (name) => `Remove the group ${name}?`,
  removeGroupWhy: 'Its members lose only what the group gave them.',
  make: 'Make it',

  // Roles
  newRole: 'New role',
  rights: 'Right', inProject: 'In a project', inAll: 'In all of Agenity',
  inAllWhy: 'Counts only where the role is given for all projects.',
  cell: (role, right) => `${role}: ${right}`,
  builtIn: 'comes with Agenity', builtInWhy: 'This role comes with Agenity and stays as it is. Make a copy of it and change that.',
  madeBy: (who) => (who ? `made by ${who}` : 'made here'),
  has: 'Who has it', hasNobody: 'Nobody has it.', hasMore: (n) => `And ${n} more that you do not see.`,
  copy: 'Make a copy', copyOf: (name) => `${name} 2`,
  begins: 'Begins as', empty: 'Empty', asRole: (name) => `A copy of ${name}`,
  removesRole: (name) => `Remove the role ${name}?`,
  instead: 'Which role do they get in its place?', insteadWhy: (n) => `${n} ${one(n, 'user or group has', 'users and groups have')} it.`,
  notHad: 'Nobody has it, so nobody loses anything.',
};
