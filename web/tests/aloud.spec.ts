// The conversation aloud in the Chat, in a browser with a voice (browser-voice.ts).
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { runInNewContext } from "node:vm";
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { paleTexts } from "./contrast";
import { agenity, dashboard, endAll, listening as listens, notBuilt, soon, types } from "./program";
import { MICROPHONE, silence, voice, withVoice } from "./browser-voice";
import { sentences, wav } from "../src/lib/speech.js";

let api: StandIn;
let sent: string[];
let pageErrors: string[];

test.use(MICROPHONE);
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.messages = [from("lead", "An old message.")];
  sent = []; pageErrors = [];
  page.on("pageerror", (e) => pageErrors.push(e.message));
  await page.route("**/api/v1/chats/lead/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    const { body } = route.request().postDataJSON();
    sent.push(body);
    api.messages.push({ ...from("operator", body), delivered: ["lead"] });
    return route.fulfill({ status: 201, json: {} });
  });
});
test.afterEach(async () => {
  await api.close();
  await endAll();
  expect(pageErrors, "errors on the page").toEqual([]);
});

const LISTENS = "Listening", OFF = "Your microphone is off";
const LISTENS_NOW = "Our voice does not answer, so your browser listens now. Please say that again.";
let n = 0;
const from = (author: string, body: string, more: object = {}) => ({ id: `t${++n}`, author, body, created_at: new Date(Date.now() + n).toISOString(), ...more });

/** Opens the Chat in a browser that can hear and speak, or only one of them. */
async function talk(page: Page, can: { hears?: boolean; speaks?: boolean } = {}) {
  await opens(page, can);
  await page.getByRole("tab", { name: "Chat" }).click();
  if (!(await page.getByTestId("conversation").isVisible())) await page.getByTestId("chat-row").filter({ hasText: "An old message." }).or(page.getByTestId("conversation")).first().click();
  await expect(page.getByTestId("message")).toContainText("An old message.");
}
async function opens(page: Page, { hears = true, speaks = true } = {}) {
  await withVoice(page, { hears, speaks });
  await page.goto(api.url + "/app/#chat");
}
const button = (page: Page) => page.getByTestId("talk-aloud");
const state = (page: Page) => page.getByTestId("talk-state");
const box = (page: Page) => page.getByTestId("chat-box");
/** What the person has to know, above the message box. */
const note = (page: Page) => page.getByTestId("talk-line");
const speaking = (page: Page, more = {}) => expect(page.locator("[data-hears]"), "the person is heard").toHaveCount(1, more);
const hears = (page: Page, ...parts: string[]) => page.evaluate((p) => (window as any).ears.at(-1).hears(...p), parts);
const listening = (page: Page) => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).length);
const read = (page: Page) => page.evaluate(() => (window as any).read);
const ends = (page: Page) => page.evaluate(() => (window as any).speechSynthesis.ends());
const comes = (_: Page, ...all: object[]) => { api.messages.push(...all); api.news(); };

