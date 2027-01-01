// The sound wave of the message box: a live conversation with Agenity itself (docs/adr/0019), in a
// browser with a voice (browser-voice.ts). Its microphone hears one sentence after a second.
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { MICROPHONE, numbered, silence, voice, withVoice } from "./browser-voice";
import { paleTexts } from "./contrast";
import { agentsList, newWork, show, tab, tells } from './page';
import { louder } from "../src/lib/arriving.js";
import { sentences, wav } from "../src/lib/speech.js";
import { breaths } from "../src/lib/spoken.js";
import { rgb } from './contrast';
import { LOOKS } from '../src/lib/look.js';

let api: StandIn;
let sent: string[];

test.use(MICROPHONE);
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.messages = [from("lead", "An old message."), from("Agenity", "Something from yesterday.")];
  api.itself = {};
  sent = [];
  await page.route("**/api/v1/chats/*/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    const to = decodeURIComponent(route.request().url().split("/").at(-2)!), { body, id } = route.request().postDataJSON();
    sent.push(`${to}: ${body}`);
    api.messages.push({ ...from("operator", body), id, delivered: [to] });
    return route.fulfill({ status: 201, json: { id } });
  });
});
test.afterEach(() => api.close());

let n = 0;
const from = (author: string, body: string, more: object = {}) => ({ id: `w${++n}`, author, body, created_at: new Date(Date.now() + n).toISOString(), ...more });
const comes = (...all: object[]) => { api.messages.push(...all as any[]); api.news(); };
const wave = (page: Page) => page.getByTestId("talk-live");
const state = (page: Page) => page.getByTestId("talk-state");
const box = (page: Page) => page.getByTestId("chat-box");
const mute = (page: Page) => page.getByTestId("chat-mute");
/** What the person has to know, above the message box. */
const note = (page: Page) => page.getByTestId("talk-line");
/** What the person says, while they still say it, and what of it was not sent. */
const saying = (page: Page) => page.getByTestId("saying");
const unsent = (page: Page) => page.getByTestId("message").filter({ hasText: "Not sent." });
/** With whom the person speaks. */
const speaksWith = (page: Page, agent: string) => expect(state(page)).toHaveAttribute("data-with", agent);
const speaking = (page: Page) => expect(page.locator("[data-hears]"), "the person is heard").toHaveCount(1);
const hears = (page: Page, ...parts: string[]) => page.evaluate((p) => (window as any).ears.at(-1).hears(...p), parts);
const listening = (page: Page) => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).length);
const read = (page: Page) => page.evaluate(() => (window as any).read);
const ends = (page: Page) => page.evaluate(() => (window as any).speechSynthesis.ends());
const LISTENS = "Listening", THINKS = "Agenity is thinking", OFF = "Your microphone is off";

async function opens(page: Page, can = { hears: true, speaks: true }, chat = "Tech Lead") {
  await withVoice(page, can);
  await page.goto(api.url + "/app/#chat");
  if (api.sessions.length) await (await agentsList(page)).getByTestId("chat-row").filter({ hasText: chat }).click(); // Agenity itself alone is there at once
  await expect(page.getByTestId("conversation").getByRole("heading", { name: chat })).toBeVisible();
}
/** The microphone of the page hears nobody. */
const nobodySpeaks = (page: Page) => page.addInitScript(() => {
  navigator.mediaDevices.getUserMedia = async () => new AudioContext().createMediaStreamDestination().stream;
});

for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`the wave speaks with Agenity from any chat, and goes on with whom it connects, ${size.width} wide`, async ({ page }, info) => {
    await nobodySpeaks(page);
    await page.setViewportSize(size);
    await opens(page);
    await expect(page.getByRole("button", { name: "Speak with your lead" }), "the microphone is for this one").toBeVisible();
    await wave(page).click();
    await expect(page.getByTestId("conversation").getByRole("heading", { name: "Agenity" })).toBeVisible();
    await expect(wave(page)).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByTestId("talk-aloud"), "with Agenity one button is enough").toHaveCount(0);
    await speaksWith(page, "Agenity");
    await expect(state(page)).toHaveText(LISTENS);
    await expect(box(page), "the empty box says it").toHaveAttribute("placeholder", LISTENS);
    await expect(page.getByTestId("talk-pair"), "one place for the buttons").toHaveCount(0);
    const at = Date.now();
    await hears(page, "How far is my shop");
    await expect.poll(() => sent, { intervals: [20] }).toEqual(["Agenity: How far is my shop"]);
    expect(Date.now() - at, "a live conversation does not wait long").toBeLessThan(1350);
    await expect(box(page)).toHaveAttribute("placeholder", THINKS);
    await page.screenshot({ path: info.outputPath("chat-live.png") });
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);

    // Who is speaking is not cut off by an answer. It is read when they have finished.
    await hears(page, "And one more");
    comes(from("Agenity", "The lead says that the shop is half done."));
    await page.waitForTimeout(400);
    expect(await read(page)).toEqual([]);
    await expect.poll(() => read(page)).toEqual(["The lead says that the shop is half done."]);
    expect(sent.at(-1)).toBe("Agenity: And one more");
    await expect(box(page)).toHaveAttribute("placeholder", SPEAKS);
    await page.screenshot({ path: info.outputPath("speaks.png") });
    await ends(page);
    await expect(state(page), "the second sentence has no answer yet").toHaveText(THINKS);

    // Agenity says its last words, then the lead has the microphone and a voice of its own.
    api.opensChat("lead");
    comes(from("Agenity", "Here is the lead of shop."));
    await expect.poll(() => read(page)).toHaveLength(2);
    await speaksWith(page, "Agenity");
    await ends(page);
    await speaksWith(page, "lead");
    await expect(page.getByTestId("conversation").getByRole("heading", { name: "Tech Lead" })).toBeVisible();
    await expect(box(page), "its box has the same buttons").toHaveAttribute("placeholder", LISTENS);
    await expect(mute(page)).toBeVisible();
    await expect(wave(page)).toHaveAttribute("aria-pressed", "true");
    await hears(page, "Make it blue");
    await expect.poll(() => sent.at(-1)).toBe("lead: Make it blue");
    comes(from("lead", "It is blue."));
    await expect.poll(() => read(page)).toHaveLength(3);
    expect(await page.evaluate(() => (window as any).pitch), "one hears who speaks").toEqual([1, 1, 0.8]);
    await ends(page);

    await (await agentsList(page)).getByTestId("chat-row").filter({ hasText: "Agenity" }).first().click();
    await speaksWith(page, "Agenity");
    await expect(page.getByTestId("conversation").getByRole("heading", { name: "Agenity" })).toBeVisible();
    expect(await read(page), "nothing is read twice").toHaveLength(3);
    await wave(page).click();
    await expect(state(page)).toHaveText("");
    await expect(box(page)).toHaveAttribute("placeholder", "Say what you want");
    expect(await listening(page)).toBe(0);
  });
}

