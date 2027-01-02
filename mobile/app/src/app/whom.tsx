// With whom the field at the foot of the places speaks: Agenity itself first, then the agents, project by project.
import { useRouter } from 'expo-router';
import { Pressable, View } from 'react-native';
import frame from '../../../../web/src/words/frame.js';
import { Face } from '../parts/Face';
import { Icon } from '../parts/Icon';
import { Sheet } from '../parts/Sheet';
import { Text } from '../parts/Text';
import { feel } from '../feel';
import { titleOf, useApp, type Chat } from '../store';
import { ROUND, SPACE, styles } from '../theme';
import home from '../words/home.js';
import { speakWith, useWhom } from '../written';

const useStyles = styles((c) => ({ one: { minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: SPACE[3], paddingVertical: SPACE[2], paddingHorizontal: 10, borderRadius: ROUND.round }, on: { backgroundColor: c.tint }, names: { flex: 1 } }));
export default function Whom() {
  const s = useStyles(), router = useRouter(), chats = useApp((a) => a.chats) ?? [], now = useWhom();
  const all = [...chats].sort((a, b) => Number(!!b.itself) - Number(!!a.itself) || a.team.localeCompare(b.team) || Number(!!b.lead) - Number(!!a.lead));
  const one = (c: Chat) => (
    <Pressable key={c.name} role="radio" aria-checked={c.name === now} testID="whom" onPress={() => { feel.tap(); speakWith(c.name); if (router.canGoBack()) router.back(); else router.replace('/home'); }} style={({ pressed }) => [s.one, (c.name === now || pressed) && s.on]}>
      <Face of={c} size={32} /><View style={s.names}><Text of="strong">{c.itself ? frame.agenity : titleOf(c)}</Text><Text of="small" soft>{c.itself ? frame.knowsAll : home.called(c.team)}</Text></View>{c.name === now ? <Icon name="check" size={20} color={s.c.ink} /> : null}
    </Pressable>
  );
  return <Sheet title={frame.chooseWhom}><View role="radiogroup" aria-label={frame.chooseWhom}>{all.map(one)}</View></Sheet>;
}
