// Part: a part of a place with its heading, and beside it how much there is of it. lead: a sign before it.
import type { ReactNode } from 'react';
import { View } from 'react-native';
import { SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles(() => ({
  part: { marginTop: SPACE[5], marginHorizontal: SIZE.side, gap: SPACE[2] }, title: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'baseline', columnGap: SPACE[2] },
}));
export function Part({ title, count, lead, children, testID }: { title?: string; count?: number | string; lead?: ReactNode; children?: ReactNode; testID?: string }) {
  const s = useStyles();
  return <View style={s.part} testID={testID}>{title ? <View style={s.title}>{lead}<Text of="name" role="heading">{title}</Text>{count ? <Text of="small" soft>{count}</Text> : null}</View> : null}{children}</View>;
}