for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`what a person says goes to the lead, and its answer is read out, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    await talk(page);
    await button(page).click();
    await expect(state(page)).toHaveText(LISTENS);
    await expect(box(page), "the empty box says it").toHaveAttribute("placeholder", LISTENS);
    await hears(page, "Make a page");
    await hears(page, "Make a page", "for my shop");
    expect(sent, "nobody has paused yet").toEqual([]);
    await page.screenshot({ path: info.outputPath("aloud.png") });
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await expect.poll(() => sent, "after a pause").toEqual(["Make a page for my shop"]);
    await expect(page.getByTestId("chat-box")).toHaveValue("");
    expect(await read(page), "neither the old message nor the own one").toEqual([]);

    await comes(page, { ...from("lead", "Write the page"), delivered: ["helper"] }, from("lead", "A new lead goes on with this.", { kind: "alert:shift" }), from("lead", "**What** is the name of the shop?\n\n- I suggest `Blue`."));
    await expect(state(page)).toHaveText("Your lead speaks");
    expect(await read(page), "only what is for the person").toEqual(["What is the name of the shop?"]);
    expect(await listening(page), "it does not hear itself").toBe(0);
    await ends(page);
    await expect.poll(() => read(page)).toEqual(["What is the name of the shop?", "I suggest Blue."]);
    await ends(page);
    await expect(state(page)).toHaveText(/^Listening/);
    expect(await listening(page)).toBe(1);

    await button(page).click();
    expect(await listening(page), "it listens only while the person wants it").toBe(0);
    await expect(state(page)).toHaveText("");
  });
}

test("what Agenity says at once for somebody at work is read out, and then the answer", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await hears(page, "How far is it?");
  await expect.poll(() => sent).toEqual(["How far is it?"]);
  const asked = api.messages.at(-1);
  asked.at_once = { text: "It is in work.", by: "Agenity", at: new Date().toISOString() };
  api.news();
  await expect.poll(() => read(page)).toEqual(["It is in work."]);
  await ends(page);
  comes(page, from("lead", "It is done.", { answers: asked.id }));
  await expect.poll(() => read(page)).toEqual(["It is in work.", "It is done."]);
});

test("a person can stop the reading, and then speaks at once", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await comes(page, from("lead", "One. Two. Three."), from("lead", "And four."));
  await expect(state(page)).toHaveText("Your lead speaks");
  await page.getByRole("button", { name: "Stop reading" }).click();
  await expect(state(page)).toHaveText(/^Listening/);
  expect(await read(page)).toEqual(["One."]);
  await hears(page, "Go on");
  await expect.poll(() => sent).toEqual(["Go on"]);
});

test("what is typed in the Chat stays there while a person speaks", async ({ page }) => {
  await talk(page);
  await page.getByTestId("chat-box").fill("@helper look at");
  await button(page).click();
  await hears(page, "good");
  await hears(page, "good morning");
  await expect.poll(() => sent).toEqual(["good morning"]);
  await expect(page.getByTestId("chat-box")).toHaveValue("@helper look at");
});

test("the conversation goes on while the person looks at another tab, and at another agent", async ({ page }) => {
  api.sessions.push(agent("mia", { team: "blog" }));
  await talk(page);
  await button(page).click();
  await expect(button(page), "it is pressed while it listens").toHaveAttribute("aria-pressed", "true");
  await expect(button(page)).toHaveAccessibleName(/^Stop speaking with/);
  await page.getByRole("tab", { name: "Changes" }).click();
  await expect(page.getByTestId("chat-box")).toHaveCount(0);
  await hears(page, "Make a page");
  await expect.poll(() => sent).toEqual(["Make a page"]);
  await comes(page, from("lead", "What is its name?"));
  await expect.poll(() => read(page)).toEqual(["What is its name?"]);
  await ends(page);
  await page.getByRole("tab", { name: "Chat" }).click();
  await expect(state(page)).toHaveText(/^Listening/);
  await page.getByTestId("chat-row").filter({ hasText: "No messages yet" }).click();
  await expect(button(page), "it can go on with the other one").toHaveAccessibleName("Speak with your lead");
  await expect(page.getByTestId("conversation")).toContainText("You are speaking with the lead of shop.");
  expect(await listening(page)).toBe(1);
  await button(page).click();
  await expect(state(page)).toHaveAttribute("data-with", "mia");
  expect(await listening(page), "with one at a time").toBe(1);
  await button(page).click();
  expect(await listening(page), "the microphone ends it too").toBe(0);
  await expect(state(page)).toHaveAttribute("data-with", "");
});

test("what did not arrive can be sent again", async ({ page }) => {
  await talk(page);
  await button(page).click();
  let full = true;
  await page.route("**/api/v1/chats/lead/messages", (route) => (full && route.request().method() === "POST" ? route.fulfill({ status: 500, json: { error: "The disk is full." } }) : route.fallback()));
  await hears(page, "Make a page");
  await expect(page.getByTestId("message").last()).toContainText("Make a page");
  await expect(page.getByTestId("message").last(), "its bubble says so").toContainText("Not sent. The disk is full.");
  expect(sent).toEqual([]);
  full = false;
  await page.getByRole("button", { name: "Send it again" }).click();
  await expect.poll(() => sent).toEqual(["Make a page"]);
  await expect(page.getByRole("button", { name: "Send it again" })).toHaveCount(0);
});

test("the browser ends after a silence, and the sentence goes on", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await hears(page, "Make it");
  await page.evaluate(() => (window as any).ears.at(-1).onend());
  expect(await listening(page)).toBe(2); // the stand-in of the first one never says that it is off
  await hears(page, "blue");
  await expect.poll(() => sent).toEqual(["Make it blue"]);
});

test("a phone that says a result again, longer, sends the words once", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await hears(page, "make", "make a", "Make a page", "for the shop");
  await expect.poll(() => sent).toEqual(["Make a page for the shop"]);
});

test("it does not listen for ever when nobody speaks, and again after an answer", async ({ page }) => {
  await page.clock.install();
  await talk(page);
  await button(page).click();
  await expect(state(page)).toHaveText(/^Listening/);
  await page.clock.runFor(61_000);
  await expect(note(page)).toHaveText("Nobody has spoken for a minute, so your microphone is off.");
  await expect(state(page)).toHaveText(OFF);
  expect(await listening(page)).toBe(0);
  await comes(page, from("lead", "Done."));
  await expect.poll(() => read(page)).toEqual(["Done."]);
  await ends(page);
  await expect(state(page)).toHaveText(/^Listening/);
  await page.clock.runFor(61_000);
  await expect(button(page)).toHaveAccessibleName("Turn your microphone on");
  await button(page).click();
  expect(await listening(page)).toBe(1);
  await expect(note(page)).toHaveCount(0);
});

test("without the right to the microphone the page says so, and still reads", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await page.evaluate(() => (window as any).ears.at(-1).onerror({ error: "not-allowed" }));
  await expect(note(page)).toHaveText("The browser may not use the microphone. Allow it in the address bar, then try again.");
  await expect(state(page)).toHaveText(OFF);
  await comes(page, from("lead", "Done."));
  await expect.poll(() => read(page)).toEqual(["Done."]);
  await ends(page);
  await expect(note(page)).toHaveText(/may not use the microphone/);
  await button(page).click();
  await expect(note(page)).toHaveCount(0);
  await expect(state(page)).toHaveText(/^Listening/);
});

test("a browser that cannot listen reads only, and one that can do neither offers nothing", async ({ page, browser }) => {
  await talk(page, { hears: false });
  await expect(button(page)).toHaveText("Read answers aloud");
  await button(page).click();
  await expect(button(page)).toHaveAttribute("aria-pressed", "true");
  const other = await browser.newPage();
  await talk(other, { hears: false, speaks: false });
  await expect(button(other)).toHaveCount(0);
  await other.close();
  await comes(page, from("lead", "Done."));
  await expect(box(page)).toHaveAttribute("placeholder", "Your lead speaks");
  await ends(page);
  await expect(box(page)).toHaveAttribute("placeholder", "Message your Tech Lead");
});


for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`a person speaks to the lead from the first screen on, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    api.sessions = []; api.messages = [];
    api.claude = [{ id: "c1", label: "my account" }];
    await opens(page);
    const start = page.getByTestId("ws-start"), field = start.getByRole("textbox");
    await field.fill("A website.");
    await start.getByRole("button", { name: "Speak instead of typing" }).click();
    await hears(page, "It is for");
    await expect(field).toHaveValue("A website. It is for");
    await page.screenshot({ path: info.outputPath("aloud.png") });
    expect(await paleTexts(page, "[data-testid=\"ws-start\"]")).toEqual([]);
    await hears(page, "It is for my shop");
    await expect(field).toHaveValue("A website. It is for my shop");
    await expect.poll(() => page.evaluate(() => (window as any).ears.length), "after a pause it goes on").toBe(2);
    await hears(page, "with a menu");
    await expect(field, "nothing is sent by itself here").toHaveValue("A website. It is for my shop with a menu");
    expect(api.launched).toEqual([]);
    await start.getByRole("button", { name: "Send" }).click();
    await expect(button(page), "the conversation goes on aloud").toHaveAccessibleName(/^Stop speaking with/);
    expect(api.launched[0].goal).toBe("A website. It is for my shop with a menu");
    expect(await listening(page)).toBe(1);
    await comes(page, from("lead", "What is its name?"));
    await expect.poll(() => read(page)).toEqual(["What is its name?"]);
  });
}

