// For the tests of the screens in a browser: the same three files.
import { useFonts } from 'expo-font';
import { FONT } from './theme';

/** Whether the letters are there. */
export const useLetters = () => useFonts({
  [FONT.text]: require('../assets/fonts/Archivo-Regular.ttf'),
  [FONT.strong]: require('../assets/fonts/Archivo-SemiBold.ttf'),
  [FONT.head]: require('../assets/fonts/Archivo-ExtraBold.ttf'),
})[0];
