// Several people with one Agenity: how somebody comes in, who said yes, and whose subscription is whose.
export default {
  // The doors: a link, and no way in.
  comeIn: 'Come in',
  signInHere: 'Sign in on this device',
  signIn: 'Sign in',
  oneMoment: 'One moment…',
  whyComeIn: 'Somebody lets you in here. You speak with Agenity alone, and the projects belong to all who are here.',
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

  // More
  signedInAs: (name) => `Signed in as ${name}`,
  leaves: { title: 'Sign out here?', text: 'You need a new link to come in again.', yes: 'Sign out all the same' },

  // State
  saidYes: (who, at) => `${who} said yes to the plan${at ? ` on ${new Date(at).toLocaleString([], { day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' })}` : ''}.`,
  subscriptions: 'Subscriptions',
  subscriptionsOf: 'Subscriptions of this project',
  runsOn: (more) => `Each piece of work runs on a subscription of the person who has ordered it${more ? ', and on these:' : '.'}`,
  lentBy: (who) => `Lent by ${who}`,
  you: 'you',
  takeBack: 'Take back',
  takeThisBack: (name) => `Take ${name} back`,
  notLentAnyMore: (name, team) => `${name} is not lent to ${team} any more.`,
  lendOne: 'Lend one of yours to this project',
  lendWhy: (team) => `All work of ${team} may run on it then, whoever has ordered it. You can take it back at any time.`,
  whichOne: 'Which one?',
  lend: (name) => `Lend ${name || 'it'}`,
  keep: 'Keep it to myself',
  isLent: (name, team) => `${name} is lent to ${team}.`,

  // Team
  ofOthers: 'Subscriptions of the others',
  noneOfYours: 'You have connected none.',
  connectedBy: (who, lent) => `Connected by ${who}${lent?.length ? `, and lent to ${lent.join(', ')}` : ''}`,
};
