// What an agent can be made of here: the programs, the sources of models with the accounts
// that are stored for them, and the places. The daemon says it (GET /api/v1/register,
// docs/adr/0002); no component has a list of its own.
import { ask } from './setup.js';
import { SIGN_INS } from './signIn.js';

export const EMPTY = { programs: [], providers: [], places: [] };

/** The accounts in it are those that whoever asks can use in this project. */
export const loadRegister = async (team = '', how = undefined) => ({ ...EMPTY, ...(await ask(`/register${team ? `?team=${encodeURIComponent(team)}` : ''}`, 'GET', undefined, how)) });

/** The programs that a person can choose: they are here, and some source has models for them. One that `waits` says why it cannot be chosen now. */
export const offered = (reg) => reg.programs.filter((p) => p.installed && !p.hidden && Object.keys(p.providers).length);

/** The sources of models for a program, the ones with an account first. */
export function sources(reg, program) {
  const fits = reg.programs.find((p) => p.id === program)?.providers ?? {};
  return reg.providers
    .filter((s) => fits[s.id])
    .map((s) => ({ ...s, own: fits[s.id] === 'own' }))
    .sort((a, b) => (b.accounts.length > 0) - (a.accounts.length > 0));
}

/** Its models as choices. A model of a source that others can use too is "source/model". */
export function models(reg, program) {
  const all = new Map();
  for (const s of sources(reg, program)) {
    for (const m of s.models ?? []) {
      const value = s.own ? m.id : `${s.id}/${m.id}`;
      const price = m.price ? `, $${m.price.in} in and $${m.price.out} out for a million tokens` : '';
      if (!all.has(value)) all.set(value, { value, label: s.own ? m.name || m.id : `${m.name || m.id} (${s.name}${price})` });
    }
  }
  return [...all.values()];
}

/** The source that a choice of a model names, else undefined. */
export const sourceOf = (reg, program, model) => sources(reg, program).find((s) => !s.own && model?.startsWith(s.id + '/'));

/** What a person reads for a choice of a model. */
export function modelName(reg, program, model) {
  const named = sourceOf(reg, program, model);
  const id = named ? model.slice(named.id.length + 1) : model;
  const known = (named ? [named] : sources(reg, program)).flatMap((s) => s.models ?? []).find((m) => m.id === id);
  return known?.name ?? '';
}

/** The keys that the installation brings, in the form of the stored ones. */
export const ofInstallation = (reg) => [...new Map(reg.providers.flatMap((p) => p.accounts
  .filter((a) => a.id.startsWith('installation:'))
  .map((a) => [a.id, { ...a, provider: p.account, provider_label: p.name }]))).values()];

/** The kinds of accounts that work for a program with that model. */
export function accountKinds(reg, program, model) {
  const named = sourceOf(reg, program, model);
  return named ? [named.account] : sources(reg, program).map((s) => s.account);
}

/** Whether a source takes a key that a person can paste, and not a sign-in. */
export const takesKey = (s) => !s.login && !SIGN_INS[s.account];

/** The source for a new key: that of the model, else the first that takes one. */
export const keySource = (reg, program, model) => {
  const named = sourceOf(reg, program, model);
  return named && takesKey(named) ? named : sources(reg, program).find(takesKey);
};

/** A role as a person reads it, out of its ID. */
export const roleName = (id) => id.replaceAll('-', ' ').replace(/^./, (c) => c.toUpperCase());

/** The command that signs a program in on the machine itself. With it an account is no must. */
export const loginOf = (reg, program) => sources(reg, program).find((s) => s.login)?.login ?? '';

/** The program and the model that a lead begins with: of those with an account the one that a person
    has chosen for its role (`first`), else the one that the register names for it, else the one that
    did best at leading, of two alike the cheaper one. Without any account it is the one to connect first. */
export function leadOn(reg, first = reg.lead) {
  const all = [];
  for (const p of offered(reg).filter((one) => !one.waits)) {
    for (const s of sources(reg, p.id)) {
      for (const m of s.models ?? []) {
        const model = s.own ? m.id : `${s.id}/${m.id}`;
        all.push({
          program: p.id, model, name: m.name || m.id,
          account: s.accounts[0]?.id ?? '',
          rank: [s.accounts.length > 0, first?.program === p.id && first.model === model, !!m.leads, m.measured?.lead ?? 0, s.own, -(m.price?.out ?? 0)],
        });
      }
    }
  }
  const better = (a, b) => { const i = a.rank.findIndex((v, n) => Number(v) !== Number(b.rank[n])); return i < 0 ? 0 : b.rank[i] - a.rank[i]; };
  return all.sort(better)[0];
}
