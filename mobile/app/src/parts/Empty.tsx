// Empty: there is nothing here, and that is no fault. It says in one sentence why, or what is missing, and at most one
// button leads on. Never a made-up number in its place. As the page's (web/src/parts).
//
//   title      what there is not: "No tickets yet"
//   children   why, or what comes here
//   action     the button
import type { ReactNode } from 'react';
import { View } from 'react-native';
import { ROUND, SPACE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles((c) => ({ all: { gap: SPACE[2], padding: SPACE[4], borderRadius: ROUND.round, backgroundColor: c.tint }, action: { marginTop: SPACE[1] } }));
export function Empty({ title, children, action }: { title: string; children?: string; action?: ReactNode }) {
  const s = useStyles();
  return <View style={s.all}><Text of="name" role="heading">{title}</Text>{children ? <Text soft>{children}</Text> : null}{action ? <View style={s.action}>{action}</View> : null}</View>;
}