test("who typed the first message is not read to", async ({ page }) => {
  api.sessions = []; api.messages = [];
  api.claude = [{ id: "c1", label: "my account" }];
  await opens(page);
  await page.getByTestId("ws-start").getByRole("textbox").fill("A website");
  await page.getByTestId("ws-start").getByRole("button", { name: "Send" }).click();
  await expect(button(page)).toHaveAttribute("aria-pressed", "false");
  expect(await listening(page)).toBe(0);
});

/** What the page asks the service of the installation, which writes down and reads out. */
async function service(page: Page, words: string, fails = { listen: false, say: "" }) {
  api.voice.listen = api.voice.speak = { voice: "provider:voice", place: "service", name: "Our voice", languages: ["en"], state: "ready" };
  const heard: { language: string | null; sound: Buffer }[] = [], said: string[] = [];
  await page.route("**/api/v1/speech/listen*", (route) => {
    heard.push({ language: new URL(route.request().url()).searchParams.get("language"), sound: route.request().postDataBuffer()! });
    return fails.listen ? route.fulfill({ status: 502, json: { error: "Our voice does not answer." } }) : route.fulfill({ json: { text: words } });
  });
  await page.route("**/api/v1/speech/say", (route) => {
    const { text } = route.request().postDataJSON();
    if (text === fails.say) return route.fulfill({ status: 502, json: { error: "Our voice does not answer." } });
    said.push(text);
    return route.fulfill({ contentType: "audio/mpeg", body: Buffer.from(wav(voice(0.7))) });
  });
  return { heard, said, fails };
}

