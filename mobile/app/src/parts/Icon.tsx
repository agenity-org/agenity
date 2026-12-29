// Every sign, in the hand of the page: lines of one width in the colour of the text beside them.
import Svg, { Path } from 'react-native-svg';

const LINES = {
  wave: 'M4 10.5v3M8 7.5v9M12 4.5v15M16 7.5v9M20 10.5v3',
  mic: 'M12 14.5a3 3 0 0 0 3-3V7a3 3 0 0 0-6 0v4.5a3 3 0 0 0 3 3zM5.8 11.3a6.2 6.2 0 0 0 12.4 0M12 17.5V21',
  up: 'M12 19V5.5M6 11.2l6-6 6 6',
  down: 'M7 10l5 5 5-5',
  back: 'M14.5 6l-6 6 6 6',
  next: 'M9.5 6l6 6-6 6',
  close: 'M6.5 6.5l11 11M17.5 6.5l-11 11',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  chat: 'M5 5h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-6.5L8 21v-4H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2z',
  project: 'M3 7.5A2.5 2.5 0 0 1 5.5 5h3.2l2.3 2.5h7.5A2.5 2.5 0 0 1 21 10v6.5a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 16.5z',
  room: 'M9.5 4 7.5 20M16.5 4l-2 16M4 9.2h16.5M3.5 14.8H20',
  settings: 'M4 7.5h8.5M17 7.5h3M4 16.5h3M11.5 16.5H20M14.8 9.7a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4zM9.2 18.7a2.2 2.2 0 1 0 0-4.4 2.2 2.2 0 0 0 0 4.4z',
  lock: 'M7 10.5h10a1.5 1.5 0 0 1 1.5 1.5v6.5A1.5 1.5 0 0 1 17 20H7a1.5 1.5 0 0 1-1.5-1.5V12A1.5 1.5 0 0 1 7 10.5zM8.3 10.5V8a3.7 3.7 0 0 1 7.4 0v2.5',
  scan: 'M4 8.5V6a2 2 0 0 1 2-2h2.5M15.5 4H18a2 2 0 0 1 2 2v2.5M20 15.5V18a2 2 0 0 1-2 2h-2.5M8.5 20H6a2 2 0 0 1-2-2v-2.5M8 12h8',
  stop: 'M8 7h8a1 1 0 0 1 1 1v8a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1z',
  mute: 'M12 14.5a3 3 0 0 0 3-3V7a3 3 0 0 0-6 0v4.5a3 3 0 0 0 3 3zM5.8 11.3a6.2 6.2 0 0 0 12.4 0M12 17.5V21M4 4l16 16',
  clock: 'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 7.5V12l3 2',
};
export type Sign = keyof typeof LINES;
export function Icon({ name, size = 24, color }: { name: Sign; size?: number; color: string }) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={name === 'wave' ? 2.2 : 1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <Path d={LINES[name]} />
    </Svg>
  );
}
