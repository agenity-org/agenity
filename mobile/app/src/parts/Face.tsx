// The round sign of an agent, as on the page: the wave for Agenity itself, the first letter of the project for its lead, that of the
// name for the others. It is filled with the sun while the agent works. The name and the state always stand beside it in words.
import { View } from 'react-native';
import { SIZE, styles } from '../theme';
import { Icon } from './Icon';
import { Text } from './Text';

const useStyles = styles((c) => ({ all: { alignItems: 'center', justifyContent: 'center', borderWidth: SIZE.stroke, borderColor: c.ink, backgroundColor: c.tint }, sun: { backgroundColor: c.sun }, itself: { borderColor: c.sun } }));
type Who = { name: string; team?: string; lead?: boolean; itself?: boolean; state?: string };
export function Face({ of, size = SIZE.tap }: { of: Who; size?: number }) {
  const s = useStyles(), works = of.state === 'works', name = (of.lead ? of.team : of.name) || '?';
  return (
    <View style={[s.all, { width: size, height: size, borderRadius: size / 2 }, (works || of.itself) && s.sun, of.itself && !works && s.itself]} aria-hidden>
      {of.itself ? <Icon name="wave" size={size * 0.55} color={s.c.onSun} /> : <Text of="name" allowFontScaling={false} style={[{ fontSize: size * 0.4, lineHeight: size * 0.5 }, works && { color: s.c.onSun }]}>{[...name][0].toUpperCase()}</Text>}
    </View>
  );
}
