// Tap: something that one can do about the sentence above it, in words and as high as a finger needs. A Button would weigh more
// than the sentence.
//
//   busy   it is on its way
import { Pressable } from 'react-native';
import { SIZE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles(() => ({ tap: { minHeight: SIZE.tap, justifyContent: 'center' }, words: { textDecorationLine: 'underline' }, pressed: { opacity: 0.6 } }));
export function Tap({ busy, onPress, children }: { busy?: boolean; onPress(): void; children: string }) {
  const s = useStyles();
  return <Pressable role="button" aria-busy={busy || undefined} onPress={onPress} style={({ pressed }) => [s.tap, (pressed || busy) && s.pressed]}><Text of="small" style={s.words}>{children}</Text></Pressable>;
}
