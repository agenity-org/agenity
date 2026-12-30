// One quiet line while there is no way to Agenity. A line that comes back at once is not worth a word.
import { View } from 'react-native';
import { state, useApp, wake } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Text } from './Text';

const useStyles = styles((c) => ({ all: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', columnGap: SPACE[3], rowGap: SPACE[2], paddingHorizontal: SIZE.side, paddingVertical: SPACE[2], backgroundColor: c.tint }, words: { flexShrink: 1 } }));
export function LineNote() {
  const s = useStyles(), line = useApp((a) => a.line);
  if (line.state === 'up' || (line.state === 'calling' && state().chats)) return null;
  return (
    <View style={s.all}>
      <Text of="small" role="status" style={s.words}>{line.state === 'calling' ? w.line.looks : line.why}</Text>
      {line.state === 'away' ? <Button onPress={wake}>{w.parts.tryAgain}</Button> : null}
    </View>
  );
}
