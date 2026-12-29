// The round sign of an agent, the same as on the page: the wave for Agenity itself, the first
// letter of the project for its lead, that of the name for the others.
import { Text, View } from 'react-native';
import { useLook } from '../theme';
import { Icon } from './Icon';

function bucket(name: string) { // as web/src/lib/agentIdentity.js
  let h = 0x811c9dc5;
  for (let i = 0; i < name.length; i++) { h ^= name.charCodeAt(i); h = Math.imul(h, 0x01000193); }
  return (h >>> 0) % 8;
}
type Who = { name: string; team?: string; lead?: boolean; itself?: boolean };
export function Face({ of, size = 48 }: { of: Who; size?: number }) {
  const c = useLook();
  const round = { width: size, height: size, borderRadius: size / 2, alignItems: 'center', justifyContent: 'center' } as const;
  if (of.itself) return <View style={[round, { backgroundColor: c.blue }]} aria-hidden><Icon name="wave" size={size * 0.55} color={c.onBlue} /></View>;
  const name = (of.lead ? of.team : of.name) || '?';
  const color = c.faces[bucket(name)];
  return (
    <View style={[round, { backgroundColor: color + (c.dark ? '2e' : '1f') }, of.lead ? { borderWidth: 2, borderColor: color + 'bf' } : null]} aria-hidden>
      <Text allowFontScaling={false} style={{ color, fontSize: size * 0.42, fontWeight: '700' }}>{name[0].toUpperCase()}</Text>
    </View>
  );
}