for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`the service of the installation listens and reads, in a browser that can do neither, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    const { heard, said } = await service(page, "Make a page for my shop.");
    await talk(page, { hears: false, speaks: false });
    await button(page).click();
    await expect(state(page)).toHaveText(LISTENS);
    await speaking(page);
    await page.screenshot({ path: info.outputPath("aloud.png") });
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await expect.poll(() => sent).toEqual(["Make a page for my shop."]);
    const all = heard.at(-1)!, seconds = (all.sound.length - 44) / 32000;
    expect(all.language).toBe("en");
    expect(all.sound.toString("latin1", 0, 4) + all.sound.readUInt32LE(24)).toBe("RIFF16000");
    expect(seconds, "the sentence with a little silence around it").toBeGreaterThan(1.5);
    expect(seconds).toBeLessThan(2.8);
    await comes(page, from("lead", "What is its name? And which colour?"));
    await expect(state(page)).toHaveText("Your lead speaks");
    await expect(state(page)).toHaveText(LISTENS);
    expect(said).toEqual(["What is its name?", "And which colour?"]);
  });
}

const HOLD = "Hold to talk", LETGO = "Let go to send";
const holding = (page: Page) => page.addInitScript(() => localStorage.setItem("ws-voice-hold", "1"));
for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`hold to record: a pause sends nothing, letting go does, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    await holding(page);
    await talk(page);
    await button(page).click();
    await expect(state(page)).toHaveText(HOLD);
    expect(await listening(page), "nobody listens yet").toBe(0);
    await page.keyboard.down("Space");
    await expect(state(page)).toHaveText(LETGO);
    await page.screenshot({ path: info.outputPath("hold.png") });
    expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
    await hears(page, "Make a page");
    await page.waitForTimeout(1800); // longer than the pause that ends a sentence otherwise
    expect(sent).toEqual([]);
    await page.evaluate(() => { (window as any).ears.at(-1).last = "Make a page for my shop."; });
    await page.keyboard.up("Space");
    await expect.poll(() => sent, "with the last words, which come late").toEqual(["Make a page for my shop."]);
    await expect(state(page)).toHaveText(HOLD);
    expect(await listening(page)).toBe(0);

    await comes(page, from("lead", "What is its name? And which colour?"));
    await expect(state(page)).toHaveText("Your lead speaks");
    const hold = page.getByRole("button", { name: "Hold to talk" });
    await hold.hover(); await page.mouse.down();
    await expect(state(page), "who speaks is not read to").toHaveText(LETGO);
    expect(await listening(page)).toBe(1);
    await page.waitForTimeout(700);
    await page.mouse.up();
    await expect(note(page)).toHaveText("Nothing was heard.");
    await expect(state(page)).toHaveText(HOLD);
    expect(await read(page)).toEqual(["What is its name?"]);
    await hold.focus(); await page.keyboard.press("Enter");
    await expect(state(page), "who cannot hold presses twice").toHaveText(LETGO);
    await hears(page, "Blue");
    await page.keyboard.press("Enter");
    await expect.poll(() => sent).toEqual(["Make a page for my shop.", "Blue"]);
    await hold.click();
    await expect(state(page), "a tap ends it").toHaveAttribute("data-with", "");
    await expect(button(page)).toHaveAccessibleName("Speak with your lead");
  });
}

test("hold to record leaves the space bar to a field where a person types", async ({ page }) => {
  await holding(page);
  await talk(page);
  await button(page).click();
  const field = page.getByRole("textbox").last();
  await field.fill("");
  await field.pressSequentially("a b");
  await expect(field).toHaveValue("a b");
  await expect(state(page)).toHaveText(HOLD);
});

