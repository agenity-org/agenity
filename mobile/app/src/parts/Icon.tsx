// Every sign, in the hand of the page: the same lines as in web/src/components/Icon.svelte (a test compares them), in the
// colour of the text beside them. The word beside it, or the label of the button, says what it means.
import { I18nManager } from 'react-native';
import Svg, { Path } from 'react-native-svg';

export const LINES = {
  home: 'M3 11l9-8 9 8v10h-6v-6H9v6H3z',
  state: 'M3 3v18h18M7 9l4 4 3-3 6 7',
  board: 'M4 4h4v16H4zM10 4h4v10h-4zM16 4h4v13h-4z',
  library: 'M4 4h5v16H4zM9 4h5v16H9zM15 5l4-1 3 15-4 1z',
  agents: 'M8 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM1.5 21c0-4 3-6.5 6.5-6.5s6.5 2.5 6.5 6.5M16 3.5a4 4 0 0 1 0 7M18.5 14.5c2.5 1 4 3.2 4 6.5',
  wave: 'M3 10v4M7.5 6v12M12 3v18M16.5 7v10M21 10v4',
  menu: 'M4 7h16M4 12h16M4 17h16',
  mic: 'M12 3a3 3 0 0 1 3 3v5a3 3 0 0 1-6 0V6a3 3 0 0 1 3-3zM5.5 11.5a6.5 6.5 0 0 0 13 0M12 18v3',
  muted: 'M15 10V6a3 3 0 0 0-5.7-1.3M9 9v2a3 3 0 0 0 4.6 2.5M5.5 11.5a6.5 6.5 0 0 0 10.6 5M18.5 11.5a6.5 6.5 0 0 1-.6 2.7M12 18v3M4 4l16 16',
  unseen: 'M3 3l18 18M10 6.2A10 10 0 0 1 12 6c5 0 8.5 4 9.5 6-.4.8-1.2 2-2.5 3.2M6.5 7.8C4.3 9.2 3 11.2 2.5 12c1 2 4.5 6 9.5 6 1.6 0 3-.4 4.2-1M9.5 10a3 3 0 0 0 4.3 4.2',
  send: 'M12 20V4M5 11l7-7 7 7',
  halt: 'M7 7h10v10H7z',
  down: 'M6 9l6 6 6-6',
  back: 'M14.5 6l-6 6 6 6',
  next: 'M9.5 6l6 6-6 6',
  close: 'M5 5l14 14M19 5L5 19',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  chat: 'M5 5h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-6.5L8 21v-4H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2z',
  project: 'M3 7.5A2.5 2.5 0 0 1 5.5 5h3.2l2.3 2.5h7.5A2.5 2.5 0 0 1 21 10v6.5a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 16.5z',
  settings: 'M4 7.5h8.5M17 7.5h3M4 16.5h3M11.5 16.5H20M14.8 9.7a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4zM9.2 18.7a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4z',
};
/** Only the phone has these. */
const OWN = {
  lock: 'M7 10.5h10a1.5 1.5 0 0 1 1.5 1.5v6.5A1.5 1.5 0 0 1 17 20H7a1.5 1.5 0 0 1-1.5-1.5V12A1.5 1.5 0 0 1 7 10.5zM8.3 10.5V8a3.7 3.7 0 0 1 7.4 0v2.5',
  scan: 'M4 8.5V6a2 2 0 0 1 2-2h2.5M15.5 4H18a2 2 0 0 1 2 2v2.5M20 15.5V18a2 2 0 0 1-2 2h-2.5M8.5 20H6a2 2 0 0 1-2-2v-2.5M8 12h8',
  clock: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 7.5V12l3 2',
};
export type Sign = keyof typeof LINES | keyof typeof OWN;
const TURNS = I18nManager.isRTL ? { transform: [{ scaleX: -1 }] } : undefined; // where one reads from right to left
export function Icon({ name, size = 24, color }: { name: Sign; size?: number; color: string }) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={name === 'wave' ? 2.4 : 2} strokeLinecap="round" strokeLinejoin="round" style={name === 'back' || name === 'next' ? TURNS : undefined} aria-hidden>
      <Path d={{ ...LINES, ...OWN }[name]} />
    </Svg>
  );
}
