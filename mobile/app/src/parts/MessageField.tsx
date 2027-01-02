// MessageField: at the foot of a place one can say what one wants (docs/adr/0064, 0089). At its beginning stands with whom one
// speaks: Agenity itself, or one of the agents. What one sends leads into the conversation, and what was begun goes on there.
// The wave in it is the live conversation with Agenity. As the page's (web/src/frame/Field.svelte).
//
//   low   so much stands free below it
import { useRouter } from 'expo-router';
import { useRef } from 'react';
import { Pressable, View } from 'react-native';
import frame from '../../../../web/src/words/frame.js';
import { feel } from '../feel';
import { chatOf, itself, send, titleOf, useApp } from '../store';
import { SPACE, styles } from '../theme';
import { talkWith } from '../voice/talk';
import { w } from '../words';
import { useDraft, useWhom } from '../written';
import { Button } from './Button';
import { Icon } from './Icon';
import { SayBox, type Field } from './SayBox';
import { Text } from './Text';

const useStyles = styles((c) => ({
  all: { flexDirection: 'row', alignItems: 'flex-end', gap: 6, paddingHorizontal: SPACE[2], paddingTop: SPACE[1], backgroundColor: c.ground }, box: { flex: 1, minWidth: 0 },
  whom: { minHeight: 52, maxWidth: '36%', flexDirection: 'row', alignItems: 'center', gap: SPACE[1], paddingStart: SPACE[3], paddingEnd: SPACE[2], borderWidth: 1, borderColor: c.line, borderRadius: 26, backgroundColor: c.tint }, name: { flexShrink: 1 }, pressed: { opacity: 0.6 },
}));
export function MessageField({ low }: { low: number }) {
  const s = useStyles(), router = useRouter(), name = useWhom(), chat = useApp((a) => chatOf(a.chats, name)), above = useApp((a) => itself(a.chats)?.name), [text, write] = useDraft(name), field = useRef<Field>(null);
  if (!chat) return <View style={{ height: low }} />; // there is nobody to speak with yet
  const title = chat.itself ? frame.agenity : titleOf(chat);
  const go = (body: string) => { feel.tap(); send(name, body).catch(() => feel.wrong()); router.push({ pathname: '/chat/[name]', params: { name } }); };
  return (
    <View style={[s.all, { paddingBottom: low }]} role="region" aria-label={frame.sayTo(title)} testID="field">
      <Pressable role="button" aria-label={frame.whom(title)} testID="field-whom" onPress={() => router.push('/whom')} style={({ pressed }) => [s.whom, pressed && s.pressed]}><Text of="strong" numberOfLines={1} style={s.name}>{title}</Text><Icon name="down" size={16} color={s.c.ink} /></Pressable>
      <View style={s.box}>
        <SayBox element={field} value={text} onwrite={write} onsend={go} label={frame.sayTo(title)} placeholder={frame.sayShort} testID="field-box"
          voice={above ? <Button full sign="wave" label={w.head.talk} onPress={() => { talkWith(above, true); router.push('/live'); }} /> : undefined} />
      </View>
    </View>
  );
}