for (const [look, size] of [["light", { width: 390, height: 844 }], ["dark", { width: 390, height: 640 }], ["light", { width: 1360, height: 860 }]] as const) {
  test(`live it is dark, the newest words are large and the wave moves, ${size.width} wide, ${look}`, async ({ page }, info) => {
    await nobodySpeaks(page);
    await page.addInitScript((look) => localStorage.setItem("chepherd-theme", look), look);
    await page.setViewportSize(size);
    await opens(page, undefined, "Agenity");
    const talk = page.getByTestId("conversation"), line = page.getByTestId("wave"), newest = talk.locator("article.newest");
    const night = () => talk.evaluate((e) => getComputedStyle(e).backgroundColor), high = () => line.locator("i").evaluateAll((all) => Math.max(...all.map((e) => e.getBoundingClientRect().height)));
    const letters = (e: ReturnType<Page["locator"]>) => e.evaluate((x) => parseFloat(getComputedStyle(x).fontSize));
    await expect(line, "only live").toHaveCount(0);
    await wave(page).click();
    await expect(state(page)).toHaveText(LISTENS);
    expect(await night(), "in both looks").toBe(rgb(LOOKS.dark.ground));
    await expect(line).toHaveAttribute("data-does", "listens");
    expect(await high(), "nobody speaks").toBeLessThan(16);
    await expect(wave(page), "what ends it says so").toHaveText("End");
    await hears(page, "How far is my shop");
    await expect(newest).toContainText("How far is my shop");
    await expect.poll(() => sent).toEqual(["Agenity: How far is my shop"]);
    await expect(line).toHaveAttribute("data-does", "thinks");
    comes(from("Agenity", "The shop is half done."));
    await expect(line).toHaveAttribute("data-does", "speaks");
    await expect(newest).toHaveCount(1);
    await expect(newest).toContainText("The shop is half done.");
    await expect.poll(high, { message: "it moves by itself while somebody speaks" }).toBeGreaterThan(40);
    expect(await letters(newest.locator(".words")), "read from afar").toBeGreaterThanOrEqual(24);
    expect(await letters(talk.getByTestId("message").filter({ hasText: "How far is my shop" }).locator(".bubble"))).toBeLessThan(18);
    for (const part of [newest, line, box(page)]) await expect(part, "all of it is in sight").toBeInViewport({ ratio: 1 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`live-${size.width}-${look}.png`) });
    await ends(page);
    await mute(page).click();
    await expect(line).toHaveAttribute("data-does", "rests");
    await expect.poll(high, { message: "nobody listens" }).toBeLessThan(16);
    await page.emulateMedia({ reducedMotion: "reduce" });
    comes(from("Agenity", "One question waits for you."));
    await expect(line).toHaveAttribute("data-does", "speaks");
    expect(await line.locator("i").first().evaluate((e) => getComputedStyle(e).animationName), "still, for who wants less motion").toBe("none");
    // A long answer is read, not shouted.
    comes(from("Agenity", "A long one. ".repeat(40)));
    await expect(talk).toContainText("A long one.");
    await expect(newest).toHaveCount(0);
    await wave(page).click();
    await expect(line).toHaveCount(0);
    await expect.poll(night, { message: "as everything else again" }).toBe(rgb(LOOKS[look as "light" | "dark"].ground));
    await expect(wave(page)).toHaveText("");
  });
}

test("who begins a conversation on another device ends this one, and it can come back", async ({ page }, info) => {
  await nobodySpeaks(page);
  await opens(page, undefined, "Agenity");
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await expect.poll(() => api.talks, "the others hear of it").toBe(1);
  api.news();
  await hears(page, "How far is my shop");
  await expect.poll(() => sent).toEqual(["Agenity: How far is my shop"]);
  comes(from("Agenity", "It is half done."));
  await expect.poll(() => read(page), "its own number ends nothing").toEqual(["It is half done."]);

  // In the middle of an answer the person goes on at their phone.
  api.talks++;
  api.news();
  await expect(wave(page)).toHaveAttribute("aria-pressed", "false");
  await expect(note(page)).toContainText("You speak on another device now, so this one is quiet.");
  await page.screenshot({ path: info.outputPath("elsewhere.png") });
  expect(await listening(page), "nobody listens here").toBe(0);
  comes(from("Agenity", "And this is for the phone."));
  await page.waitForTimeout(600);
  expect(await read(page)).toHaveLength(1);
  expect(sent).toHaveLength(1);

  await wave(page).click();
  await expect(note(page)).toHaveCount(0);
  await expect(state(page)).toHaveText(LISTENS);
  await expect.poll(() => api.talks).toBe(3);
  await page.waitForTimeout(400);
  await expect(wave(page), "it stays").toHaveAttribute("aria-pressed", "true");
});

for (const theme of ["light", "dark"]) {
  test(`what a person says grows in the chat and becomes the message at the same place, ${theme}`, async ({ page }, info) => {
    await nobodySpeaks(page);
    await page.addInitScript((t) => { localStorage.setItem("chepherd-theme", t); localStorage.setItem("ws-theme", t); }, theme);
    await opens(page, undefined, "Agenity");
    await wave(page).click();
    await expect(state(page)).toHaveText(LISTENS);
    await expect(saying(page), "nobody has said anything").toHaveCount(0);
    await hears(page, "How far");
    await expect(saying(page).locator(".bubble")).toHaveText("How far");
    await hears(page, "How far is my shop");
    await expect(saying(page).locator(".bubble")).toHaveText("How far is my shop");
    await expect(saying(page), "a reader of the screen says it when it is a message").toHaveAttribute("aria-hidden", "true");
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath("saying.png") });
    const place = await saying(page).locator(".bubble").boundingBox();
    const said = page.getByTestId("message").filter({ hasText: "How far is my shop" });
    await expect(said).toHaveCount(1);
    await expect(said.locator("time")).toBeVisible();
    expect(await said.locator(".bubble").boundingBox()).toEqual(place);
    await expect(saying(page)).toHaveCount(0);
    expect(sent).toEqual(["Agenity: How far is my shop"]);
    await hears(page, "And");
    await wave(page).click();
    await expect.poll(() => sent, "the end of the conversation ends the sentence").toEqual(["Agenity: How far is my shop", "Agenity: And"]);
    await expect(saying(page)).toHaveCount(0);
  });
}

