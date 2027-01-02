// Button: something the person does. One main thing on a screen is `full`, all others are plain. With `sign` and `label`
// and nothing inside it is a sign alone, only for what everybody knows: close, back, send. As the page's (web/src/parts).
//
//   full      filled with the one colour: the main thing
//   on        it is pressed, and stays so
//   sign      a name of Icon, before the words or alone
//   label     what it does, for who does not see it; needed when the sign is alone
//   size      of a sign alone
//   busy      it is being done: it says so and does nothing more
//   wide      as wide as there is room
import { ActivityIndicator, Pressable, type PressableProps } from 'react-native';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { Icon, type Sign } from './Icon';
import { Text } from './Text';

const useStyles = styles((c) => ({
  one: { minHeight: SIZE.tap, minWidth: SIZE.tap, maxWidth: '100%', paddingVertical: SPACE[2], paddingHorizontal: 14, flexDirection: 'row', alignItems: 'center', justifyContent: 'center', alignSelf: 'flex-start', gap: SPACE[2], borderWidth: 1, borderColor: c.edge, borderRadius: ROUND['round-s'] },
  full: { backgroundColor: c.sun, borderColor: c.sun }, on: { backgroundColor: c.ink, borderColor: c.ink }, wide: { alignSelf: 'stretch' },
  alone: { padding: 0, paddingHorizontal: 0, paddingVertical: 0, borderColor: 'transparent', alignSelf: 'auto' }, off: { backgroundColor: 'transparent', borderColor: c.line }, offAlone: { backgroundColor: 'transparent', borderColor: 'transparent' },
  pressed: { opacity: 0.6 }, words: { flexShrink: 1, minWidth: 0, textAlign: 'center', lineHeight: 20 },
}));

type Props = { full?: boolean; on?: boolean; sign?: Sign; label?: string; size?: number; busy?: boolean; wide?: boolean; children?: string } & Omit<PressableProps, 'style' | 'children'>;
export function Button({ full, on, sign, label, size = SIZE.tap, busy, wide, children, disabled, onPress, ...rest }: Props) {
  const s = useStyles(), color = disabled ? s.c.soft : on ? s.c.ground : full ? s.c.onSun : s.c.ink;
  return (
    <Pressable role="button" aria-label={label} aria-pressed={on} aria-busy={busy || undefined} aria-disabled={busy || disabled || undefined} disabled={disabled} onPress={busy ? undefined : onPress} hitSlop={children ? undefined : 4}
      style={({ pressed }) => [s.one, wide && s.wide, !children && [s.alone, { width: size, height: size, minWidth: size, minHeight: size, borderRadius: size / 2 }], full && s.full, on && s.on, disabled && (children ? s.off : s.offAlone), pressed && !busy && s.pressed]} {...rest}>
      {busy ? <ActivityIndicator size="small" color={color} /> : sign ? <Icon name={sign} size={children ? 20 : Math.round(size * 0.55)} color={color} /> : null}
      {children ? <Text of="strong" style={[s.words, { color }]}>{children}</Text> : null}
    </Pressable>
  );
}
