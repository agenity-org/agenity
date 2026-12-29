// The small parts of all screens.
import { Pressable, Text, View, type PressableProps, type ViewProps } from 'react-native';
import type { ReactNode } from 'react';
import { state, useApp, wake } from '../store';
import { styles } from '../theme';
import { Icon, type Sign } from './Icon';

const useStyles = styles((c) => ({
  button: { minHeight: 50, borderRadius: 25, paddingHorizontal: 22, alignItems: 'center', justifyContent: 'center', flexDirection: 'row', gap: 8, backgroundColor: c.blue },
  second: { backgroundColor: c.chip }, plain: { backgroundColor: 'transparent' }, pressed: { opacity: 0.7 }, off: { opacity: 0.45 },
  buttonText: { color: c.onBlue, fontSize: 17, fontWeight: '600' }, secondText: { color: c.text }, badText: { color: c.bad },
  round: { width: 44, height: 44, borderRadius: 22, alignItems: 'center', justifyContent: 'center' },
  card: { backgroundColor: c.card, borderRadius: 16, overflow: 'hidden' },
  row: { minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 16, paddingVertical: 10 },
  rowLine: { borderTopWidth: 1, borderTopColor: c.line },
  rowText: { flex: 1, color: c.text, fontSize: 16 }, rowMore: { color: c.quiet, fontSize: 16, flexShrink: 1 },
  title: { color: c.quiet, fontSize: 13, fontWeight: '600', marginTop: 24, marginBottom: 8, marginHorizontal: 16 },
  foot: { color: c.quiet, fontSize: 13, lineHeight: 18, marginTop: 8, marginHorizontal: 16 },
  note: { flexDirection: 'row', alignItems: 'center', gap: 10, backgroundColor: c.chip, paddingHorizontal: 16, paddingVertical: 10 },
  noteText: { flex: 1, color: c.text, fontSize: 14, lineHeight: 19 }, noteDo: { color: c.link, fontSize: 14, fontWeight: '600' },
  track: { height: 8, borderRadius: 4, backgroundColor: c.chip, overflow: 'hidden' }, filled: { height: 8, borderRadius: 4, backgroundColor: c.done },
}));

export function Button({ title, kind = 'first', icon, disabled, ...more }: { title: string; kind?: 'first' | 'second' | 'bad' | 'plain'; icon?: Sign } & Omit<PressableProps, 'style' | 'children'>) {
  const s = useStyles();
  return (
    <Pressable role="button" disabled={disabled} style={({ pressed }) => [s.button, kind !== 'first' && s.second, kind === 'plain' && s.plain, pressed && s.pressed, disabled && s.off]} {...more}>
      {icon ? <Icon name={icon} size={20} color={kind === 'first' ? s.c.onBlue : s.c.text} /> : null}
      <Text style={[s.buttonText, kind !== 'first' && s.secondText, kind === 'bad' && s.badText]}>{title}</Text>
    </Pressable>
  );
}
export function Round({ icon, label, on, size = 44, color, ground, ...more }: { icon: Sign; label: string; on?: boolean; size?: number; color?: string; ground?: string } & Omit<PressableProps, 'style' | 'children'>) {
  const s = useStyles();
  return (
    <Pressable role="button" aria-label={label} aria-selected={on} hitSlop={4} style={({ pressed }) => [s.round, { width: size, height: size, borderRadius: size / 2, backgroundColor: ground ?? 'transparent' }, pressed && s.pressed, more.disabled && s.off]} {...more}>
      <Icon name={icon} size={size * 0.52} color={color ?? s.c.text} />
    </Pressable>
  );
}
export function Card(props: ViewProps) { const s = useStyles(); return <View {...props} style={[s.card, props.style]} />; }
export function Title({ children }: { children: string }) { const s = useStyles(); return <Text role="heading" style={s.title}>{children}</Text>; }
export function Foot({ children }: { children: ReactNode }) { const s = useStyles(); return <Text style={s.foot}>{children}</Text>; }
export function Row({ title, more, first, onPress, children, bad, ...rest }: { title: string; more?: string; first?: boolean; bad?: boolean; children?: ReactNode } & Omit<PressableProps, 'style' | 'children'>) {
  const s = useStyles();
  const inside = (
    <>
      <Text style={[s.rowText, bad && s.badText]}>{title}</Text>
      {more ? <Text style={s.rowMore} numberOfLines={1}>{more}</Text> : null}
      {children}
      {onPress && !bad && !children ? <Icon name="next" size={18} color={s.c.quiet} /> : null}
    </>
  );
  return onPress ? <Pressable role="button" onPress={onPress} style={({ pressed }) => [s.row, !first && s.rowLine, pressed && { backgroundColor: s.c.card2 }]} {...rest}>{inside}</Pressable> : <View style={[s.row, !first && s.rowLine]}>{inside}</View>;
}
export function Bar({ part }: { part: number }) {
  const s = useStyles();
  return <View style={s.track}><View style={[s.filled, { width: `${Math.round(Math.min(1, Math.max(0, part)) * 100)}%` }]} /></View>;
}

/** One quiet line while there is no way to Agenity. A line that comes back at once is not worth a word. */
export function LineNote() {
  const s = useStyles();
  const line = useApp((a) => a.line);
  if (line.state === 'up' || (line.state === 'calling' && state().chats)) return null;
  return (
    <View style={s.note} role="status">
      <Text style={s.noteText}>{line.state === 'calling' ? 'Looking for your Agenity…' : line.why}</Text>
      {line.state === 'away' ? <Pressable role="button" hitSlop={12} onPress={wake}><Text style={s.noteDo}>Try again</Text></Pressable> : null}
    </View>
  );
}