test("the microphone can be turned off in the middle, and Agenity is still heard", async ({ page }, info) => {
  await nobodySpeaks(page);
  await opens(page);
  await expect(mute(page), "there is nothing to turn off yet").toHaveCount(0);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await mute(page).click();
  await expect(state(page)).toHaveText(OFF);
  await expect(box(page)).toHaveAttribute("placeholder", OFF);
  expect(await listening(page), "nobody listens").toBe(0);
  await expect(mute(page)).toHaveAccessibleName("Turn your microphone on");
  await page.screenshot({ path: info.outputPath("muted.png") });
  expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
  comes(from("Agenity", "The shop is ready."));
  await expect.poll(() => read(page)).toEqual(["The shop is ready."]);
  await ends(page);
  await expect(state(page), "it does not listen again by itself").toHaveText(OFF);
  expect(await listening(page)).toBe(0);
  await mute(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await hears(page, "Thank you");
  await expect.poll(() => sent).toEqual(["Agenity: Thank you"]);
  await mute(page).click();
  await wave(page).click();
  await wave(page).click();
  await expect(state(page), "a new conversation listens").toHaveText(LISTENS);
});

// A browser can report the end of a scroll when the chat is not on the page any more.
test("a chat that closes while it scrolls is no error", async ({ page }) => {
  await opens(page);
  await page.evaluate(() => {
    const paper = [...document.querySelectorAll("*")].find((e) => /(auto|scroll)/.test(getComputedStyle(e).overflowY) && e.querySelector(".column"))!;
    (window as any).late = () => paper.dispatchEvent(new Event("scroll"));
  });
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.getByTestId("chat-row").filter({ hasText: "Agenity" }).click(); // another chat is another conversation
  await expect(page.getByTestId("conversation").getByRole("heading", { name: "Agenity" })).toBeVisible();
  await page.evaluate(() => (window as any).late());
  await page.waitForTimeout(100);
  expect(errors).toEqual([]);
});

test("the page says on what Agenity runs, in its record and among the agents", async ({ page }, info) => {
  api.itself = { program: "Claude Code", model: "Sonnet 5.6", account: "my plan" };
  api.sessions = [];
  await opens(page, undefined, "Agenity");
  const runs = "Claude Code · Sonnet 5.6 · on my plan";
  await tab(page, 'Record').click();
  await expect(page.getByTestId("itself-details")).toContainText(runs);
  await page.goto(api.url + "/app/#/agents/list");
  const card = page.getByTestId("agent-itself");
  await expect(card).toContainText(runs);
  await expect(card).toContainText("Ready");
  await page.screenshot({ path: info.outputPath("agents.png") });
  await page.getByRole("button", { name: "More for Agenity", exact: true }).click();
  await page.getByRole("menuitem", { name: "Open the chat" }).click();
  await expect(page.getByTestId("conversation").getByRole("heading", { name: "Agenity" })).toBeVisible();
  // With other agents it stands above them.
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.itself = { program: "Claude Code", state: "off", why: "its sign-in has ended" };
  await page.reload();
  await show(page, 'Agents');
  await expect(card).toContainText("It cannot answer now: its sign-in has ended");
});

test("an answer that comes in the moment in which it begins is read, and nothing older", async ({ page }) => {
  await opens(page);
  let begins = true;
  await page.route("**/api/v1/chats/Agenity/messages", (route) => {
    if (begins) { begins = false; comes(from("Agenity", "One.")); }
    return route.fallback();
  });
  await wave(page).click();
  await expect.poll(() => read(page)).toEqual(["One."]);
  await ends(page);
  await expect(state(page)).toHaveText(LISTENS);
  expect(await read(page)).toHaveLength(1);
});

test("who speaks into it interrupts Agenity", async ({ page }) => {
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "This is the first thing. This is the second. This is the third."));
  await expect(state(page)).toHaveText(SPEAKS);
  expect(await listening(page), "the browser does not write down what Agenity says").toBe(0);
  // The microphone hears somebody after a second.
  await expect(state(page)).toHaveText(LISTENS);
  expect(await read(page)).toEqual(["This is the first thing."]);
  expect(await listening(page)).toBe(1);
  await hears(page, "No, wait");
  await expect.poll(() => sent).toEqual(["Agenity: No, wait"]);
  await page.waitForTimeout(500);
  expect(await read(page), "what is left stands in the chat only").toHaveLength(1);
});

test("with a chosen voice not one word of who interrupts is lost", async ({ page }) => {
  api.voice.listen = api.voice.speak = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], voices: ["ef_one", "ef_two", "af_three"], state: "ready" };
  const said: { text: string; voice?: string }[] = [];
  let seconds = 0;
  await page.route("**/api/v1/speech/listen*", (route) => { seconds = (route.request().postDataBuffer()!.length - 44) / 32000; return route.fulfill({ json: { text: "No, wait." } }); });
  await page.route("**/api/v1/speech/say", (route) => { said.push(route.request().postDataJSON()); return route.fulfill({ contentType: "audio/mpeg", body: Buffer.from(wav(voice(6))) }); });
  await opens(page, { hears: false, speaks: false });
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "This is long."));
  await expect(state(page)).toHaveText(SPEAKS);
  await speaking(page);
  expect(await state(page).textContent(), "it is quiet at once").not.toBe(SPEAKS);
  await expect.poll(() => sent).toEqual(["Agenity: No, wait."]);
  expect(seconds, "the whole sentence").toBeGreaterThan(1.5);
  // Somebody else speaks with another voice of the same language.
  expect(said).toEqual([{ text: "This is long." }]);
  api.opensChat("lead");
  await expect(state(page)).toHaveAttribute("data-with", "lead", { timeout: 12_000 });
  comes(from("lead", "Hello."));
  await expect.poll(() => said.at(-1)).toEqual({ text: "Hello.", voice: "ef_two" });
});

// The voice that a person chose can take long, or never answer. Then the browser reads.
const SPEAKS = "Agenity speaks", WAITS = "Agenity is about to speak";
const INSTEAD = "Our voice does not answer, so your browser reads now.";
const LISTENS_NOW = "Our voice does not answer, so your browser listens now. Please say that again.";
const OURS = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], state: "ready" };
/**
 * Our voice reads out, each piece in so many seconds. takes says for each call after how many ms the sound comes,
 * 0: it refuses, Infinity: nothing ever comes, below 0: it is busy, and may be asked again after so many seconds.
 */
