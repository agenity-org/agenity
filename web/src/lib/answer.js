// What the page says when the daemon does not do what a person asked for.
export const NO_ANSWER = 'Agenity does not answer. Try again in a moment.';

/** The words of the daemon out of an answer that is not a good one. */
export async function wordsOf(response) {
  const answer = await response.json().catch(() => null);
  return answer?.error || NO_ANSWER;
}
