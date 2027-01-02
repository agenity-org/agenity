// Row: one thing of a list (it stands in Rows). With `onPress` the row opens the thing; what can be done with it besides
// stands in `tail` or under it in `children`, never inside of what opens it. As the page's (web/src/parts).
//
//   title     its name
//   more      what one reads second
//   clip      `more` stays one line
//   onPress   opens it
//   danger    it cannot be taken back
//   lead      what stands before it: a face
//   tail      what stands behind it: words, a number, a switch. Where there is no room it goes below
//   beside    it is a number and stays behind the name, however long that is
import { Children, createContext, useContext, type ReactNode } from 'react';
import { Pressable, View, type PressableProps } from 'react-native';
import { SPACE, styles } from '../theme';
import { Icon } from './Icon';
import { Text } from './Text';

const useStyles = styles((c) => ({
  row: { paddingVertical: SPACE[1] }, line: { borderTopWidth: 1, borderTopColor: c.line }, pressed: { backgroundColor: c.tint },
  body: { flexGrow: 1, minHeight: 52, paddingVertical: SPACE[2], flexDirection: 'row', alignItems: 'center', gap: SPACE[3] },
  words: { flexGrow: 1, flexShrink: 1, flexBasis: 0, minWidth: 0, flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', columnGap: SPACE[3], rowGap: 2 },
  beside: { flexWrap: 'nowrap' },
  name: { flexShrink: 1, minWidth: 0, maxWidth: '100%', gap: 2 }, tail: { flexShrink: 1, minWidth: 0, maxWidth: '100%' }, under: { paddingBottom: SPACE[2] },
}));

const First = createContext<boolean | null>(null); // null: it stands in no Rows, and whoever holds it draws the lines
/** A list of Row. label says of what, where no heading stands above it. */
export function Rows({ label, children }: { label?: string; children: ReactNode }) {
  return <View role="list" aria-label={label}>{Children.toArray(children).map((one, i) => <First.Provider key={i} value={!i}>{one}</First.Provider>)}</View>;
}

type Props = { title: string; more?: string; clip?: boolean; danger?: boolean; lead?: ReactNode; tail?: ReactNode; beside?: boolean; children?: ReactNode } & Omit<PressableProps, 'style' | 'children'>;
export function Row({ title, more, clip, danger, lead, tail, beside, children, onPress, ...rest }: Props) {
  const s = useStyles(), first = useContext(First);
  const inside = (
    <>
      {lead}
      <View style={[s.words, beside && s.beside]}>
        <View style={s.name}><Text of="strong" style={danger && { color: s.c.red }}>{title}</Text>{more ? <Text of="small" soft numberOfLines={clip ? 1 : undefined}>{more}</Text> : null}</View>
        {typeof tail === 'string' ? <Text soft style={s.tail}>{tail}</Text> : tail}
      </View>
      {onPress && !danger && !rest.role ? <Icon name="next" size={18} color={s.c.soft} /> : null}
    </>
  );
  return (
    <View role={first === null ? undefined : 'listitem'} style={[s.row, first === false && s.line]}>
      {onPress ? <Pressable role="button" onPress={onPress} style={({ pressed }) => [s.body, pressed && s.pressed]} {...rest}>{inside}</Pressable> : <View style={s.body} testID={rest.testID}>{inside}</View>}
      {children ? <View style={s.under}>{children}</View> : null}
    </View>
  );
}