async function ourVoice(page: Page, takes: (call: number) => number, seconds = 1) {
  const calls = { asked: [] as string[], now: 0, most: 0, left: 0 };
  api.voice.speak = { ...OURS };
  page.on("requestfailed", (r) => { if (r.url().endsWith("/speech/say")) { calls.now--; calls.left++; } });
  await page.route("**/api/v1/speech/say", async (route) => {
    const ms = takes(calls.asked.push(route.request().postDataJSON().text));
    calls.most = Math.max(calls.most, ++calls.now);
    if (ms === Infinity) return;
    await new Promise((done) => setTimeout(done, Math.max(0, ms)));
    await (ms > 0 ? route.fulfill({ contentType: "audio/wav", body: Buffer.from(wav(voice(seconds))) }) : route.fulfill({ status: 502, headers: ms ? { "retry-after": String(-ms) } : {}, json: { error: "Our voice does not answer." } })).then(() => { calls.now--; }, () => {});
  });
  return calls;
}
const later = (page: Page, seconds: number) => page.evaluate((s) => { const now = Date.now; Date.now = () => now() + s * 1000; }, seconds);

test("a voice from which nothing comes is given up soon, the browser reads, and it is asked again later", async ({ page }, info) => {
  await nobodySpeaks(page);
  const calls = await ourVoice(page, (call) => (call === 1 ? Infinity : 100));
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "Your words are reaching me fine. You have no projects."));
  await expect.poll(() => calls.asked.length).toBe(1);
  const at = Date.now();
  await page.waitForTimeout(1500);
  await expect(state(page), "nobody is heard, so the page does not say that somebody speaks").toHaveText(WAITS);
  await page.screenshot({ path: info.outputPath("waits.png") });
  await expect.poll(() => read(page), { timeout: 8000, intervals: [50] }).toEqual(["Your words are reaching me fine."]);
  expect(Date.now() - at, "a slow voice has its time").toBeGreaterThan(4000);
  expect(Date.now() - at).toBeLessThan(6500);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(note(page)).toHaveText(INSTEAD);
  await expect.poll(() => calls.left, "nobody waits for that call any more").toBe(1);
  expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
  await ends(page);
  await expect.poll(() => read(page)).toHaveLength(2);
  await ends(page);
  await expect(state(page)).toHaveText(LISTENS);
  await expect(note(page)).toHaveText(INSTEAD);

  comes(from("Agenity", "Shall I begin one?"));
  await expect.poll(() => read(page), "it is left alone for a minute").toHaveLength(3);
  expect(calls.asked).toHaveLength(1);
  await ends(page);
  await later(page, 61);
  comes(from("Agenity", "Here I am again."));
  await expect.poll(() => calls.asked).toEqual(["Your words are reaching me fine.", "Here I am again."]);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(note(page), "it is over").toHaveCount(0);
  expect(await read(page)).toHaveLength(3);
});

test("a silence between two sentences is not called speaking, and the voice has one call at a time", async ({ page }) => {
  await nobodySpeaks(page);
  const calls = await ourVoice(page, (call) => (call === 2 ? 3000 : 100));
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "This is first. This is second. This is third."));
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(WAITS);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(state(page)).toHaveText(LISTENS);
  expect(calls.asked).toEqual(["This is first.", "This is second.", "This is third."]);
  expect(calls.most).toBe(1);
  expect(await read(page), "it was slow, and it did all of it").toEqual([]);
});

test("who speaks before a word was heard gets the answer when they have finished", async ({ page }) => {
  const calls = await ourVoice(page, (call) => (call === 1 ? 4500 : 100));
  api.voice.listen = { ...OURS };
  await page.route("**/api/v1/speech/listen*", (route) => route.fulfill({ json: { text: "And one more." } }));
  await opens(page, { hears: false, speaks: false });
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "The shop is ready."));
  await speaking(page);
  await expect.poll(() => sent).toEqual(["Agenity: And one more."]);
  await expect(state(page)).toHaveText(SPEAKS);
  expect(calls.asked).toEqual(["The shop is ready.", "The shop is ready."]);
});

test("the browser too hears who speaks before the first word of a chosen voice", async ({ page }) => {
  await nobodySpeaks(page);
  const calls = await ourVoice(page, (call) => (call === 1 ? 4500 : 1000));
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "The shop is ready."));
  await expect(state(page)).toHaveText(WAITS);
  await hears(page, "And one more");
  await expect(state(page), "nobody speaks into it").toHaveText(LISTENS);
  await expect.poll(() => sent).toEqual(["Agenity: And one more"]);
  await expect(state(page)).toHaveText(SPEAKS);
  expect(await listening(page), "the browser does not write down what Agenity says").toBe(0);
  expect(calls.asked).toEqual(["The shop is ready.", "The shop is ready."]);
  await expect(state(page)).toHaveText(THINKS);
  expect(await listening(page)).toBe(1);
});

test("an answer that waits for the person is read also when nobody could write down what they said", async ({ page }) => {
  const calls = await ourVoice(page, (call) => (call === 1 ? 4500 : 100));
  api.voice.listen = { ...OURS };
  await page.route("**/api/v1/speech/listen*", (route) => route.fulfill({ status: 502, json: { error: "Our voice does not answer." } }));
  await opens(page, { hears: false, speaks: true });
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "The shop is ready."));
  await speaking(page);
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(note(page)).toHaveText("Our voice does not answer. Try again in a moment.");
  await expect(state(page), "nobody listens any more").toHaveText(OFF);
  expect(calls.asked).toEqual(["The shop is ready.", "The shop is ready."]);
  expect(await read(page)).toEqual([]);
});

// A sentence that somebody finished is sent to whom it was said, whatever happens to the microphone afterwards.
const WRITES = "Writing it down";
/** The microphone hears the sentence in real time, from the first to the third second, and then a pause. A full computer needs longer. */
const HEARD = { timeout: 10_000 };
/** Our voice listens. What it hears stays unanswered until answers() is called, then it is "Sentence 1." and so on. The first call comes while the person speaks, the second in the pause. */
async function ourEar(page: Page, status = 200) {
  api.voice.listen = { ...OURS };
  const ear = { asked: 0, answers: () => {} }, told = new Promise<void>((done) => { ear.answers = done; }), textOf = numbered();
  await page.route("**/api/v1/speech/listen*", async (route) => {
    const text = textOf(route.request().postDataBuffer()!);
    ear.asked++;
    await told;
    await route.fulfill(status === 200 ? { json: { text } } : { status, json: { error: "Our voice does not answer." } }).catch(() => {});
  });
  return ear;
}
const wantsToHold = async (page: Page) => {
  await tells(page, "Voice");
  await page.getByTestId("voice-rows").getByText("Hold to record").click();
};
const afterwards: [string, (page: Page) => Promise<void>][] = [
  ["turns the microphone off", async (page) => { await mute(page).click(); await expect(state(page)).toHaveText(OFF); }],
  ["ends the conversation", (page) => wave(page).click()],
  ["goes on with the lead", async (page) => { await page.getByTestId("chat-row").filter({ hasText: "Tech Lead" }).click(); await page.getByRole("button", { name: "Speak here instead" }).click(); }],
  ["chooses another way to speak", wantsToHold],
];
for (const [what, does] of afterwards) {
  test(`who has finished a sentence and ${what} has said it`, async ({ page }) => {
    const ear = await ourEar(page);
    await opens(page, { hears: false, speaks: false });
    await wave(page).click();
    await expect(state(page)).toHaveText(WRITES, HEARD);
    await does(page);
    ear.answers();
    await expect.poll(() => sent[0]).toBe("Agenity: Sentence 1.");
  });
}

