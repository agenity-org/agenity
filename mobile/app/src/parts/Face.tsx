// The sign of who it is, as on the page (web/src/parts/Avatar.svelte): an agent is a square with the first letter of its name in a
// colour that only its name decides, a person is round, and Agenity itself has the wave. The name always stands beside it in words.
import { View } from 'react-native';
import { fnv1a } from '../../../../web/src/lib/agentIdentity.js';
import { SIZE, styles } from '../theme';
import { Icon } from './Icon';
import { Text } from './Text';

const useStyles = styles((c) => ({ all: { alignItems: 'center', justifyContent: 'center', backgroundColor: c.tint }, sun: { backgroundColor: c.sun } }));
type Who = { name: string; itself?: boolean; person?: boolean };
/** person: one of the people, '' as the name when nobody has said theirs. */
export function Face({ of, size = SIZE.tap }: { of: Who; size?: number }) {
  const s = useStyles(), names = of.name.trim().split(/\s+/).filter(Boolean), letters = of.person ? [...new Set([names[0], names.at(-1)])].map((name) => [...(name ?? '')][0] ?? '').join('') : [...(names[0] ?? '?')][0];
  return (
    <View style={[s.all, { width: size, height: size, borderRadius: of.person ? size / 2 : size * 0.24 }, (of.itself || of.person) && s.sun]} aria-hidden>
      {of.itself ? <Icon name="wave" size={size * 0.55} color={s.c.onSun} /> : of.person && !letters ? <Icon name="person" size={size * 0.55} color={s.c.onSun} />
        : <Text of="name" allowFontScaling={false} style={{ fontSize: size * (letters.length > 1 ? 0.36 : 0.42), lineHeight: size * 0.56, color: of.person ? s.c.onSun : s.c.names[fnv1a(of.name) % s.c.names.length] }}>{letters.toUpperCase()}</Text>}
    </View>
  );
}