test("hold to record with the service: pressed again at once, and when it fails after the end", async ({ page }) => {
  await holding(page);
  const { heard, fails } = await service(page, "Make a page for my shop.");
  await talk(page);
  await button(page).click();
  await expect(state(page)).toHaveText(HOLD);
  const hold = page.getByRole("button", { name: "Hold to talk" });
  await hold.hover(); await page.mouse.down();
  await page.waitForTimeout(3500);
  await expect(page.getByTestId("saying").locator(".bubble"), "one reads it").toHaveText("Make a page for my shop.");
  expect(sent, "a pause ends nothing").toEqual([]);
  await page.mouse.up();
  await expect.poll(() => sent.splice(0)).toEqual(["Make a page for my shop."]);
  await expect(page.getByTestId("saying")).toHaveCount(0);
  fails.listen = true;
  await page.mouse.down();
  await page.waitForTimeout(3500);
  const before = heard.length;
  await page.mouse.up();
  await expect(note(page)).toHaveText(LISTENS_NOW);
  await expect(state(page)).toHaveText(HOLD);
  expect(await listening(page), "nobody holds it").toBe(0);
  expect([heard.length, sent]).toEqual([before + 1, []]);
  await page.mouse.down();
  await hears(page, "One");
  await page.mouse.up(); await page.mouse.down();
  await hears(page, "Two");
  await page.mouse.up();
  await expect.poll(() => sent, "each in its turn").toEqual(["One", "Two"]);
});

test("the browser helps when the service does not answer", async ({ page }) => {
  const { heard, said } = await service(page, "", { listen: true, say: "And which colour?" });
  await talk(page);
  await button(page).click();
  await expect(note(page)).toHaveText(LISTENS_NOW);
  await expect(state(page)).toHaveText(LISTENS);
  const asked = heard.length;
  expect(asked, "it is not asked again and again").toBeLessThan(6);
  await hears(page, "Make a page");
  await expect.poll(() => sent).toEqual(["Make a page"]);
  await expect(note(page), "it is over").toHaveCount(0);
  await expect(state(page)).toHaveText(LISTENS);
  await comes(page, from("lead", "What is its name? And which colour?"));
  // Its ear is left alone for a minute, and its voice still reads, until that does not answer either.
  await expect.poll(() => read(page)).toEqual(["And which colour?"]);
  expect([said, heard.length]).toEqual([["What is its name?"], asked]);
  await ends(page);
  await comes(page, from("lead", "Tell me."));
  await expect.poll(() => read(page), "now the browser reads all of it").toEqual(["And which colour?", "Tell me."]);
  expect([said, heard.length]).toEqual([["What is its name?"], asked]);
});

test("the browser reads the rest when the service stops in the middle", async ({ page }) => {
  const { said } = await service(page, "", { listen: false, say: "And which colour?" });
  await talk(page);
  await button(page).click();
  await comes(page, from("lead", "What is its name? And which colour?"));
  await expect.poll(() => read(page)).toEqual(["And which colour?"]);
  expect(said).toEqual(["What is its name?"]);
});

test("a browser that cannot listen says that the service does not answer, and tries again", async ({ page }) => {
  const { fails } = await service(page, "Make a page.", { listen: true, say: "" });
  await talk(page, { hears: false });
  await button(page).click();
  await expect(note(page)).toHaveText("Our voice does not answer. Try again in a moment.");
  fails.listen = false;
  await button(page).click();
  await expect(note(page), "it is left alone for a minute").toHaveText("Our voice does not answer. Try again in a moment.");
});

test("the browser listens to a language that the service does not know", async ({ page }) => {
  await service(page, "");
  api.voice.listen.languages = ["fr"];
  await talk(page);
  await button(page).click();
  await expect.poll(() => listening(page)).toBe(1);
});

test("without a microphone, or without the right to use it, the page says so", async ({ page }) => {
  await service(page, "");
  await page.addInitScript(() => { navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException("no", (window as any).why ?? "NotAllowedError")); });
  await talk(page);
  await button(page).click();
  await expect(note(page)).toHaveText("The browser may not use the microphone. Allow it in the address bar, then try again.");
  await page.evaluate(() => { (window as any).why = "NotFoundError"; });
  await button(page).click();
  await expect(note(page)).toHaveText("There is no microphone.");
});