for (const when of ["speaks", "waits for the words"]) {
  test(`with the microphone button an answer that comes while the person ${when} costs no sentence`, async ({ page }) => {
    const ear = await ourEar(page), calls = await ourVoice(page, () => 100);
    await opens(page, { hears: false, speaks: false });
    await page.getByTestId("talk-aloud").click();
    await (when === "speaks" ? speaking(page) : expect(state(page)).toHaveText(WRITES, HEARD));
    comes(from("lead", "The shop is ready."));
    await expect(state(page)).toHaveText(when === "speaks" ? WRITES : "Your lead speaks");
    ear.answers();
    await expect.poll(() => sent[0]).toBe("lead: Sentence 1.");
    await expect.poll(() => calls.asked).toEqual(["The shop is ready."]);
  });
}

test("a sentence that nobody could write down is told also when the microphone is off", async ({ page }) => {
  const ear = await ourEar(page, 502);
  await opens(page, { hears: false, speaks: false });
  await wave(page).click();
  await expect(state(page)).toHaveText(WRITES, HEARD);
  await mute(page).click();
  ear.answers();
  await expect(note(page)).toHaveText("Our voice does not answer. Please say that again.");
  await expect(state(page)).toHaveText(OFF);
});

// Stop ends the conversation, and what somebody said before it still goes out. Who would not hear of a fault any more reads it.
for (const [what, does] of afterwards.slice(1, 3)) {
  test(`who ${what} right after the last word has said it`, async ({ page }) => {
    const ear = await ourEar(page);
    await opens(page, { hears: false, speaks: false });
    await wave(page).click();
    await expect.poll(() => ear.asked, { intervals: [20] }).toBe(2);
    await speaking(page); // the thought could still go on
    await does(page);
    ear.answers();
    await expect.poll(() => sent[0]).toBe("Agenity: Sentence 1.");
  });

  test(`who ${what} reads what was not sent, and can send it again`, async ({ page }, info) => {
    const ear = await ourEar(page), lost = unsent(page).filter({ hasText: "Sentence 1." });
    let full = true;
    await page.route("**/api/v1/chats/Agenity/messages", (route) => (full && route.request().method() === "POST" ? route.fulfill({ status: 500, json: { error: "The disk is full." } }) : route.fallback()));
    await opens(page, { hears: false, speaks: false });
    await wave(page).click();
    await expect(state(page)).toHaveText(WRITES, HEARD);
    await does(page);
    ear.answers();
    if (what !== "ends the conversation") {
      const line = note(page).filter({ hasText: "What you said" });
      await expect(line, "in the chat with the lead").toContainText("What you said to Agenity was not sent.");
      await page.screenshot({ path: info.outputPath("lost-elsewhere.png") });
      await line.getByRole("button", { name: "Look at it" }).click();
    }
    await expect(lost).toContainText("Not sent. The disk is full.");
    await page.screenshot({ path: info.outputPath("lost.png") });
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await lost.getByRole("button", { name: "Send it again" }).click();
    await expect(lost, "it still does not go").toContainText("Not sent. The disk is full.");
    full = false;
    await lost.getByRole("button", { name: "Send it again" }).click();
    await expect.poll(() => sent).toContain("Agenity: Sentence 1.");
    await expect(lost).toHaveCount(0);
  });

  test(`who ${what} reads that nobody could write it down`, async ({ page }) => {
    const ear = await ourEar(page, 502), lost = note(page).filter({ hasText: "What you said" });
    await opens(page);
    await wave(page).click();
    await expect(state(page)).toHaveText(WRITES, HEARD);
    await does(page);
    ear.answers();
    await expect(lost).toHaveCount(1);
    await expect(lost).toContainText("What you said to Agenity was not written down. Our voice does not answer. Please say that again.");
    await lost.getByRole("button", { name: "Close" }).click();
    await expect(lost).toHaveCount(0);
    expect(sent).toEqual([]);
  });
}

test("who ends it in the middle of a sentence has said what came before", async ({ page }) => {
  const ear = await ourEar(page);
  await opens(page, { hears: false, speaks: false });
  await wave(page).click();
  await speaking(page);
  await page.waitForTimeout(700);
  expect(ear.asked, "there was no pause").toBeLessThan(2);
  await wave(page).click();
  ear.answers();
  await expect.poll(() => sent).toEqual(["Agenity: Sentence 1."]);
  await speaksWith(page, "");
});

// The microphone of these tests hears 1.2 seconds of a voice, and then nothing.
test("who presses Mute right after the last word has said it", async ({ page }) => {
  const ear = await ourEar(page);
  await opens(page, { hears: false, speaks: false });
  await wave(page).click();
  await expect.poll(() => ear.asked, { intervals: [20] }).toBe(2);
  await speaking(page); // the thought could still go on
  await mute(page).click();
  ear.answers();
  await expect.poll(() => sent).toEqual(["Agenity: Sentence 1."]);
  await expect(state(page)).toHaveText(THINKS);
  await expect(note(page)).toHaveCount(0);
});

test("who presses Mute in the middle of a sentence reads it, and can send it", async ({ page }, info) => {
  const ear = await ourEar(page), lost = unsent(page);
  await opens(page, { hears: false, speaks: false });
  await wave(page).click();
  await speaking(page);
  await page.waitForTimeout(700);
  expect(ear.asked, "there was no pause").toBeLessThan(2);
  await mute(page).click();
  ear.answers();
  await expect(lost).toContainText("Sentence 1.");
  await expect(lost).toContainText("Not sent. You turned the microphone off while you spoke.");
  await expect(state(page)).toHaveText(OFF);
  await page.screenshot({ path: info.outputPath("aside.png") });
  expect(sent).toEqual([]);
  await lost.getByRole("button", { name: "Send it", exact: true }).click();
  await expect.poll(() => sent).toEqual(["Agenity: Sentence 1."]);
  await expect(lost).toHaveCount(0);
});

