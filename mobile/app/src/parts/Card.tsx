// Card: one thing by itself. With `onPress` the whole card opens it, and then it holds no buttons. As the page's (web/src/parts).
//
//   title     its name
//   ask       a question to this person: it stands on ink, so that nothing on the screen is louder
//   needs     it stands still until this person does something: a red border
//   onPress   opens it
//   actions   the buttons under it
import type { ReactNode } from 'react';
import { Pressable, View, type PressableProps } from 'react-native';
import { On, SIZE, SPACE, styles } from '../theme';
import { Text } from './Text';

const useStyles = styles((c) => ({
  card: { padding: SPACE[3], gap: SPACE[1], backgroundColor: c.ground, borderWidth: 1, borderColor: c.line },
  ask: { padding: SPACE[4], borderColor: c.ground }, needs: { borderWidth: SIZE.stroke, borderColor: c.red, padding: SPACE[3] - 1 }, pressed: { borderColor: c.ink },
  actions: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2], marginTop: SPACE[2] },
}));

type Props = { title?: string; ask?: boolean; needs?: boolean; actions?: ReactNode; children?: ReactNode } & Omit<PressableProps, 'style' | 'children'>;
export function Card({ title, ask, needs, actions, children, onPress, ...rest }: Props) {
  const s = useStyles(ask ? 'ink' : undefined);
  const inside = (
    <>
      {title ? <Text of={ask ? 'name' : 'strong'} role={onPress ? undefined : 'heading'}>{title}</Text> : null}
      {typeof children === 'string' ? <Text of={ask ? 'text' : 'small'} soft>{children}</Text> : children}
      {actions ? <View style={s.actions}>{actions}</View> : null}
    </>
  );
  const card = onPress
    ? <Pressable role="button" onPress={onPress} style={({ pressed }) => [s.card, ask && s.ask, needs && s.needs, pressed && s.pressed]} {...rest}>{inside}</Pressable>
    : <View role="article" testID={rest.testID} style={[s.card, ask && s.ask, needs && s.needs]}>{inside}</View>;
  return ask ? <On surface="ink">{card}</On> : card;
}
