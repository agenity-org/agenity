// The sound wave of the message box: a live conversation with Agenity itself (docs/adr/0019), in a
// browser with a voice (browser-voice.ts). Its microphone hears one sentence after a second.
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { MICROPHONE, silence, voice, withVoice } from "./browser-voice";
import { paleTexts } from "./contrast";
import { sentences, wav } from "../src/lib/speech.js";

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
    const to = decodeURIComponent(route.request().url().split("/").at(-2)!), { body } = route.request().postDataJSON();
    sent.push(`${to}: ${body}`);
    api.messages.push({ ...from("operator", body), delivered: [to] });
    return route.fulfill({ status: 201, json: {} });
  });
});
test.afterEach(() => api.close());

let n = 0;
const from = (author: string, body: string, more: object = {}) => ({ id: `w${++n}`, author, body, created_at: new Date(Date.now() + n).toISOString(), ...more });
const comes = (...all: object[]) => { api.messages.push(...all as any[]); api.news(); };
const wave = (page: Page) => page.getByTestId("talk-live");
const line = (page: Page) => page.getByTestId("talk-aloud-state");
const state = (page: Page) => line(page).getByRole("status");
const hears = (page: Page, ...parts: string[]) => page.evaluate((p) => (window as any).ears.at(-1).hears(...p), parts);
const listening = (page: Page) => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).length);
const read = (page: Page) => page.evaluate(() => (window as any).read);
const ends = (page: Page) => page.evaluate(() => (window as any).speechSynthesis.ends());
const LISTENS = "Listening. A short pause sends what you said.";

async function opens(page: Page, can = { hears: true, speaks: true }, chat = "Tech Lead") {
  await withVoice(page, can);
  await page.goto(api.url + "/app/");
  await page.getByTestId("chat-row").filter({ hasText: chat }).click();
  await expect(page.getByRole("heading", { name: chat })).toBeVisible();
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
    await expect(page.getByRole("heading", { name: "Agenity" })).toBeVisible();
    await expect(wave(page)).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByTestId("talk-aloud"), "with Agenity one button is enough").toHaveCount(0);
    await expect(line(page)).toContainText("Speaking with Agenity");
    await expect(state(page)).toHaveText(LISTENS);
    const at = Date.now();
    await hears(page, "How far is my shop");
    await expect.poll(() => sent, { intervals: [20] }).toEqual(["Agenity: How far is my shop"]);
    expect(Date.now() - at, "a live conversation does not wait long").toBeLessThan(1350);
    await expect(state(page)).toHaveText("Agenity thinks.");
    await page.screenshot({ path: info.outputPath("chat-live.png") });
    expect(await paleTexts(page, '[data-testid="talk-aloud-state"]')).toEqual([]);

    // Who is speaking is not cut off by an answer. It is read when they have finished.
    await hears(page, "And one more");
    comes(from("Agenity", "The lead says that the shop is half done."));
    await page.waitForTimeout(400);
    expect(await read(page)).toEqual([]);
    await expect.poll(() => read(page)).toEqual(["The lead says that the shop is half done."]);
    expect(sent.at(-1)).toBe("Agenity: And one more");
    await expect(state(page)).toHaveText("Agenity speaks. You can interrupt.");
    await ends(page);
    await expect(state(page), "the second sentence has no answer yet").toHaveText("Agenity thinks.");

    // Agenity says its last words, then the lead has the microphone and a voice of its own.
    api.opensChat("lead");
    comes(from("Agenity", "Here is the lead of shop."));
    await expect.poll(() => read(page)).toHaveLength(2);
    await expect(line(page)).toContainText("Speaking with Agenity");
    await ends(page);
    await expect(line(page)).toContainText("Speaking with the lead of shop");
    await expect(page.getByRole("heading", { name: "Tech Lead" })).toBeVisible();
    await hears(page, "Make it blue");
    await expect.poll(() => sent.at(-1)).toBe("lead: Make it blue");
    comes(from("lead", "It is blue."));
    await expect.poll(() => read(page)).toHaveLength(3);
    expect(await page.evaluate(() => (window as any).pitch), "one hears who speaks").toEqual([1, 1, 0.8]);
    await ends(page);

    await page.getByRole("button", { name: "Back to Agenity" }).click();
    await expect(line(page)).toContainText("Speaking with Agenity");
    await expect(page.getByRole("heading", { name: "Agenity" })).toBeVisible();
    expect(await read(page), "nothing is read twice").toHaveLength(3);
    await wave(page).click();
    await expect(line(page)).toHaveCount(0);
    expect(await listening(page)).toBe(0);
  });
}

