// SayBox: the box to write in, and to speak where `voice` brings the button for it. It grows with the text. On a phone the
// keyboard's own key begins a new line, and the button sends. As the page's (web/src/parts).
//
//   value, onwrite   the text
//   label            to whom or for what, for who does not see it
//   placeholder
//   onsend           (text): the box is empty again after it
//   voice            the button to speak with
//   element          the field itself
//   testID
import type { ComponentRef, ReactNode, Ref } from 'react';
import { Platform, TextInput, View } from 'react-native';
import { LETTER, SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';

const useStyles = styles((c) => ({
  box: { flexDirection: 'row', alignItems: 'flex-end', gap: 2, borderWidth: SIZE.stroke, borderColor: c.ink, borderRadius: 27, backgroundColor: c.ground, padding: 3, paddingStart: SPACE[4] },
  field: { ...LETTER.text, flex: 1, minHeight: SIZE.tap, maxHeight: 200, paddingVertical: 10, color: c.ink, textAlignVertical: 'center' },
}));
export type Field = ComponentRef<typeof TextInput>;
export function SayBox({ value, onwrite, label, placeholder, onsend, voice, element, testID = 'chat-box' }: { value: string; onwrite(text: string): void; label: string; placeholder?: string; onsend(text: string): void; voice?: ReactNode; element?: Ref<Field>; testID?: string }) {
  const s = useStyles();
  return (
    <View style={s.box}>
      <TextInput ref={element} style={[s.field, Platform.OS === 'web' && ({ outlineStyle: 'none' } as object)]} value={value} onChangeText={onwrite} multiline {...(Platform.OS === 'web' ? { rows: 1 } : {})}
        placeholder={placeholder} placeholderTextColor={s.c.soft} cursorColor={s.c.ink} selectionColor={s.c.sea} aria-label={label} testID={testID} />
      <Button sign="send" label={w.parts.send} disabled={!value.trim()} onPress={() => { const text = value; onwrite(''); onsend(text); }} />
      {voice}
    </View>
  );
}
