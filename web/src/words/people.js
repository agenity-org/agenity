// Several people with one Agenity: how somebody comes in, who said yes, and whose subscription is whose.
export default {
  // The doors: a link, and no way in.
  comeIn: 'Come in',
  signInHere: 'Sign in on this device',
  signIn: 'Sign in',
  oneMoment: 'One moment…',
  whyComeIn: 'Somebody lets you in here. You speak with Agenity alone. You see the projects that you begin, and those into which somebody lets you.',
  whySignIn: 'From now on this browser is signed in as you.',
  endsTheOther: 'Somebody is signed in here already: this ends that in this browser.',
  yourName: 'Your name, as the others see it',
  noName: 'What is your name? The others see it.',
  linkOver: 'This link does not work any more',
  linkOverWhy: 'A link lets somebody in once, and only for a day. Ask the person who sent it for a new one.',
  stay: 'Stay who is signed in here',
  haveToken: 'I have a sign-in token',
  out: 'You are not in this Agenity any more',
  nobodysYet: 'Nobody has said yet whose Agenity this is',
  opensByItself: 'This page opens by itself as soon as you can come in.',

  // Above the page
  found: 'You are the first who signed in here, so all from before is yours: the conversation with Agenity, the phones and the subscriptions. If that is wrong, tell whoever runs this Agenity before you go on.',
  haveRead: 'I have read it',
  came: (browsers) => `Somebody has signed in here as you: ${browsers.map((b) => `${b.what || 'A browser'} on ${new Date(b.since).toLocaleString([], { weekday: 'long', hour: '2-digit', minute: '2-digit' })}${b.by ? `, with a link that ${b.by} has made` : ''}`).join('; ')}. If that was not you, sign it out`,
  cameWhere: 'in your profile',
  wasMe: 'It was me',

  // More
  signedInAs: (name) => `Signed in as ${name}`,
  stillIn: 'You are still signed in: the sign-in in front of Agenity does not answer. Try again.',
  signedOut: 'You are signed out',
  signedOutWhy: 'This browser is not signed in to Agenity any more. The place where you signed in can still know you: then “Sign in” lets you in again without a question. On a computer that others use too, sign out there as well.',
  leaves: { title: 'Sign out here?', text: 'You need a new link to come in again.', yes: 'Sign out all the same', loses: (n) => (n > 1 ? `${n} messages that you wrote have not been sent yet. They are deleted when you sign out.` : 'A message that you wrote has not been sent yet. It is deleted when you sign out.') },

  // What is a person's own, in their profile
  save: 'Save',
  saved: 'Saved.',
  you: 'you',
  signedIn: 'Where you are signed in',
  aBrowser: 'A browser',
  thisOne: 'This is the one that you use now',
  cameOn: (when) => `Came in on ${when}`,
  byLinkOf: (who) => `with a link that ${who} has made`,
  signOutThere: 'Sign out there',
  signOutIn: (what) => `Sign out in ${what || 'this browser'}`,

  // A link
  anotherDevice: 'Sign in on another device',
  openThere: 'Open this on your other device',
  sendTo: (name) => `Send this to ${name}`,
  linkWhy: (until, who) => `It works once, until ${until}. Whoever opens it first comes in${who ? ` as ${who}` : ''}, so send it to nobody else. Agenity does not show it again.`,
  trust: 'Whoever is in can begin projects here, and their agents run on this computer. So let in only whom you trust with that.',
  onlyHere: ['This address works only on this computer. For another one start Agenity with ', ' and the address at which others reach it.'],
  copy: 'Copy the link',
  copied: 'Copied',
  takeItBack: 'Take it back',
  close: 'Close',
  linkForNew: 'For somebody new',
  until: (when) => `Until ${when}`,

  // Whoever goes, and their Git accounts
  gitLeft: (name) => `What ${name} connected at a Git server goes too, but for what you keep. What you keep is yours then.`,
  gitKeep: (account) => `Keep ${account}`,
  gitProjects: (projects) => (projects.length ? `${projects.length === 1 ? 'A project works' : 'Projects work'} with it: ${projects.join(', ')}.` : 'No project works with it.'),

  // State
  saidYes: (who, at) => `${who} said yes to the plan${at ? ` on ${new Date(at).toLocaleString([], { day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' })}` : ''}.`,

  // The people of a project (docs/adr/0062)
  inProject: {
    title: 'People',
    inside: (project) => `In ${project}`,
    what: 'the people of this project',
    all: (names) => `In this project: ${new Intl.ListFormat('en').format(names)}`,
    more: (n) => `+${n}`,
    runs: 'Each piece of work runs on a subscription of whoever has ordered it.',
    rights: { looks: 'Viewer', orders: 'Builder', owns: 'Owner' }, // as in users.js
    also: (role, group, all) => `${role}${all ? ' in all projects' : ''}${group ? ` by the group ${group}` : ''}`,
    means: {
      looks: 'Sees everything here and comments. That gives the agents no work.',
      orders: 'Gives the agents work too. It runs on their own subscriptions, and reaches what the Git account of this project reaches.',
      owns: 'Does all of that, and decides who is in the project.',
    },
    may: 'What may they do?',
    mayYou: 'What do you want to do here?',
    you: 'you',
    letInBy: (who, when) => `let in by ${who} on ${when}`,
    since: (when) => `since ${when}`,
    gone: 'does not use this Agenity any more',
    waits: 'comes in when they sign in here',
    notYet: 'has not signed in yet',

    letIn: 'Let somebody in',
    yes: 'Let in',
    who: 'Who?',
    choose: 'Choose',
    address: 'Their address',
    addressWhy: 'The one with which they sign in here. They are in as soon as they do.',
    about: 'Who can come in, and on what their work runs',
    nobodyLeft: 'Everybody who uses this Agenity is in this project already.',
    newFirst: 'Make a new user first.',
    askFirst: (who) => `${who} lets people into this Agenity.`,

    change: 'Change',
    changeOf: (who) => `Change what ${who} may do here`,
    save: 'Save',
    keep: 'Cancel',
    takeOut: 'Take out',
    takeOutOf: (who) => `Take ${who} out of this project`,
    sureOut: 'What they have open here ends at once. What they wrote stays. Work that they have ordered stops until somebody takes it over.',
    leave: 'Leave this project',
    sureLeave: 'You do not see it any more. Work that you have ordered stops until somebody takes it over.',
    takeBack: 'Take back',
    takeBackOf: (who) => `Do not let ${who} in`,

    isIn: (who) => `${who} is in.`,
    comes: (who) => `${who} is in as soon as they sign in here.`,
    isNow: (who, may) => `${who}: ${may}.`,
    isOut: (who) => `${who} is not in this project any more.`,
    notAsked: (who) => `${who} does not come in any more.`,

    news: 'Who came, went and looked in',
    was: {
      begun: (who) => `${who} began the project`,
      before: (who) => `${who} had the project before`,
      given: (who, by, may) => `${by || 'Agenity'} lets ${who} in: ${may}`,
      changed: (who, by, may) => `${by || 'Agenity'} changes what ${who} may do: ${may}`,
      taken: (who, by) => `${by || 'Agenity'} takes ${who} out`,
      left: (who) => `${who} has left`,
      came: (who) => `${who} has signed in and is in`,
    },
    looked: (who, why) => `${who} looks into it for a while: ${why}`,

    // Work of somebody else
    worksForAll: (agent) => `${agent} works for everybody who orders work here, so it runs on no subscription of a single person.`,
    worksFor: (agent, who) => `${agent} works for ${who}, on what ${who} has connected.`,
    takeOver: 'Take the work over',
    takesOver: 'It goes on with your subscription now.',
    onlyLooks: 'You look and comment here.',
    comment: 'Write a comment',
    commentAt: 'A comment in this project',
    commentWhy: 'Everybody in the project reads it. It gives the agents no work.',

    // The projects of others, for the first person
    elsewhere: 'Projects of others',
    elsewhereWhy: 'You are not in these. You can look into one for a while, and its owners read that and why.',
    owners: (names) => (names.length ? `Owned by ${new Intl.ListFormat('en').format(names)}` : 'Nobody owns it'),
    look: 'Look into it',
    lookInto: (name) => `Look into ${name}`,
    why: 'Why?',
    whyWhy: 'Its owners read this.',
    until: 'You look into this project for a while. Its owners know that.',
    nobodys: 'Nobody owns these projects any more',
    newOwner: 'Choose an owner',
    newOwnerOf: (name) => `Choose an owner for ${name}`,
    newOwnerWhy: 'Nobody who owns it uses this Agenity any more.',
    makeOwner: 'Make them the owner',
  },

  // Team
  ofOthers: 'Subscriptions of the others',
  noneOfYours: 'You have connected none.',
  connectedBy: (who) => `Connected by ${who}`,
};
