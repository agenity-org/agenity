// HowItGoes: what comes into the chat, what into the Inbox and what nowhere: one rule in three steps, and the cases that it was
// tried on. The words are the page's (web/src/components/inbox/How.svelte).
import { View } from 'react-native';
import t from '../../../../web/src/words/inbox.js';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { MessageSign } from './MessageSign';
import { B, Text } from './Text';

const useStyles = styles((c) => ({
  all: { margin: SIZE.side, marginTop: SPACE[3], gap: SPACE[2] }, step: { gap: 2, padding: SPACE[3], borderRadius: ROUND.round, backgroundColor: c.tint },
  one: { flexDirection: 'row', gap: SPACE[3], paddingVertical: SPACE[2], borderTopWidth: 1, borderTopColor: c.line }, sign: { width: 32 }, words: { flex: 1, gap: 2 }, list: { marginTop: SPACE[3] },
}));
export function HowItGoes() {
  const s = useStyles(), how = t.how, places = how.places as Record<string, string>;
  return (
    <View style={s.all} testID="in-how">
      {[how.first, how.second, how.third].map((one) => <View key={one.of} style={s.step}><Text of="small" soft>{one.of}</Text><Text of="strong">{one.asks}</Text><Text of="small"><B>{one.then}</B>{` ${one.why}`}</Text></View>)}
      <View role="list" style={s.list}>
        {how.examples.map((e) => <View key={e.what} role="listitem" style={s.one}><View style={s.sign}>{e.kind ? <MessageSign kind={e.kind} /> : null}</View><View style={s.words}><Text>{e.what}</Text><Text of="small" soft><B>{places[e.at]}</B>{` · ${e.why}`}</Text></View></View>)}
      </View>
    </View>
  );
}