test("the first message is spoken to the service", async ({ page }) => {
  api.sessions = []; api.messages = [];
  api.claude = [{ id: "c1", label: "my account" }];
  await service(page, "It is for my shop.");
  await opens(page, { hears: false });
  const start = page.getByTestId("ws-start");
  await start.getByRole("textbox").fill("A website.");
  await start.getByRole("button", { name: "Speak instead of typing" }).click();
  await expect(start.getByRole("status")).toContainText("You are speaking. Our voice turns your speech into text.");
  await expect(start.getByRole("button", { name: "Send" }), "words are still to come").toBeDisabled();
  await expect(start.getByRole("textbox")).toHaveValue("A website. It is for my shop.");
  await start.getByRole("button", { name: "Send" }).click();
  await expect(button(page)).toHaveAccessibleName(/^Stop speaking with/);
  expect(api.launched[0].goal).toBe("A website. It is for my shop.");
});

test("what is a sentence", () => {
  const said = (...parts: Float32Array[]) => {
    const all = Float32Array.from(parts.flatMap((p) => [...p])), found: (number | null)[] = [];
    const take = sentences({ onStart() {}, onSentence: (s: Float32Array | null) => found.push(s && Math.round(s.length / 1600) / 10) });
    for (let i = 0; i + 1024 <= all.length; i += 1024) take(all.slice(i, i + 1024));
    return found;
  };
  const fan = (seconds: number, loud: number) => Float32Array.from({ length: seconds * 16000 }, (_, i) => loud * Math.sin(i * 0.7) * (0.9 + 0.1 * Math.sin(i * 0.013)));
  const over = (a: Float32Array, b: Float32Array) => a.map((v, i) => v + (b[i] ?? 0));
  const one = said(silence(1), voice(2), silence(2));
  expect(one.length).toBe(1);
  expect(one[0]).toBeGreaterThan(2); expect(one[0]).toBeLessThan(3);
  expect(said(silence(1), voice(2), silence(0.8), voice(2), silence(2)).length, "a breath does not end it").toBe(1);
  expect(said(silence(1), voice(2), silence(2), voice(1), silence(2)).length).toBe(2);
  expect(said(silence(1), voice(2, 0.02), silence(2)).length, "a quiet voice").toBe(1);
  expect(said(silence(3)), "nobody speaks").toEqual([]);
  expect(said(silence(1), voice(0.1), silence(2)), "a click does not even begin one").toEqual([]);
  expect(said(silence(1), voice(0.3), silence(2)).filter(Boolean).length, "a short yes").toBe(1);
  const street = said(over(Float32Array.from([...silence(4), ...voice(2), ...silence(3)]), fan(9, 0.02)));
  expect(street.filter(Boolean).length, "beside a fan").toBe(1);
  expect(said(silence(1), voice(130), silence(2)).length, "one that never ends is cut").toBe(2);
  const held: number[] = [], all = sentences({ whole: true, onStart() {}, onSentence: (x: Float32Array | null) => held.push(x ? x.length / 16000 : 0) });
  const long = Float32Array.from([...silence(1), ...voice(1), ...silence(3), ...voice(1)]);
  for (let i = 0; i + 1024 <= long.length; i += 1024) all(long.slice(i, i + 1024));
  expect(held, "who holds the button may think").toEqual([]);
  all.finish();
  expect(held.length).toBe(1); expect(held[0]).toBeGreaterThan(4.5);
});

