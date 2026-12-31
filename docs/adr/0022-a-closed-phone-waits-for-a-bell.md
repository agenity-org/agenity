# 0022: A closed phone waits at the hub for a bell that says nothing

- Status: accepted, 30 December 2026. Point 6 was changed on 31 December 2026 by [0038](0038-the-phone-shows-the-same-agenity.md), points 11 to 13, which also say what one note holds
- Patterns: doorbell (the sign carries no content, the content comes over the own line); long polling; at-least-once ringing with an idempotent look
  (the phone remembers what it has shown); backoff after a failure; least surprise (a visible line as long as the app waits)

## The problem

An agent asks its person something, and the phone is in the pocket with the app closed. The phone then has no line to Agenity
([0020](0020-a-phone-comes-in-through-a-room.md)), so the question waits until somebody opens the app. The usual way is the push service of
Google or Apple. It needs a server of ours with their keys, and each message, or at least each sign of one, would go through three companies.

## The decision

**1. On Android the app waits itself**, in a small service of its own (`ClosedService`). It holds no line to Agenity, which would keep the phone awake. It
asks the hub one question that stays open for up to four minutes: has somebody rung?

**2. The bell says nothing.** When an agent has written and nobody has read it on the page within two seconds, Agenity puts an empty note into its room for
each phone that asked for it. The hub sees that there is something new for a phone, and neither what nor from whom.

**3. The phone then looks itself.** It opens its line for a moment, reads the list of the chats, shows what is new, and closes the line. A note can be
answered: with words, and a question with Yes or No. That goes over the same line, and only from an unlocked phone. When the app is locked with the
face or the finger, a note says who has written and not what, and there is no answer in it.

**4. The person says yes first.** The app asks once. Android then asks for the right to show notes, and whether the app may stay reachable while
the phone sleeps. Android shows a quiet line as long as the app waits; that is its rule for every app that does so.

**5. What Agenity itself tells the person rings once.** When they have asked a lead through Agenity, the answer of the lead does not ring; the
short word of Agenity about it does.

**6. An iPhone has a part of it.** iOS stops an app that is closed, and lets only Apple's service wake it at once. For that we need a server with a key of Apple,
and an app in Apple's store. Without it an iPhone waits at the hub only while iOS lets the app run, and otherwise looks when iOS lets it: see 0038, point 13.

## Who could do what (STRIDE)

| | |
|---|---|
| Spoofing | Only the owner of the room can ring there; the hub checks its key. A wrong bell costs one look |
| Tampering, information | The hub learns when something is new for a phone. The key of the phone lies in the preferences of the app, closed with a key that only the safe part of the phone holds |
| Denial of service | A bell that rings all the time is one look after the other, one at a time. After a failure the pauses grow to a quarter of an hour |
| Elevation | An answer from a note goes the way of an answer in the app, with the same list of what a phone may ask |

## What follows

- A bell that is lost does not lose a message: the phone also looks after each break of its way to the hub.
- An older hub ends the question after 25 seconds instead of four minutes. It works, and costs more battery.
- Without the right to stay reachable, Android lets a phone that lies still look only now and then.
- Some makers of phones end services of apps on their own. The app starts it again when it is opened, after a restart of the phone, and after an update.
