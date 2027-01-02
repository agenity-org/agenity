// Switch: one of two to four things, all in sight. As the page's (web/src/parts).
//
//   label      what is chosen, for who does not see it
//   options    [{ id, label }]
//   value      the ID of the chosen one
//   onchange   (id)
//
// OnOff: on or off, with the switch of the system. In the colours of the look one sees the state also without colour.
import { Platform, Pressable, Switch as System, View } from 'react-native';
import { feel } from '../feel';
import { ROUND, SIZE, SPACE, styles, useLook } from '../theme';
import { Text } from './Text';

const useStyles = styles((c) => ({
  all: { flexDirection: 'row', borderWidth: 1, borderColor: c.edge, borderRadius: ROUND['round-s'], overflow: 'hidden' }, one: { flexGrow: 1, flexShrink: 1, flexBasis: 0, minHeight: SIZE.tap, paddingVertical: SPACE[1], paddingHorizontal: SPACE[2], alignItems: 'center', justifyContent: 'center' },
  next: { borderStartWidth: 1, borderStartColor: c.edge }, on: { backgroundColor: c.sun }, pressed: { backgroundColor: c.tint }, words: { textAlign: 'center' }, onWords: { color: c.onSun },
}));
export function Switch<T extends string | number>({ label, options, value, onchange }: { label: string; options: { id: T; label: string }[]; value: T; onchange(id: T): void }) {
  const s = useStyles();
  return (
    <View style={s.all} role="radiogroup" aria-label={label}>
      {options.map((o, i) => (
        <Pressable key={o.id} role="radio" aria-checked={o.id === value} style={({ pressed }) => [s.one, i > 0 && s.next, pressed && s.pressed, o.id === value && s.on]} onPress={() => { if (o.id !== value) { feel.tap(); onchange(o.id); } }}>
          <Text of="strong" style={[s.words, o.id === value && s.onWords]}>{o.label}</Text>
        </Pressable>
      ))}
    </View>
  );
}

export function OnOff({ label, value, onchange, disabled }: { label: string; value: boolean; onchange(on: boolean): void; disabled?: boolean }) {
  const c = useLook();
  return <System aria-label={label} value={value} onValueChange={onchange} disabled={disabled} trackColor={{ true: c.ink, false: c.edge }} ios_backgroundColor={c.edge} thumbColor={c.ground} {...(Platform.OS === 'web' ? { activeThumbColor: c.ground } : {})} />;
}