test.describe("who speaks is measured against the room", () => {
  const noise = (seconds: number, loud: number) => Float32Array.from({ length: seconds * 16000 }, (_, i) => loud * Math.sin(i * i * 0.37) * Math.SQRT2);
  const over = (a: Float32Array, b: Float32Array) => a.map((v, i) => v + (b[i] ?? 0));
  const joined = (...parts: Float32Array[]) => Float32Array.from(parts.flatMap((p) => [...p]));
  /** The seconds of each message, null for what was too short; reads says when something is read out. */
  const heard = (all: Float32Array, reads = (_: number) => false) => {
    const found: (number | null)[] = []; let at = 0, began = 0;
    const take = sentences({ pause: 2, over: () => reads(at), onStart: () => began++, onSentence: (s: Float32Array | null) => found.push(s && s.length / 16000) });
    for (let i = 0; i + 1024 <= all.length; i += 1024) { at = i / 16000; take(all.slice(i, i + 1024)); }
    return { found, began, messages: found.filter((s) => s !== null) as number[] };
  };
  const ROOM = 0.0002; // the hiss of a microphone in a quiet room

  test("a quiet voice is one message, with its first and its last word", () => {
    const { messages } = heard(over(joined(silence(5), voice(2, 0.004), silence(1), voice(2, 0.003), silence(3)), noise(13, ROOM)));
    expect(messages.length).toBe(1);
    expect(messages[0]).toBeGreaterThan(5); expect(messages[0]).toBeLessThan(6);
  });

  test("who becomes quieter is heard to the end", () => {
    const { messages } = heard(over(joined(silence(5), voice(1, 0.1), voice(3, 0.03), silence(3)), noise(12, ROOM)));
    expect(messages.length).toBe(1);
    expect(messages[0]).toBeGreaterThan(4);
    // A twentieth of it is somebody else, or something else: what was said is sent, and does not wait for that.
    const far = heard(over(joined(silence(5), voice(1, 0.1), voice(3, 0.005), silence(3)), noise(12, ROOM))).messages;
    expect(far.length).toBe(1);
    expect(far[0]).toBeLessThan(2);
    // A bang before the first word is not the person.
    const bang = heard(over(joined(silence(5), noise(0.06, 0.9), silence(1), voice(3, 0.003), silence(3)), noise(13, ROOM))).messages;
    expect(bang.length).toBe(1);
    expect(bang[0]).toBeGreaterThan(3);
  });

  test("who speaks in the moment in which the microphone opens loses no word", () => {
    const { messages } = heard(over(joined(voice(2, 0.004), silence(3)), noise(5, ROOM)));
    expect(messages.length).toBe(1);
    expect(messages[0]).toBeGreaterThan(1.9);
  });

  test("who speaks without a pause does not become the room", () => {
    const flow = voice(30, 0.004).map((_, i) => 0.004 * Math.sin(i * 0.06) * (0.6 + 0.4 * Math.sin(i * 0.0012)));
    const { messages } = heard(over(joined(silence(5), flow, silence(3)), noise(38, ROOM)));
    expect(messages.length).toBe(1);
    expect(messages[0]).toBeGreaterThan(30);
  });

  test("a quiet short yes counts, a click and a keyboard do not", () => {
    expect(heard(over(joined(silence(5), voice(0.3, 0.004), silence(3)), noise(8, ROOM))).messages.length).toBe(1);
    const click = noise(0.02, 0.2), typing = joined(...Array.from({ length: 80 }, (_, i) => joined(click, silence(0.08 + 0.01 * (i % 7)))));
    expect(heard(over(joined(silence(5), click, silence(3)), noise(8, ROOM))).messages, "a click").toEqual([]);
    expect(heard(over(joined(silence(5), typing, silence(3)), noise(17, ROOM))).messages, "a keyboard").toEqual([]);
  });

  test("a fan that starts is no message, and who speaks beside it is one", () => {
    const fan = noise(30, 0.01).map((v, i) => v * Math.min(1, Math.max(0, i / 16000 - 5) / 3));
    expect(heard(fan).messages, "nobody speaks").toEqual([]);
    const { messages } = heard(over(joined(silence(20), voice(2, 0.06), silence(5)), fan));
    expect(messages.length, "who speaks beside it").toBe(1);
    expect(messages[0]).toBeLessThan(3);
  });

  test("the page does not hear itself, and hears a quiet person soon after", () => {
    const own = joined(silence(5), voice(2, 0.012), silence(1), voice(0.4, 0.004), silence(4)), reads = (at: number) => at < 8;
    expect(heard(over(own, noise(12, ROOM)), reads).began, "neither while it reads nor by the sound that is left").toBe(0);
    expect(heard(over(joined(own, voice(1, 0.004), silence(3)), noise(16, ROOM)), reads).messages.length, "a quiet person").toBe(1);
    expect(heard(over(joined(silence(5), voice(2, 0.1), silence(3)), noise(10, ROOM)), () => true).messages.length, "a loud one interrupts").toBe(1);
  });
});

