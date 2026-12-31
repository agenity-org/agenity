// Sheet: what lies over the screen until the person closes it: a ticket, a choice, a question. It is the sheet of the
// system: one pulls it down, or taps the cross. It is a screen with an address, which gets SHEET as its options.
// As the page's (web/src/parts).
//
//   title     its name; the reader of the screen begins with it
//   kicker    a few words above the name: "Ticket 3, Story"
//   actions   the buttons at its foot, always in sight
//   onclose
//   scroll    what lies there in it comes into sight
import { useRouter } from 'expo-router';
import { useEffect, useRef, type ComponentRef, type ReactNode } from 'react';
import { Platform, ScrollView, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Text } from './Text';

const ABOVE = 60; // so much of what stands before it one sees too
export const SHEET = { presentation: 'formSheet' as const, headerShown: false, sheetGrabberVisible: true, sheetAllowedDetents: [0.6, 1], sheetExpandsWhenScrolledToEdge: true };

const useStyles = styles((c) => ({
  all: { flex: 1, backgroundColor: c.ground }, head: { flexDirection: 'row', alignItems: 'flex-start', gap: SPACE[3], paddingTop: SPACE[4], paddingBottom: SPACE[2], paddingStart: SIZE.side, paddingEnd: SPACE[2] },
  names: { flex: 1, gap: 2, paddingTop: SPACE[2] }, in: { paddingHorizontal: SIZE.side, paddingBottom: SPACE[5] },
  foot: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2], paddingHorizontal: SIZE.side, paddingTop: SPACE[3], borderTopWidth: 1, borderTopColor: c.line },
}));
export function Sheet({ title, kicker, actions, onclose, scroll = 0, children }: { title: string; kicker?: string; actions?: ReactNode; onclose?(): void; scroll?: number; children?: ReactNode }) {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const inside = useRef<ComponentRef<typeof ScrollView>>(null);
  useEffect(() => { inside.current?.scrollTo({ y: Math.max(0, scroll - ABOVE), animated: false }); }, [scroll]);
  const close = onclose ?? (() => { if (router.canGoBack()) router.back(); else router.replace('/'); });
  return (
    <View style={s.all} role={Platform.OS === 'web' ? 'dialog' : undefined} aria-label={title} aria-modal>
      <View style={s.head}>
        <View style={s.names}>{kicker ? <Text of="small" soft>{kicker}</Text> : null}<Text of="title" role="heading">{title}</Text></View>
        <Button sign="close" label={w.parts.close} onPress={close} />
      </View>
      <ScrollView ref={inside} contentContainerStyle={[s.in, !actions && { paddingBottom: edge.bottom + SPACE[5] }]}>{children}</ScrollView>
      {actions ? <View style={[s.foot, { paddingBottom: Math.max(edge.bottom, SPACE[4]) }]}>{actions}</View> : null}
    </View>
  );
}