test("a browser that listens still gives the last words after Stop, and the microphone is off at once", async ({ page }) => {
  await nobodySpeaks(page);
  await page.addInitScript(() => {
    const open = navigator.mediaDevices.getUserMedia, all: MediaStreamTrack[] = [];
    navigator.mediaDevices.getUserMedia = async (c) => { const s = await open(c); all.push(...s.getTracks()); return s; };
    (window as any).mics = () => all.filter((t) => t.readyState === "live").length;
  });
  const mics = () => page.evaluate(() => (window as any).mics());
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await page.evaluate(() => {
    const ear = (window as any).ears.at(-1);
    ear.onaudiostart();
    ear.stop = () => { ear.on = false; setTimeout(() => { ear.hears("Make it blue"); ear.onend(); }, 500); };
  });
  await expect.poll(mics).toBe(1);
  await hears(page, "Make it");
  await wave(page).click();
  expect([await mics(), await listening(page)]).toEqual([0, 0]);
  // They are not words to the lead, with whom the person speaks by now.
  await page.getByTestId("chat-row").filter({ hasText: "Tech Lead" }).click();
  await page.getByTestId("talk-aloud").click();
  await expect.poll(() => sent).toEqual(["Agenity: Make it blue"]);
  await expect(state(page)).toHaveText(LISTENS);
  await speaksWith(page, "lead");
  comes(from("lead", "Good morning."));
  await expect.poll(() => read(page)).toEqual(["Good morning."]);
});

test("who ends it while they record has said it", async ({ page }) => {
  await nobodySpeaks(page);
  await page.addInitScript(() => localStorage.setItem("ws-voice-hold", "1"));
  await opens(page);
  await wave(page).click();
  await expect(page.getByRole("button", { name: "Hold to talk" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(state(page)).toHaveText("Let go to send");
  await hears(page, "Make it blue");
  await wave(page).click();
  await expect.poll(() => sent).toEqual(["Agenity: Make it blue"]);
  expect(await listening(page)).toBe(0);
});

test("who chooses another way to speak right after the last word has said it", async ({ page }) => {
  const ear = await ourEar(page);
  await opens(page, { hears: false, speaks: false });
  await wave(page).click();
  await tells(page, "Voice");
  await expect.poll(() => ear.asked, { intervals: [20] }).toBe(2);
  await speaking(page);
  await page.getByTestId("voice-rows").getByText("Hold to record").click();
  ear.answers();
  await expect.poll(() => sent).toEqual(["Agenity: Sentence 1."]);
});

test("two sentences go out in their order, also when the microphone was off between them", async ({ page }) => {
  api.voice.listen = { ...OURS };
  let second = false, answers = () => {};
  const told = new Promise<void>((done) => { answers = done; }), textOf = numbered();
  await page.route("**/api/v1/speech/listen*", async (route) => {
    const first = textOf(route.request().postDataBuffer()!) === "Sentence 1.";
    if (first) await told; else second = true; // the first takes longer
    await route.fulfill({ json: { text: first ? "Delete the old page." : "Then make a new one." } }).catch(() => {});
  });
  await opens(page, { hears: false, speaks: false });
  await wave(page).click();
  await expect(state(page)).toHaveText(WRITES, HEARD);
  await mute(page).click();
  await mute(page).click();
  await expect.poll(() => second, { timeout: 10_000 }).toBe(true);
  await page.waitForTimeout(3500); // the second thought has ended by now
  const says = await state(page).textContent();
  answers();
  await expect.poll(() => sent.length).toBe(2);
  expect(sent).toEqual(["Agenity: Delete the old page.", "Agenity: Then make a new one."]);
  expect(says!.trim(), "it is still at work").toBe(WRITES);
});

test("when the voice that listens fails while an answer is read, the browser does not write down what Agenity says", async ({ page }) => {
  const ear = await ourEar(page, 502);
  await ourVoice(page, () => 100, 6);
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(WRITES, HEARD);
  comes(from("Agenity", "The shop is ready."));
  await expect(state(page)).toHaveText(SPEAKS);
  ear.answers();
  await expect(note(page)).toHaveText(LISTENS_NOW);
  await expect(state(page)).toHaveText(SPEAKS);
  expect(await listening(page)).toBe(0);
  // The page itself notices who interrupts: its microphone hears somebody after a second.
  await expect(state(page)).toHaveText(LISTENS);
  await expect(note(page)).toHaveText(LISTENS_NOW);
  expect(await listening(page)).toBe(1);
  expect(sent).toEqual([]);
});

test("what the lead writes during the last words of Agenity is read when it goes on with the lead", async ({ page }) => {
  await nobodySpeaks(page);
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  api.opensChat("lead");
  comes(from("Agenity", "Here is the lead of shop."));
  await expect.poll(() => read(page)).toHaveLength(1);
  const heard = page.waitForResponse((r) => r.url().includes("/api/v1/chats"));
  comes(from("lead", "It is blue already."));
  await heard;
  await ends(page);
  await speaksWith(page, "lead");
  await expect.poll(() => read(page)).toEqual(["Here is the lead of shop.", "It is blue already."]);
});

test("the first words of a lead who has just begun are read, and nothing of an earlier one", async ({ page }) => {
  await nobodySpeaks(page);
  api.messages.push(from("blog-lead", "I was here before.", { created_at: new Date(Date.now() - 60_000).toISOString() }));
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  api.sessions.push(agent("blog-lead", { team: "blog", role: "orchestrator" }));
  api.opensChat("blog-lead"); // before the page has heard of them
  comes(from("Agenity", "Here is the lead of blog."));
  await expect.poll(() => read(page)).toHaveLength(1);
  const heard = page.waitForResponse((r) => r.url().includes("/api/v1/chats"));
  comes(from("blog-lead", "What is it about?"));
  await heard;
  await ends(page);
  await speaksWith(page, "blog-lead");
  await expect.poll(() => read(page)).toEqual(["Here is the lead of blog.", "What is it about?"]);
});

test("who speaks while Agenity connects them is not cut off", async ({ page }) => {
  await nobodySpeaks(page);
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  api.opensChat("lead");
  await page.waitForTimeout(4500);
  for (let i = 0; i < 6; i++) { await hears(page, "Tell the lead"); await page.waitForTimeout(200); } // it connects after five seconds
  await hears(page, "Tell the lead that it is urgent");
  await expect.poll(() => sent).toEqual(["Agenity: Tell the lead that it is urgent"]);
  await speaksWith(page, "lead");
});

test("an answer that waits for the person is read when they choose another way to speak", async ({ page }) => {
  await nobodySpeaks(page);
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await tells(page, "Voice");
  const hold = page.getByTestId("voice-rows").getByText("Hold to record");
  await expect(hold).toBeVisible();
  await hears(page, "Half a sen");
  const comesIn = page.waitForResponse((r) => r.url().endsWith("/chats/Agenity/messages"));
  comes(from("Agenity", "The shop is ready."));
  await comesIn;
  for (let i = 0; i < 3; i++) { await page.waitForTimeout(200); await hears(page, "Half a sen"); } // all is read of the chat by now
  await hold.click();
  await expect.poll(() => read(page)).toEqual(["The shop is ready."]);
});

test("while something is read the microphone can be turned off and on", async ({ page }) => {
  await nobodySpeaks(page);
  await page.addInitScript(() => {
    const open = navigator.mediaDevices.getUserMedia, all: MediaStreamTrack[] = [];
    navigator.mediaDevices.getUserMedia = async (c) => { const s = await open(c); all.push(...s.getTracks()); return s; };
    (window as any).mics = () => all.filter((t) => t.readyState === "live").length;
  });
  const mics = () => page.evaluate(() => (window as any).mics());
  const calls = await ourVoice(page, (call) => [500, 2000, 0][call - 1], 4);
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "One."));
  await expect(state(page)).toHaveText(SPEAKS);
  await expect.poll(mics, "it hears when somebody interrupts").toBe(1);
  await mute(page).click();
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(mute(page)).toHaveAccessibleName("Turn your microphone on");
  expect(await mics()).toBe(0);
  await mute(page).click();
  await expect(state(page)).toHaveText(SPEAKS);
  await expect.poll(mics).toBe(1);
  await expect(state(page)).toHaveText(LISTENS);

  comes(from("Agenity", "Two."));
  await expect(state(page)).toHaveText(WAITS);
  await mute(page).click();
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(mute(page)).toHaveAccessibleName("Turn your microphone on");
  await page.waitForTimeout(500);
  expect(await mics(), "turned off before the first word it stays off").toBe(0);
  await expect(state(page)).toHaveText(OFF);

  comes(from("Agenity", "Three."));
  await expect.poll(() => read(page)).toEqual(["Three."]);
  await ends(page);
  await expect(state(page)).toHaveText(OFF);
  await expect(note(page), "who reads, also when nobody listens").toHaveText(INSTEAD);
  expect(calls.asked).toEqual(["One.", "Two.", "Three."]);
});

test("a voice on a slow machine nearby has the time that a sentence needs", async ({ page }) => {
  await nobodySpeaks(page);
  const calls = await ourVoice(page, () => 6000), words = "Yes, your words are reaching me fine, and the shop is ready.";
  api.voice.speak.place = "here";
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", words));
  await expect(state(page)).toHaveText(SPEAKS, { timeout: 8000 });
  expect([calls.asked, await read(page)]).toEqual([[words], []]);
});

test("a voice that does not read out still listens", async ({ page }) => {
  await ourVoice(page, () => 0);
  api.voice.listen = { ...OURS };
  await page.route("**/api/v1/speech/listen*", (route) => route.fulfill({ json: { text: "" } }));
  await nobodySpeaks(page);
  await opens(page, { hears: false, speaks: true });
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  for (const [i, words] of ["One.", "Two."].entries()) {
    comes(from("Agenity", words));
    await expect.poll(() => read(page)).toHaveLength(i + 1);
    await ends(page);
    await expect(state(page)).toHaveText(LISTENS);
    await expect(note(page)).toHaveText(INSTEAD);
  }
});

test("where the browser has no voice the chosen one gets more time, and the page says when nobody reads", async ({ page }) => {
  await nobodySpeaks(page);
  const calls = await ourVoice(page, (call) => [6000, 0, -3, 100][call - 1]);
  await opens(page, { hears: true, speaks: false });
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "One."));
  await expect(state(page)).toHaveText(WAITS);
  await expect(state(page)).toHaveText(SPEAKS, { timeout: 8000 });
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "Two."));
  await expect(note(page)).toHaveText("Our voice does not answer, and this browser has no voice.");
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "Three."));
  await expect(state(page), "nobody else can, so it is asked each time, and again when it is busy").toHaveText(SPEAKS);
  expect(calls.asked).toEqual(["One.", "Two.", "Three.", "Three."]);
  await expect(state(page), "it has answered again").toHaveText(LISTENS);
});

