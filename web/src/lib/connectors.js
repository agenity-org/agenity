// What the page Connectors makes of the answer of the daemon (GET /api/v1/connectors, docs/adr/0077). It knows kinds of service and no name of any.
import { fetched } from './artifacts.svelte.js';
import { w } from '../words/index.js';

export const AT = '/connectors';
export const oneAt = (id, what = '') => `${AT}/${encodeURIComponent(id)}${what && `/${what}`}`;

/** The sign of each job, a name of components/Icon.svelte. */
export const SIGNS = {
  models: 'starred', code: 'changes', place: 'cluster', checks: 'check', tests: 'test', release: 'news', voice: 'wave', 'sign-in': 'person', documents: 'library', tools: 'plug', events: 'bell', agents: 'agents',
  map: 'project', pdf: 'text', scans: 'scan', way: 'phone', keys: 'key', meaning: 'find', relations: 'cluster', safety: 'lock', browser: 'look', kit: 'terminal',
};

/** Each person signs in there for the documents that are theirs (docs/adr/0097). Such an account stands for nobody else, and nothing else works with it. */
export const eachSigns = (c) => c.gives.some((g) => g.each);

/** What a person has connected for this service: its accounts, or true where it needs none. With a sign-in, whether people come in by it. */
const serves = (c, g) => (g.signs ? !!g.in_use : g.each ? c.accounts.some((a) => a.kept === 'documents') : g.kind === 'code' ? c.accounts.some((a) => a.kept === 'git') : g.ask ? c.accounts.some((a) => a.ask === g.ask) : c.accounts.length > 0);
/** It is connected here for that kind of service, or for any. What somebody brought, or the installation has connected, stands there before it has an account. */
export const isConnected = (c, kind = '') => {
  const stands = (g) => (g.each ? false : g.signs ? c.origin === 'own' : c.ready || c.set || c.origin !== 'built-in' || !c.asks?.length);
  return c.gives.some((g) => (!kind || g.kind === kind) && (stands(g) || serves(c, g)));
};
/** It works without an account: it asks for none, or somebody brought it here and everything that it asks for may stay empty. */
export const needsNone = (c) => (!c.asks?.length && !eachSigns(c)) || (c.origin === 'own' && c.asks.every(mayStayEmpty));
const mayStayEmpty = (a) => a.implied || (a.with === 'fields' && !a.signs_in && (a.fields ?? []).every((f) => f.optional));
/** For this account one signs in at the service: its file says so, or somebody has done it. */
export const signsThere = (c, ask) => (ask.with === 'sign-in-there' && !ask.implied) || c.accounts.some((a) => a.ask === ask.id && a.kept === 'there');
/** The account for which that can be, when nobody has done it yet. */
export const couldSignThere = (c) => c.asks?.find((a) => signsThere(c, a)) ?? c.asks?.find(mayStayEmpty);
/** The word with which the browser comes back from a sign-in there, '' when it has not. It is read once. */
export function cameBack() {
  const url = new URL(location.href), how = url.searchParams.get('there');
  if (how === null) return '';
  url.searchParams.delete('there');
  history.replaceState(history.state, '', url);
  return how;
}
/** The accounts of a connector with which that kind of service works. */
export function accountsFor(c, kind) {
  const asks = c.gives.filter((g) => g.kind === kind && !g.each).map((g) => g.ask);
  return c.accounts.filter((a) => (a.kept === 'git' ? kind === 'code' : a.kept === 'documents' ? kind === 'documents' : asks.includes(a.ask) || asks.includes(undefined)));
}
export const isOff = (c, kind = '', part = '') => c.gives.filter((g) => (!kind || g.kind === kind) && (!part || g.part === part)).every((g) => !g.on);

/** The host of an address, as a person reads it. */
export const hostOf = (address) => { try { return new URL(address).host; } catch { return address; } };
/** The hosts that it talks with. One that the person types is none yet. */
export const talksWith = (c) => c.talks.filter((host) => !host.includes('{'));
/** Where an account goes, for a person to read: the hosts, and whether the program of the connector is among it (ProgramMark in
 *  internal/connectors/account.go). The daemon gets back what it has said, as it is. */
export const goesTo = (to = []) => ({ hosts: to.filter((one) => !one.startsWith('program:')), program: to.some((one) => one.startsWith('program:')) });

const signs = new Map();
/** Its picture as an address for an img, which alone would not carry the sign-in of the page. */
export function signOf(c) {
  const key = [c.id, c.release, c.at].join(' ');
  if (!signs.has(key)) signs.set(key, fetched(`/api/v1${oneAt(c.id, 'picture')}`).then((b) => URL.createObjectURL(b)).catch(() => { signs.delete(key); return ''; }));
  return signs.get(key);
}

// What a service at an address can give without a file of its author: its form is the usual one of its kind (docs/PLUGINS.md).
export const BY_ADDRESS = ['tools', 'documents', 'events'];
/** The folder of a connector for a service at an address, as the daemon takes it. A name that is there already is a new version of that one. */
export function folderFor(kind, name, address) {
  const plain = name.normalize('NFKD').toLowerCase().replace(/[\u0300-\u036f]/g, '').replace(/[^a-z0-9]+/g, '-').replace(/^-/, '').slice(0, 40).replace(/-$/, '');
  const id = plain || `service-${[...name].map((one) => one.codePointAt(0).toString(36)).join('').slice(0, 30)}`; // a name in other letters
  const q = JSON.stringify, t = w.connectors.own.service;
  const text = `version: agenity.org/v1
kind: connector
id: ${id}
name: ${q(name)}
about: ${q(t.about[kind](hostOf(address)))}
gives:
  - {kind: ${kind}, address: ${q(address)}}
asks:
  - id: account
    name: ${q(t.account(name))}
    fields:
      - {id: key, name: ${q(t.key[kind][0])}, hint: ${q(t.key[kind][1])}, secret: true${kind === 'events' ? '' : ', optional: true'}}
`;
  return { 'connector.yaml': btoa(String.fromCharCode(...new TextEncoder().encode(text))) };
}

const inBase64 = (file) => new Promise((gives, no) => {
  const reads = new FileReader();
  reads.onload = () => gives(reads.result.slice(reads.result.indexOf(',') + 1));
  reads.onerror = () => no(reads.error);
  reads.readAsDataURL(file);
});
/** The files of a folder that a person has chosen, as the daemon takes them. What Git and programs keep for themselves stays here. */
export async function filesOf(list) {
  const all = [...list].map((f) => [f.webkitRelativePath || f.name, f]).filter(([path]) => !/(^|\/)(\.git|node_modules)\//.test(path));
  return Object.fromEntries(await Promise.all(all.map(async ([path, f]) => [path, await inBase64(f)])));
}