test("the sound of the microphone is made smaller without tones that nobody made", () => {
  /** How loud a tone comes out, against how it went in, and how much of it is another tone. */
  const through = (rate: number, tone: number) => {
    const pieces: Float32Array[] = [];
    let Ear: any;
    runInNewContext(readFileSync(new URL("../public/ear.worklet.js", import.meta.url), "utf8"), {
      sampleRate: rate, registerProcessor: (_: string, c: any) => { Ear = c; },
      AudioWorkletProcessor: class { port = { postMessage: (p: Float32Array) => pieces.push(p) }; },
    });
    const ear = new Ear(), x = Float32Array.from({ length: rate }, (_, i) => Math.sin(2 * Math.PI * tone * i / rate));
    for (let i = 0; i < x.length; i += 128) ear.process([[x.subarray(i, i + 128)]]);
    expect(pieces.every((p) => p.length === 1024)).toBe(true);
    expect(pieces.length, "a second is 15 pieces of 64 ms").toBe(15);
    const y = pieces.flatMap((p) => [...p]).slice(1000, 13800), wave = (f: (x: number) => number) => 2 * y.reduce((n, v, i) => n + v * f(2 * Math.PI * tone * i / 16000), 0) / y.length;
    const all = 2 * y.reduce((n, v) => n + v * v, 0) / y.length, own = wave(Math.cos) ** 2 + wave(Math.sin) ** 2;
    return { own: Math.sqrt(own), other: Math.sqrt(Math.max(0, all - own)), all: Math.sqrt(all) };
  };
  for (const rate of [48000, 44100, 96000]) {
    for (const tone of [200, 1000, 4000, 6500]) {
      const { own, other } = through(rate, tone);
      expect(Math.abs(own - 1), `${tone} Hz stays as loud, from ${rate}`).toBeLessThan(0.03);
      expect(other, `${tone} Hz brings no other tone, from ${rate}`).toBeLessThan(0.01);
    }
    for (const tone of [9000, 12000, 15000]) expect(through(rate, tone).all, `${tone} Hz is gone, from ${rate}`).toBeLessThan(0.01);
  }
});

test("the real program passes the sound on, and keeps the key", async ({ page }) => {
  test.skip(notBuilt, "the program is not built");
  const KEY = "the-key-of-the-voice", asked: { path: string; key?: string; body: Buffer }[] = [];
  const voicePort = await listens(createServer(async (req, res) => {
    const parts: Buffer[] = [];
    for await (const part of req) parts.push(part as Buffer);
    asked.push({ path: req.url!, key: req.headers.authorization, body: Buffer.concat(parts) });
    if (req.url!.endsWith("/transcriptions")) return res.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify({ text: "Make a page." }));
    res.writeHead(200, { "content-type": "audio/mpeg" }).end(Buffer.from(wav(voice(0.7))));
  }));
  const register = mkdtempSync(join(tmpdir(), "agenity-register-"));
  try {
    writeFileSync(join(register, "key"), KEY + "\n");
    writeFileSync(join(register, "voice.yaml"), `version: agenity.org/v1
kind: provider
id: voice
name: Our voice
account: voice-key
offers: {openai-audio: "http://127.0.0.1:${voicePort}/v1"}
speech: {listen: ear, speak: mouth, voices: [anna], languages: [en]}
key_file: ${join(register, "key")}
`);
    const a = await agenity("local", { AGENITY_REGISTER_DIR: register }), seen: string[] = [];
    page.on("response", async (r) => { if (/json|script|html/.test(r.headers()["content-type"] || "")) seen.push(await r.text().catch(() => "")); });
    await dashboard(page, a, `http://127.0.0.1:${a.port}`);
    await page.getByRole("tab", { name: "Chat" }).click();
    await button(page).click(soon);
    await speaking(page, soon);
    await expect(page.getByTestId("message").last()).toContainText("Make a page.", soon);
    const [sound] = asked;
    expect([sound.path, sound.key]).toEqual(["/v1/audio/transcriptions", "Bearer " + KEY]);
    for (const part of ["name=\"model\"\r\n\r\near\r\n", "name=\"language\"\r\n\r\nen\r\n", "RIFF"]) expect(sound.body.toString("latin1")).toContain(part);
    // The agent answers with its tool, as every agent does.
    await page.getByRole("tab", { name: "Agents" }).click();
    const call = { jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "agenity.send_to_session", arguments: { name: "operator", body: "What is its name?" } } };
    await types(page, a, "answered", `u=\${CHEPHERD_MCP_URL%/ws}; curl -s -H "authorization: Bearer $CHEPHERD_TOKEN" -H "content-type: application/json" -d '${JSON.stringify(call)}' "http\${u#ws}"`);
    await expect.poll(() => asked.filter((x) => x.path === "/v1/audio/speech").map((x) => JSON.parse(x.body.toString()).input), soon).toEqual(["What is its name?"]);
    await expect(state(page)).toHaveText(LISTENS, soon);
    expect(seen.join("\n"), "the key stays in the daemon").not.toContain(KEY);
    expect(seen.length).toBeGreaterThan(5);
  } finally { rmSync(register, { recursive: true, force: true }); }
});
