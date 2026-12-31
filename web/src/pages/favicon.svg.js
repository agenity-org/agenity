// The mark in the tab of the browser, in the colours of lib/look.js. It is a file of the built site, as every page is.
import { mark } from '../lib/brand.js';

export const GET = () => new Response(mark(), { headers: { 'Content-Type': 'image/svg+xml' } });
