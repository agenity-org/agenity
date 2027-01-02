// Answers: the form of an answer (docs/adr/0065): one of several, several, a number, a day, words, a yes that says what it does, or
// whether a ticket works. Agenity says which form it is, and a form gives exactly what it asks for. As the page's
// (web/src/components/inbox/Answers.svelte). A day is chosen with two buttons, and a file is given on the computer: the app has
// neither a calendar nor the files of the phone.
//
//   is        the item
//   typed     what they have begun to write, and onwrite
//   ongive    (given, the same in words, what they typed for it)
import { useState } from 'react';
import { Pressable, TextInput, View } from 'react-native';
import board from '../../../../web/src/words/board.js';
import { lang } from '../../../../web/src/words/lang.js';
import t from '../../../../web/src/words/inbox.js';
import steps from '../../../../web/src/words/steps.js';
import { feel } from '../feel';
import type { Given, Item } from '../inbox';
import { LETTER, ROUND, SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Icon } from './Icon';
import { SayBox } from './SayBox';
import { Text } from './Text';

const useStyles = styles((c) => ({
  form: { gap: SPACE[3], padding: SPACE[4], borderRadius: ROUND.round, backgroundColor: c.sunWash }, approval: { backgroundColor: c.warnWash }, task: { backgroundColor: c.seaWash },
  row: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: SPACE[2] }, choices: { gap: SPACE[2] }, tick: { flexDirection: 'row', alignItems: 'center', gap: SPACE[3], minHeight: SIZE.tap }, grow: { flex: 1 },
  box: { width: 24, height: 24, borderWidth: SIZE.stroke, borderColor: c.ink, borderRadius: 6, alignItems: 'center', justifyContent: 'center' }, ticked: { backgroundColor: c.ink },
  number: { ...LETTER.name, minWidth: 90, minHeight: SIZE.tap, paddingHorizontal: SPACE[3], textAlign: 'center', borderWidth: 1, borderColor: c.edge, borderRadius: ROUND['round-s'], backgroundColor: c.ground, color: c.ink }, day: { flexShrink: 1, minWidth: 120, textAlign: 'center' },
}));
const two = (n: number) => String(n).padStart(2, '0'), isoOf = (d: Date) => `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;

export function Answers({ is, typed, onwrite, ongive }: { is: Item; typed: string; onwrite(text: string): void; ongive(given: Given, says: string, typed?: string): void }) {
  const s = useStyles(), all = (is.choices ?? []).filter((c) => c.toLowerCase() !== t.youDecide.toLowerCase()), [some, setSome] = useState<string[]>([]), [opens, setOpens] = useState(false);
  const n = is.number, [number, setNumber] = useState(String(n?.is ?? 0)), at = number.trim() ? Number(number.replace(',', '.')) : NaN, fits = (x: number) => Math.min(n?.to ?? Infinity, Math.max(n?.from ?? -Infinity, x)), by = (step: number) => setNumber(String(Number(fits((Number.isFinite(at) ? at : n?.is ?? 0) + step * (n?.step || 1)).toFixed(6)))); // 0.1 + 0.2
  const [days, setDays] = useState(1), now = new Date(), date = new Date(now.getFullYear(), now.getMonth(), now.getDate() + days, 12), day = date.toLocaleDateString(lang, { weekday: 'long', day: 'numeric', month: 'long' });
  const one = (c: string, words = '') => ongive({ choices: [c], ...(words ? { text: words } : {}) }, words ? `${c}: ${words}` : c, words), said = (text: string) => ongive({ text: text.trim() }, text.trim(), text);
  const yours = is.kind === 'question' && is.form !== 'yes' ? <Button onPress={() => said(t.youDecide)}>{t.youDecide}</Button> : null;
  /** A no that says why, or what does not work: the agent reads it. */
  const because = (c: string, label: string) => (opens ? <SayBox value={typed} onwrite={onwrite} label={label} placeholder={label} onsend={(text) => one(c, text.trim())} testID="in-because" /> : null);
  const form = () => {
    switch (is.form) {
      case 'one': return <View style={s.choices}>{all.map((c) => <Button key={c} wide onPress={() => one(c)}>{c}</Button>)}{yours}</View>;
      case 'many': return (
        <>
          <View>{all.map((c) => { const on = some.includes(c); return <Pressable key={c} role="checkbox" aria-checked={on} onPress={() => { feel.tap(); setSome(on ? some.filter((o) => o !== c) : [...some, c]); }} style={s.tick}><View style={[s.box, on && s.ticked]}>{on ? <Icon name="check" size={18} color={s.c.ground} /> : null}</View><Text style={s.grow}>{c}</Text></Pressable>; })}</View>
          <View style={s.row}><Button full disabled={!some.length} onPress={() => { const chosen = all.filter((c) => some.includes(c)); ongive({ choices: chosen }, chosen.join(', ')); }}>{t.send}</Button>{yours}</View>
        </>
      );
      case 'number': return (
        <>
          <View style={s.row}>
            <Button label={t.less} disabled={at <= (n?.from ?? -Infinity)} onPress={() => by(-1)}>−</Button>
            <TextInput style={s.number} value={number} onChangeText={setNumber} inputMode="decimal" aria-label={t.form.number} maxLength={18} />
            <Button label={t.more} disabled={at >= (n?.to ?? Infinity)} onPress={() => by(1)}>+</Button>
            {n?.unit ? <Text>{n.unit}</Text> : null}
          </View>
          {n?.from !== undefined || n?.to !== undefined ? <Text of="small" soft>{t.range(n.from, n.to, n.unit)}</Text> : null}
          <View style={s.row}><Button full disabled={!(at === fits(at))} onPress={() => ongive({ number: at }, `${at}${n?.unit ? ` ${n.unit}` : ''}`)}>{t.send}</Button>{yours}</View>
        </>
      );
      case 'date': return (
        <>
          <View style={s.row}>
            <Button label={w.inbox.weekLess} disabled={days < 7} onPress={() => setDays(days - 7)}>−7</Button><Button label={w.inbox.dayLess} disabled={!days} onPress={() => setDays(days - 1)}>−1</Button>
            <Button label={w.inbox.dayMore} onPress={() => setDays(days + 1)}>+1</Button><Button label={w.inbox.weekMore} onPress={() => setDays(days + 7)}>+7</Button>
          </View>
          <Text of="strong" aria-live="polite">{day}</Text>
          <View style={s.row}><Button full onPress={() => ongive({ date: isoOf(date) }, day)}>{t.send}</Button>{yours}</View>
        </>
      );
      case 'file': return <Text>{w.inbox.fileThere}</Text>;
      case 'yes': return (
        <>
          <View style={s.row}>{(is.choices ?? []).map((c, i) => <Button key={c} full={!i && !(is.over === 'rule' && is.choices!.length > 2) && (is.over !== 'mcp' || /^yes\b/i.test(c))} onPress={() => one(c)}>{c}</Button>)}{is.run && is.choices?.[1] ? <Button aria-expanded={opens} onPress={() => setOpens(!opens)}>{steps.no}</Button> : null}</View>
          {is.run && is.choices?.[1] ? because(is.choices[1], steps.whyNot) : null}
          {is.lasts || is.kind !== 'news' ? <Text of="small" soft>{is.lasts || t.counts}</Text> : null}
        </>
      );
      case 'proof': return <><View style={s.row}><Button full onPress={() => one(all[0])}>{all[0]}</Button>{all[1] ? <Button aria-expanded={opens} onPress={() => setOpens(!opens)}>{all[1]}</Button> : null}</View>{all[1] ? because(all[1], board.whatNot) : null}</>;
      default: return <><SayBox value={typed} onwrite={onwrite} label={t.form.text} placeholder={t.mineHere} onsend={said} testID="in-own" />{yours}</>;
    }
  };
  const head = is.kind === 'news' ? t.ifYouWant : (t.form as Record<string, string>)[is.form] ?? t.form.text; // news can offer something, and nothing waits for it (docs/adr/0098)
  return <View style={[s.form, is.kind === 'approval' && s.approval, is.kind === 'task' && s.task]} role="group" aria-label={head} testID="in-form"><Text of="strong" role="heading">{head}</Text>{form()}</View>;
}
