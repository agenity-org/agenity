// Small things around what a person has connected from elsewhere (docs/adr/0050).
import { lang } from '../words/index.js';

/** Whether it is one of the services that a connector brings (docs/adr/0086), and not the one that Agenity brings itself. */
export const isGiven = (c) => c.kind === 'connector';
/** The name of the service where it lies. */
export const lies = (c) => (isGiven(c) ? c.account : 'Microsoft');

/** Where a person sees at Microsoft which applications they have let in, and takes that back. */
export const PERMISSIONS = 'https://myapps.microsoft.com';
/** Where an application is registered at Microsoft. */
export const ENTRA = 'https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade';

/** How a sign-in at Microsoft was from which the browser comes back, '' for none. It says it once. */
export function cameBack() {
  const url = new URL(location.href), how = url.searchParams.get('source');
  if (!how) return '';
  url.searchParams.delete('source');
  history.replaceState(history.state, '', url);
  return how;
}

const CLOCK = new Intl.DateTimeFormat(lang, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
/** The time of a moment that is near, '' for none. */
export const clock = (at) => (at ? CLOCK.format(new Date(at)) : '');