test("a browser that makes no sound is not said to speak", async ({ page }) => {
  await nobodySpeaks(page);
  await opens(page);
  await page.evaluate(() => { (window as any).speechSynthesis.speak = (u: any) => { (window as any).read.push(u.text); }; });
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "One. Two. Three. Four."));
  await expect.poll(() => read(page)).toContain("One.");
  await page.waitForTimeout(500);
  await expect(state(page)).toHaveText(WAITS);
  await expect(note(page)).toHaveText("Your browser could not read that out.", { timeout: 8000 });
  await expect(state(page)).toHaveText(LISTENS);
});

test("a voice that comes too quietly is played louder, and none too loud", () => {
  const voice = (loud: number, peak = loud * 3) => Float32Array.from({ length: 16000 }, (_, i) => (i > 8000 ? 0 : i === 5 ? peak : loud * (i % 2 ? 1 : -1)));
  expect(louder(voice(0.02)), "13 dB too quiet").toBeCloseTo(5, 1);
  expect(louder(voice(0.1)), "as it should be").toBeCloseTo(1, 1);
  expect(louder(voice(0.3)), "a loud one stays as it is").toBe(1);
  expect(louder(voice(0.02, 0.5)), "nothing is cut off").toBeCloseTo(1.9, 1);
  expect(louder(voice(0.004)), "a whisper of a voice has a limit").toBe(8);
  expect(louder(new Float32Array(100)), "silence").toBe(1);
});

