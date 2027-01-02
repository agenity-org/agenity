// Panel: one answer on Home with its picture. Its question is small, the answer itself strong. As the page's (web/src/components/home).
//
//   title   the question
//   state   the answer in two or three words
//   tone    good | late | bad: how that is, '' for neither
import type { ReactNode } from 'react';
import { View } from 'react-native';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles((c) => ({
  panel: { marginHorizontal: SIZE.side, marginTop: SPACE[3], padding: SPACE[3], gap: SPACE[2], borderRadius: ROUND.round, backgroundColor: c.tint },
  good: { color: c.good }, late: { color: c.warn }, bad: { color: c.red },
}));
export type Tone = 'good' | 'late' | 'bad' | '';
export function Panel({ title, state, tone = '', children, testID }: { title: string; state?: string; tone?: Tone; children?: ReactNode; testID?: string }) {
  const s = useStyles();
  return (
    <View style={s.panel} testID={testID} role="region" aria-label={title}>
      <View><Text of="small" soft role="heading">{title}</Text>{state ? <Text of="name" style={tone && s[tone]}>{state}</Text> : null}</View>
      {children}
    </View>
  );
}
