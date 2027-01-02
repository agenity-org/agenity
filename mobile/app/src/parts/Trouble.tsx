// Trouble: something could not be done or shown. It says what, why in the words of whoever refused, and offers to try again.
// What the app knew before stays beside it. As the page's (web/src/parts).
//
//   title     what did not work: "Your chats could not be shown"
//   why       the reason
//   onagain   tries again; while its promise runs, the button says so
//             Neither stands there where a line above says already that there is no way to Agenity (LineNote.tsx)
//   actions   what else helps
import { useState, type ReactNode } from 'react';
import { View } from 'react-native';
import { ROUND, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { useTold } from './LineNote';
import { Text } from './Text';

const useStyles = styles((c) => ({
  all: { gap: SPACE[2], paddingVertical: SPACE[3], paddingHorizontal: SPACE[4], borderStartWidth: 6, borderStartColor: c.red, borderRadius: ROUND['round-s'], backgroundColor: c.tint },
  actions: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2], marginTop: SPACE[1] },
}));
export function Trouble({ title, actions, ...more }: { title: string; why?: string; onagain?(): unknown; actions?: ReactNode }) {
  const s = useStyles(), { why, onagain } = useTold() ? {} : more, [tries, setTries] = useState(false);
  const again = async () => { setTries(true); try { await onagain!(); } finally { setTries(false); } };
  return (
    <View style={s.all} role="alert">
      <Text of="name" role="heading">{title}</Text>
      {why ? <Text soft>{why}</Text> : null}
      {onagain || actions ? <View style={s.actions}>{onagain ? <Button busy={tries} onPress={again}>{tries ? w.parts.trying : w.parts.tryAgain}</Button> : null}{actions}</View> : null}
    </View>
  );
}
