// Text: everything one reads, in the letters of the look. It follows the size that the person has set in the phone;
// headings stop earlier, as the large titles of iOS do.
import { Text as Plain, type TextProps } from 'react-native';
import { FONT, LETTER, useLook } from '../theme';

const HEADS = { name: true, title: true, display: true } as Record<string, true | undefined>;
export const HEAD_MOST = 1.7;

/** of: its size and weight. soft: what one reads second. */
export function Text({ of = 'text', soft, style, ...rest }: { of?: keyof typeof LETTER; soft?: boolean } & TextProps) {
  const c = useLook();
  return <Plain maxFontSizeMultiplier={HEADS[of] ? HEAD_MOST : undefined} style={[LETTER[of], { color: soft ? c.soft : c.ink }, style]} {...rest} />;
}
/** Strong words inside of a Text. */
export const B = ({ style, ...rest }: TextProps) => <Plain style={[{ fontFamily: FONT.strong }, style]} {...rest} />;
