// What the page says when the daemon does not do what a person asked for.
import { w } from '../words/index.js';

export const NO_ANSWER = w.frame.noAnswer;

/** The words of the daemon out of an answer that is not a good one. */
export async function wordsOf(response) {
  const answer = await response.json().catch(() => null);
  return answer?.error || NO_ANSWER;
}