test("the microphone can be turned off in the middle, and Agenity is still heard", async ({ page }, info) => {
  await nobodySpeaks(page);
  await opens(page);
  const mute = page.getByTestId("chat-mute"), lineMute = page.getByTestId("talk-mute");
  await expect(mute, "there is nothing to turn off yet").toHaveCount(0);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  await mute.click();
  await expect(state(page)).toHaveText("Your microphone is off.");
  expect(await listening(page), "nobody listens").toBe(0);
  await expect(lineMute).toHaveText("Unmute");
  await page.screenshot({ path: info.outputPath("muted.png") });
  expect(await paleTexts(page, '[data-testid="talk-aloud-state"]')).toEqual([]);
  comes(from("Agenity", "The shop is ready."));
  await expect.poll(() => read(page)).toEqual(["The shop is ready."]);
  await ends(page);
  await expect(state(page), "it does not listen again by itself").toHaveText("Your microphone is off.");
  expect(await listening(page)).toBe(0);
  await lineMute.click();
  await expect(state(page)).toHaveText(LISTENS);
  await hears(page, "Thank you");
  await expect.poll(() => sent).toEqual(["Agenity: Thank you"]);
  await mute.click();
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
  await expect(page.getByRole("heading", { name: "Agenity" })).toBeVisible();
  await page.evaluate(() => (window as any).late());
  await page.waitForTimeout(100);
  expect(errors).toEqual([]);
});

test("the page says on what Agenity runs, in its chat and among the agents", async ({ page }, info) => {
  api.itself = { program: "Claude Code", model: "claude-sonnet-5-6", account: "my plan" };
  api.sessions = [];
  await opens(page, undefined, "Agenity");
  const runs = "Claude Code · claude-sonnet-5-6 · on my plan";
  await expect(page.getByTestId("conversation")).toContainText(runs);
  await page.getByRole("tab", { name: "Agents" }).click();
  const card = page.getByTestId("agent-itself");
  await expect(card).toContainText(runs);
  await expect(card).toContainText("Ready");
  await page.screenshot({ path: info.outputPath("agents.png") });
  await card.click();
  await expect(page.getByRole("heading", { name: "Agenity" })).toBeVisible();
  // With other agents it stands above them.
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.itself = { program: "Claude Code", state: "off", why: "its sign-in has ended" };
  await page.reload();
  await page.getByRole("tab", { name: "Agents" }).click();
  await expect(card).toContainText("It cannot answer now: its sign-in has ended");
});

test("who speaks into it interrupts Agenity", async ({ page }) => {
  await opens(page);
  await wave(page).click();
  await expect(state(page)).toHaveText(LISTENS);
  comes(from("Agenity", "This is the first thing. This is the second. This is the third."));
  await expect(state(page)).toHaveText("Agenity speaks. You can interrupt.");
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
  await expect(state(page)).toHaveText("Agenity speaks. You can interrupt.");
  await expect(state(page), "it is quiet at once").toHaveText("You are speaking.");
  await expect.poll(() => sent).toEqual(["Agenity: No, wait."]);
  expect(seconds, "the whole sentence").toBeGreaterThan(1.5);
  // Somebody else speaks with another voice of the same language.
  expect(said).toEqual([{ text: "This is long." }]);
  api.opensChat("lead");
  await expect(line(page)).toContainText("Speaking with the lead of shop", { timeout: 12_000 });
  comes(from("lead", "Hello."));
  await expect.poll(() => said.at(-1)).toEqual({ text: "Hello.", voice: "ef_two" });
});

test("without Agenity itself there is only the microphone", async ({ page }) => {
  api.itself = null;
  await withVoice(page);
  await page.goto(api.url + "/app/");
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
