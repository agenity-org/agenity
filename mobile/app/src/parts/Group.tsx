// Group: things that belong together on a screen, under their name.
//
//   title   its name
//   foot    what one has to know about them, in one or two sentences
//   within  it stands in a sheet, which has a margin itself
//   top     it is the first on its screen: nothing above it that it has to stand apart from
import type { ReactNode } from 'react';
import { View } from 'react-native';
import { SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles(() => ({ all: { marginTop: SPACE[5], marginHorizontal: SIZE.side }, title: { marginBottom: SPACE[2] }, foot: { marginTop: SPACE[2] }, within: { marginHorizontal: 0 }, top: { marginTop: SPACE[1] } }));
export function Group({ title, foot, within, top, children }: { title?: string; foot?: string; within?: boolean; top?: boolean; children?: ReactNode }) {
  const s = useStyles();
  return <View style={[s.all, within && s.within, top && s.top]}>{title ? <Text of="title" role="heading" style={s.title}>{title}</Text> : null}{children}{foot ? <Text of="small" soft style={s.foot}>{foot}</Text> : null}</View>;
}
