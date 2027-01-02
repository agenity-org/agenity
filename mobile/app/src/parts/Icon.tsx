// Every sign, in the hand of the page: the same lines as in web/src/components/Icon.svelte (a test compares them), in the
// colour of the text beside them. The word beside it, or the label of the button, says what it means.
import { I18nManager } from 'react-native';
import Svg, { Path } from 'react-native-svg';

export const LINES = {
  home: 'M3 11l9-8 9 8v10h-6v-6H9v6H3z',
  changes: 'M12 4v9M7.5 8.5h9M7.5 19h9',
  think: 'M9.5 20.5h5M10 17.5h4M9.7 17.5c0-1.6-.6-2.5-1.5-3.6a5.8 5.8 0 1 1 7.6 0c-.9 1.1-1.5 2-1.5 3.6',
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
  room: 'M9.5 4 7.5 20M16.5 4l-2 16M4 9.2h16.5M3.5 14.8H20',
  terminal: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM7 9.5l3 2.5-3 2.5M12.5 15H17',
  plus: 'M12 5v14M5 12h14',
  more: 'M5.5 12h.01M12 12h.01M18.5 12h.01',
  pause: 'M8.5 5.5v13M15.5 5.5v13',
  begin: 'M8 5l11 7-11 7z',
  sun: 'M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4',
  moon: 'M20 14.2A8 8 0 1 1 9.8 4a6.5 6.5 0 0 0 10.2 10.2z',
  person: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4.5 20.5c.8-3.9 3.7-6 7.5-6s6.7 2.1 7.5 6',
  text: 'M6.5 3.5h7.5L18.5 8v11a1.5 1.5 0 0 1-1.5 1.5H6.5A1.5 1.5 0 0 1 5 19V5a1.5 1.5 0 0 1 1.5-1.5zM8.5 11.5h6.5M8.5 15.5h6.5',
  phone: 'M8.5 3h7A1.5 1.5 0 0 1 17 4.5v15a1.5 1.5 0 0 1-1.5 1.5h-7A1.5 1.5 0 0 1 7 19.5v-15A1.5 1.5 0 0 1 8.5 3zM11 17.8h2',
  cluster: 'M9 3.5h6v5H9zM3.5 15.5h6v5h-6zM14.5 15.5h6v5h-6zM12 8.5V12M6.5 15.5V12h11v3.5',
  view: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM13 4.5v15',
  reload: 'M19.5 12a7.5 7.5 0 1 1-2.2-5.3M19.5 4v4h-4',
  inbox: 'M4 13.5 6.5 5h11L20 13.5V19H4zM4 13.5h4.5L10 16h4l1.5-2.5H20',
  bell: 'M12 3.5a5.5 5.5 0 0 1 5.5 5.5c0 5 2 6.5 2 6.5h-15s2-1.5 2-6.5A5.5 5.5 0 0 1 12 3.5zM10 19a2.2 2.2 0 0 0 4 0',
  plug: 'M9 3.5v5M15 3.5v5M6.5 8.5h11V12a5.5 5.5 0 0 1-11 0zM12 17.5v3',
  records: 'M12 3.5 19 6v5.5c0 4.3-2.9 7.4-7 9-4.1-1.6-7-4.7-7-9V6zM9 10h6M9 13.5h4',
  question: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM9.5 9.7a2.5 2.5 0 1 1 3.7 2.2c-.8.5-1.2 1-1.2 1.8M12 16.5h.01',
  approve: 'M12 3.5 19 6v5.5c0 4.3-2.9 7.4-7 9-4.1-1.6-7-4.7-7-9V6zM8.8 11.8l2.3 2.3 4.2-4.4',
  task: 'M5 4.5h14v15H5zM8.5 12l2.4 2.4 4.6-4.9',
  reply: 'M9 7 4 12l5 5M4.5 12H14a5.5 5.5 0 0 1 5.5 5.5V19',
  look: 'M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12zM12 14.8a2.8 2.8 0 1 0 0-5.6 2.8 2.8 0 0 0 0 5.6z',
  news: 'M4 10v4h3.5l7 4V6l-7 4zM18 9.5a3.6 3.6 0 0 1 0 5',
  story: 'M6.5 4h11v16L12 15.8 6.5 20z',
  bug: 'M8 9.5h8V15a4 4 0 0 1-8 0zM9 9.5a3 3 0 0 1 6 0M4 7.5 8 10M20 7.5 16 10M3.5 13.5H8M16 13.5h4.5M4.5 19.5 8.3 16.8M19.5 19.5l-3.8-2.7M12 10v8.5',
  test: 'M9 3.5h6M10 3.5V10l-5 8.5A1.3 1.3 0 0 0 6.2 20.5h11.6a1.3 1.3 0 0 0 1.2-2L14 10V3.5M7.5 15h9',
  research: 'M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5 20.5 20.5M8 10.5h5',
  epic: 'M13.5 3 5.5 13.5h6L10.5 21l8-10.5h-6z',
  calendar: 'M4.5 6h15v13.5h-15zM4.5 10.5h15M8.5 3.5V8M15.5 3.5V8',
  event: 'M12 3.5v3M12 17.5v3M3.5 12h3M17.5 12h3M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z',
  tag: 'M4 4.5h7.5l8.5 8.5-7 7L4.5 11.5zM8.3 8.3h.01',
  filter: 'M4 6.5h16M7.5 12h9M10.5 17.5h3',
  find: 'M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5 20.5 20.5',
  starred: 'M12 4l2.4 5 5.6.7-4.1 3.8 1.1 5.5-5-2.8L7 19l1.1-5.5L4 9.7 9.6 9z',
  info: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 11v5M12 7.9h.01',
  role: 'M5 4.5h14a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM8.7 12a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM5.8 16.2c.4-1.5 1.5-2.2 2.9-2.2s2.5.7 2.9 2.2M14.5 9.5H18M14.5 13.5H18',
  skill: 'M4 6.5c2.6-1.3 5.4-1.3 8 .5 2.6-1.8 5.4-1.8 8-.5V18.5c-2.6-1.3-5.4-1.3-8 .5-2.6-1.8-5.4-1.8-8-.5zM12 7v12',
  costs: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 7.5V12l3 2',
  out: 'M10 4.5H6a1.5 1.5 0 0 0-1.5 1.5v12A1.5 1.5 0 0 0 6 19.5h4M14.5 8l4 4-4 4M18 12H9.5',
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
    <Svg width={size} height={size} viewBox="0 0 24 24" fill={name === 'starred' ? color : 'none'} stroke={color} strokeWidth={name === 'wave' ? 2.4 : name === 'more' ? 3 : 2} strokeLinecap="round" strokeLinejoin="round" style={name === 'back' || name === 'next' ? TURNS : undefined} aria-hidden>
      <Path d={{ ...LINES, ...OWN }[name]} />
    </Svg>
  );
}
