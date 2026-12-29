// What an agent wrote, with its lists, tables, code and links. The text is only read (marked.lexer)
// and drawn piece by piece, as on the page.
import { marked, type Token, type Tokens } from 'marked';
import { memo, useMemo, type ReactNode } from 'react';
import { Linking, ScrollView, Text, View } from 'react-native';
import { MONO, styles } from '../theme';

const web = (to?: string) => (/^(https?:\/\/|mailto:)[^\s]+$/i.test(to || '') ? to! : '');
const open = (to: string) => () => { Linking.openURL(to).catch(() => {}); };

const useStyles = styles((c) => ({
  text: { color: c.text, fontSize: 16, lineHeight: 23 },
  block: { marginBottom: 10 },
  head: { fontWeight: '700', marginTop: 6 }, big: { fontSize: 18, lineHeight: 25 },
  strong: { fontWeight: '700' }, em: { fontStyle: 'italic' }, del: { textDecorationLine: 'line-through' },
  code: { fontFamily: MONO, fontSize: 14, backgroundColor: c.chip },
  pre: { backgroundColor: c.card2, borderColor: c.line, borderWidth: 1, borderRadius: 12, flexGrow: 0 }, preIn: { padding: 12 },
  preText: { fontFamily: MONO, fontSize: 13, lineHeight: 19, color: c.text },
  link: { color: c.link, textDecorationLine: 'underline' },
  quote: { borderLeftWidth: 3, borderLeftColor: c.line2, paddingLeft: 12 },
  item: { flexDirection: 'row', marginBottom: 4 }, dot: { color: c.quiet, fontSize: 16, lineHeight: 23, minWidth: 20, paddingRight: 6 }, inItem: { flex: 1 },
  rule: { height: 1, backgroundColor: c.line, marginVertical: 12 },
  row: { flexDirection: 'row', borderBottomWidth: 1, borderBottomColor: c.line },
  cell: { width: 150, paddingVertical: 7, paddingRight: 12 }, th: { fontWeight: '600', color: c.quiet },
}));

export const Words = memo(function Words({ text, repo = '' }: { text: string; repo?: string }) {
  const s = useStyles();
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
      case 'em': return <Text key={i} style={s.em}>{inline(inside)}</Text>;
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
      case 'heading': return <Text key={i} role="heading" style={[s.text, gap, s.head, (t as Tokens.Heading).depth < 3 && s.big]}>{inline(inside)}</Text>;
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
