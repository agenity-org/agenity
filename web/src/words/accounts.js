// My accounts: what a person has connected so that their agents can work with it. No service is named here: what one is called comes from its connector.
import connectors from './connectors.js';
import { lang } from './lang.js';

/** The kinds in the words of this page; another one is called as on the page Connectors. */
const KINDS = { models: 'AI', code: 'Code', voice: 'Voice', place: 'Computers', documents: 'Documents', tools: 'Tools' };
const part = (at, how) => new Intl.DateTimeFormat(lang, how).format(at);

export default {
  title: 'My accounts',
  the: 'your accounts',
  failed: 'Your accounts cannot be shown',
  notForSignIn: 'For your agents. They have nothing to do with how you sign in to Agenity.',
  kind: (id) => KINDS[id] ?? connectors.kindOf(id),
  none: 'You have no account yet.',
  notYet: 'Not connected yet:',
  change: 'Change',
  changeOf: (name) => `Change ${name}`,
  also: (kinds) => `also ${kinds.join(', ')}`,

  // How full one is
  of: { week: 'of this week', hours: 'of the five hours' },
  period: { week: 'This week', hours: 'The five hours' },
  fresh: (when) => `fresh ${when}`,
  /** 16:00 today, else Wed 6 Jan, 16:00. */
  when(reset, now = new Date()) {
    const at = new Date(reset), time = part(at, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
    return at.toDateString() === now.toDateString() ? time : `${part(at, { weekday: 'short' })} ${at.getDate()} ${part(at, { month: 'short' })}, ${time}`;
  },

  /** What is wrong, in its row. */
  wrong: { ended: 'Sign-in ended', key: 'Its key is not accepted', barred: 'Cannot be used now', wants: 'Needs a new sign-in', rests: 'Waits for your yes', down: 'Does not work' },

  // One account
  usedFor: 'Used for',
  works: 'Who works on it',
  nobody: 'Nobody works on it now.',
  signIn: 'Sign-in',
  account: 'This account',
  key: 'Key',
  newKey: 'Type a new key',
  since: (at) => `since ${new Date(at).getDate()} ${part(new Date(at), { month: 'long' })} ${new Date(at).getFullYear()}`,
  service: (name) => `${name} under Connectors`,

  // Another one
  add: 'Add an account',
  which: 'Which service?',
  ownAddress: 'Models at your own address',
};
