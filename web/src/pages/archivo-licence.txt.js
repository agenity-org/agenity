// The SIL Open Font License asks that its text goes along with the letters. Whoever gets them from this site finds it here.
import licence from '../fonts/LICENSE?raw';

export const GET = () => new Response(licence, { headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