test("a long sentence is cut where one breathes, the first one early", () => {
  const short = ["Yes, your words are reaching me fine.", "You still have no projects."];
  expect(breaths(short), "what is short stays whole").toEqual(short);
  const long = "The lead of your shop says that the new page is ready, that the opening hours stand on it, and that you can look at it now.";
  expect(breaths([long])).toEqual(["The lead of your shop says that the new page is ready,", "that the opening hours stand on it, and that you can look at it now."]);
  expect(breaths(["Yes.", long])[1], "only who has heard nothing yet is in a hurry").toBe("The lead of your shop says that the new page is ready, that the opening hours stand on it,");
  const endless = "word ".repeat(100).trim(), cut = breaths([endless]);
  expect(cut.join(" "), "not a word is lost").toBe(endless);
  expect(Math.max(...cut.map((p: string) => p.length))).toBeLessThanOrEqual(120);
  expect(breaths(["x".repeat(300)]).join("")).toBe("x".repeat(300));
  expect(breaths(["Of the 1,000 people who were asked in the town more than 900 say that the bakery should open earlier."])[0], "a number stays whole").toContain("1,000 people");
});

test.describe("on the clock of the person", () => {
  test.use({ timezoneId: "Asia/Kolkata" });
  test("what is said and what is written brings how far it is from UTC, and the chat shows only the words", async ({ page }) => {
    const zones: number[] = [];
    page.on("request", (r) => { if (r.method() === "POST" && r.url().endsWith("/messages")) zones.push(r.postDataJSON().zone); });
    await nobodySpeaks(page);
    await opens(page);
    await wave(page).click();
    await expect(state(page)).toHaveText(LISTENS);
    await hears(page, "What time is it");
    await expect.poll(() => zones).toEqual([330]);
    await wave(page).click();
    await page.getByTestId("chat-box").fill("And what day?");
    await page.getByTestId("chat-box").press("Enter");
    await expect.poll(() => zones).toEqual([330, 330]);
    expect(sent).toEqual(["Agenity: What time is it", "Agenity: And what day?"]);
    await expect(page.getByTestId("message").last()).toContainText("And what day?");
    await expect(page.getByTestId("conversation")).not.toContainText("330");
  });
});

for (const size of [{ width: 1200, height: 900 }, { width: 390, height: 800 }]) { 
  test(`where no message box is the same two buttons stand alone, and cover nothing, ${size.width} wide`, async ({ page }, info) => {
    await nobodySpeaks(page);
    await page.setViewportSize(size);
    await opens(page);
    await wave(page).click();
    await expect(state(page)).toHaveText(LISTENS);
    const pair = page.getByTestId("talk-pair");
    for (const view of ["Inbox"]) { // everywhere else they stand in the field at the bottom
      await show(page, view);
      await expect(pair).toHaveAccessibleName("Speaking with Agenity");
      await expect(pair.getByRole("button")).toHaveCount(2);
      expect((await pair.innerText()).trim(), "and nothing else").toBe("");
      const [mine, body] = [(await pair.boundingBox())!, (await page.locator("#content").boundingBox())!];
      expect(mine.y, "below what the view shows").toBeGreaterThanOrEqual(body.y + body.height);
      expect(size.width - mine.x - mine.width, "at the right").toBeLessThan(30);
      await page.screenshot({ path: info.outputPath(`pair-${view.toLowerCase().replace(" ", "-")}.png`) });
    }
    await mute(page).click();
    await expect(state(page)).toHaveText(OFF);
    await page.screenshot({ path: info.outputPath("pair-off.png") });
    await mute(page).click();
    await hears(page, "How far is my shop");
    await expect.poll(() => sent).toEqual(["Agenity: How far is my shop"]);
    // Agenity connects them while the Chat is not open: the person finds the lead there.
    api.opensChat("lead");
    comes(from("Agenity", "Here is the lead of shop."));
    await expect.poll(() => read(page)).toHaveLength(1);
    await ends(page);
    await speaksWith(page, "lead");
    await show(page, 'Chat');
    await expect(page.getByTestId("conversation").getByRole("heading", { name: "Tech Lead" })).toBeVisible();
    await expect(pair).toHaveCount(0);
    await show(page, 'Board');
    await wave(page).click();
    await expect(pair, "it is over").toHaveCount(0);
    expect(await listening(page)).toBe(0);
  });
}

test("Escape and the button that sends make Agenity silent, unless something is written", async ({ page }) => {
  await nobodySpeaks(page);
  await opens(page);
  const send = page.getByTestId("chat-send");
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await expect(send).toBeDisabled();
  comes(from("Agenity", "One. Two."));
  await expect(state(page)).toHaveText(SPEAKS);
  await expect(send).toHaveAccessibleName("Stop reading");
  await box(page).fill("Wait");
  await expect(send).toHaveAccessibleName("Send");
  await box(page).fill("");
  await send.click();
  await expect(state(page)).toHaveText(LISTENS);
  expect(await read(page)).toEqual(["One."]);
  comes(from("Agenity", "Three. Four."));
  await expect(state(page)).toHaveText(SPEAKS);
  await newWork(page);
  await expect(page.getByRole("dialog", { name: "New work" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog", { name: "New work" }), "what is open goes first").toHaveCount(0);
  await expect(state(page)).toHaveText(SPEAKS);
  await page.keyboard.press("Escape");
  await expect(state(page)).toHaveText(LISTENS);
  expect(await read(page)).toEqual(["One.", "Three."]);
  await speaksWith(page, "Agenity");
});

test("who looks at another chat reads with whom they speak, and can go on there", async ({ page }) => {
  await nobodySpeaks(page);
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await page.getByTestId("chat-row").filter({ hasText: "Tech Lead" }).click();
  await expect(page.getByTestId("conversation")).toContainText("You are speaking with Agenity.");
  await expect(box(page)).toHaveAttribute("placeholder", "Say what you want");
  await speaksWith(page, "Agenity");
  await page.getByRole("button", { name: "Speak here instead" }).click();
  await speaksWith(page, "lead");
  await expect(box(page)).toHaveAttribute("placeholder", LISTENS);
  await expect(page.getByTestId("conversation")).not.toContainText("You are speaking with");
  await expect(wave(page)).toHaveAttribute("aria-pressed", "true");
});

test("without Agenity itself there is only the microphone", async ({ page }) => {
  api.itself = null;
  await withVoice(page);
  await page.goto(api.url + "/app/#chat");
  await expect(page.getByTestId("talk-aloud")).toBeVisible();
  await expect(wave(page)).toHaveCount(0);
});

test("what is left of its own sound does not interrupt it", () => {
  let reads = true, began = 0;
  const all = [silence(1), voice(2, 0.012), silence(1)].flatMap((p) => [...p]);
  const run = () => { began = 0; const take = sentences({ pause: 0.8, over: () => reads, onStart: () => began++, onSentence() {} }); for (let i = 0; i + 1024 <= all.length; i += 1024) take(Float32Array.from(all.slice(i, i + 1024))); return began; };
  expect(run()).toBe(0);
  reads = false;
  expect(run(), "the same sound counts when nobody is read out").toBe(1);
});
