// The colours of the page, for both looks of the phone.
import { useMemo } from 'react';
import { Platform, StyleSheet, useColorScheme, type ImageStyle, type TextStyle, type ViewStyle } from 'react-native';

const light = {
  dark: false, ground: '#eef1f6', card: '#ffffff', card2: '#f5f7fb', chip: '#eef1f6', line: '#e2e7ef', line2: '#cdd5e1',
  text: '#1b2330', quiet: '#51607a', blue: '#2a63e0', onBlue: '#ffffff', link: '#2459cc', mine: '#dce7fd',
  ok: '#146c49', warn: '#7d5408', bad: '#b42828', bar: '#2a63e0', done: '#1f9d6b',
  faces: ['#8a5600', '#0a6896', '#0a6b4c', '#6a5f00', '#1d5ba6', '#a8380f', '#8f3a6b', '#565656'],
};
export type Look = typeof light;
const dark: Look = {
  dark: true, ground: '#0c0e12', card: '#14171d', card2: '#181c23', chip: '#1d222b', line: '#242a33', line2: '#333b47',
  text: '#eef1f5', quiet: '#a7b0bd', blue: '#6ea8fe', onBlue: '#06121f', link: '#6ea8fe', mine: '#23385c',
  ok: '#5cd6a0', warn: '#f0c060', bad: '#ff7a7a', bar: '#6ea8fe', done: '#5cd6a0',
  faces: ['#e69f00', '#56b4e9', '#2fbf8f', '#f0e442', '#4f9dd9', '#e8694a', '#cc79a7', '#9a9a9a'],
};
export const useLook = (): Look => (useColorScheme() === 'dark' ? dark : light);

type Styles<T> = { [K in keyof T]: ViewStyle | TextStyle | ImageStyle };
/** The styles of a part, made anew only when the look changes. */
export function styles<T extends Styles<T>>(make: (c: Look) => T) {
  const made = new Map<Look, T>();
  return (): T & { c: Look } => {
    const c = useLook();
    return useMemo(() => {
      if (!made.has(c)) made.set(c, StyleSheet.create(make(c)));
      return { ...made.get(c)!, c };
    }, [c]);
  };
}
export const MONO = Platform.select({ ios: 'Menlo', android: 'monospace', default: 'ui-monospace, Menlo, monospace' });
