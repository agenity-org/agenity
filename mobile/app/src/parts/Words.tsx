// What an agent wrote, with its lists, tables, code and links. The text is only read (marked.lexer)
// and drawn piece by piece, as on the page.
import { marked, type Token, type Tokens } from 'marked';
import { memo, useMemo, type ReactNode } from 'react';
import { Linking, ScrollView, Text, View } from 'react-native';
import { FONT, LETTER, MONO, SPACE, styles } from '../theme';
import { HEAD_MOST } from './Text';

const web = (to?: string) => (/^(https?:\/\/|mailto:)[^\s]+$/i.test(to || '') ? to! : '');
const open = (to: string) => () => { Linking.openURL(to).catch(() => {}); };

const useStyles = styles((c) => ({
  text: { ...LETTER.text, color: c.ink }, block: { marginBottom: SPACE[2] + 2 },
  head: { ...LETTER.name, lineHeight: LETTER.text.lineHeight, marginTop: SPACE[1] + 2 }, big: { ...LETTER.title },
  strong: { fontFamily: FONT.strong }, del: { textDecorationLine: 'line-through' }, // Archivo lies in the app upright only, so what is stressed is strong
  code: { fontFamily: MONO, fontSize: LETTER.small.fontSize, backgroundColor: c.tint },
  pre: { backgroundColor: c.tint, borderColor: c.line, borderWidth: 1, flexGrow: 0 }, preIn: { padding: SPACE[3] },
  preText: { fontFamily: MONO, fontSize: LETTER.tiny.fontSize, lineHeight: LETTER.tiny.lineHeight, color: c.ink },
  link: { textDecorationLine: 'underline' },
  quote: { borderStartWidth: 3, borderStartColor: c.edge, paddingStart: SPACE[3] },
  item: { flexDirection: 'row', marginBottom: SPACE[1] }, dot: { ...LETTER.text, color: c.soft, minWidth: 20, paddingEnd: 6 }, inItem: { flex: 1 },
  rule: { height: 1, backgroundColor: c.line, marginVertical: SPACE[3] },
  row: { flexDirection: 'row', borderBottomWidth: 1, borderBottomColor: c.line },
  cell: { width: 150, paddingVertical: SPACE[2], paddingEnd: SPACE[3] }, th: { fontFamily: FONT.strong, color: c.soft },
}));

export const Words = memo(function Words({ text, repo = '', big }: { text: string; repo?: string; big?: boolean }) {
  const own = useStyles(), s = big ? { ...own, text: { ...LETTER.name, color: own.c.ink } } : own; // big: a question
  const parts = useMemo<Token[]>(() => { try { return marked.lexer(text, { gfm: true, breaks: true }); } catch { return [{ type: 'text', raw: text, text } as Token]; } }, [text]);
  const tickets = /^https?:\/\/[^\s"'<>`\\]+$/.test(repo.replace(/\/+$/, '')) ? repo.replace(/\/+$/, '') : '';

  /** A plain text, in which the numbers of tickets are links. */
  const plain = (t: string): ReactNode => {
    if (!tickets || !t.includes('#')) return t;
    return t.split(/((?:^|[^\w&/])#\d+\b)/).map((piece, i) => {
      const is = piece.match(/^([^#]?)#(\d+)$/);
      return is ? <Text key={i}>{is[1]}<Text style={s.link} role="link" onPress={open(`${tickets}/issues/${is[2]}`)}>#{is[2]}</Text></Text> : piece;
    });
  };
  const inline = (list?: Token[]): ReactNode => (list ?? []).map((t, i) => {
    const inside = (t as Tokens.Generic).tokens;
    switch (t.type) {
      case 'strong': return <Text key={i} style={s.strong}>{inline(inside)}</Text>;
      case 'em': return <Text key={i} style={s.strong}>{inline(inside)}</Text>;
      case 'del': return <Text key={i} style={s.del}>{inline(inside)}</Text>;
      case 'codespan': return <Text key={i} style={s.code}>{` ${(t as Tokens.Codespan).text} `}</Text>;
      case 'br': return '\n';
      case 'link': case 'image': {
        const to = web((t as Tokens.Link).href), shown = inside?.length ? inline(inside) : (t as Tokens.Link).text;
        return to ? <Text key={i} style={s.link} role="link" onPress={open(to)}>{shown}</Text> : <Text key={i}>{shown}</Text>;
      }
      case 'checkbox': return (t as any).checked ? '☑ ' : '☐ ';
      default: return <Text key={i}>{inside?.length ? inline(inside) : plain((t as Tokens.Text).text ?? t.raw)}</Text>;
    }
  });
  const block = (all: Token[]): ReactNode => all.filter((t) => t.type !== 'space' && t.type !== 'def').map((t, i, list) => {
    const gap = i < list.length - 1 ? s.block : null;
    const inside = (t as Tokens.Generic).tokens;
    switch (t.type) {
      case 'heading': return <Text key={i} role="heading" maxFontSizeMultiplier={HEAD_MOST} style={[s.text, gap, s.head, (t as Tokens.Heading).depth < 3 && s.big]}>{inline(inside)}</Text>;
      case 'code': return <ScrollView key={i} horizontal style={[s.pre, gap]} contentContainerStyle={s.preIn}><Text selectable style={s.preText}>{(t as Tokens.Code).text}</Text></ScrollView>;
      case 'blockquote': return <View key={i} style={[s.quote, gap]}>{block(inside!)}</View>;
      case 'hr': return <View key={i} style={s.rule} />;
      case 'list': return (
        <View key={i} style={gap}>
          {(t as Tokens.List).items.map((item, n) => (
            <View key={n} style={s.item}>
              <Text style={s.dot}>{(t as Tokens.List).ordered ? `${(Number((t as Tokens.List).start) || 1) + n}.` : item.task ? (item.checked ? '☑' : '☐') : '•'}</Text>
              <View style={s.inItem}>{block(item.tokens.filter((x) => (x.type as string) !== 'checkbox'))}</View>
            </View>
          ))}
        </View>
      );
      case 'table': return (
        <ScrollView key={i} horizontal style={gap}>
          <View>
            <View style={s.row}>{(t as Tokens.Table).header.map((cell, n) => <Text key={n} style={[s.text, s.cell, s.th]}>{inline(cell.tokens)}</Text>)}</View>
            {(t as Tokens.Table).rows.map((row, r) => <View key={r} style={s.row}>{row.map((cell, n) => <Text key={n} style={[s.text, s.cell]}>{inline(cell.tokens)}</Text>)}</View>)}
          </View>
        </ScrollView>
      );
      default: return <Text key={i} style={[s.text, t.type === 'paragraph' && gap]}>{inside?.length ? inline(inside) : plain((t as Tokens.Text).text ?? t.raw)}</Text>;
    }
  });
  return <View>{block(parts)}</View>;
});
