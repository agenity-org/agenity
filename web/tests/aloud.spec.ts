// The conversation aloud in Talk. The browser of the tests has no microphone and no voice, so
// both are stand-ins here, in the form that browsers give them (Web Speech API).
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { paleTexts } from "./contrast";

let api: StandIn;
let sent: string[];
let pageErrors: string[];

test.use({ locale: "en-GB" });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  api.messages = [from("lead", "An old message.")];
  sent = []; pageErrors = [];
  page.on("pageerror", (e) => pageErrors.push(e.message));
  await page.route("**/api/v1/teams/shop/messages", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    const { body } = route.request().postDataJSON();
    sent.push(body);
    api.messages.push({ ...from("operator", body), delivered: ["lead"] });
    return route.fulfill({ status: 201, json: {} });
  });
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, "errors on the page").toEqual([]);
});

let n = 0;
const from = (author: string, body: string, more: object = {}) => ({ id: `t${++n}`, author, body, created_at: new Date(Date.now() + n).toISOString(), ...more });

/** Opens Talk in a browser that can hear and speak, or only one of them. */
async function talk(page: Page, can: { hears?: boolean; speaks?: boolean } = {}) {
  await opens(page, can);
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(page.getByTestId("transcript-row")).toContainText("An old message.");
}
async function opens(page: Page, { hears = true, speaks = true } = {}) {
  await page.addInitScript(([hears, speaks]) => {
    localStorage.setItem("chepherd-token", "x");
    const w = window as any;
    w.ears = []; w.read = [];
    class Ear {
      on = false; onresult: any; onerror: any; onend: any; lang = "";
      constructor() { w.ears.push(this); }
      start() { this.on = true; }
      abort() { this.on = false; }
      hears(...parts: string[]) { this.onresult({ results: parts.map((transcript) => [{ transcript }]) }); }
    }
    Object.defineProperty(w, "SpeechRecognition", { value: undefined, configurable: true });
    Object.defineProperty(w, "webkitSpeechRecognition", { value: hears ? Ear : undefined, configurable: true });
    const voice = { now: null as any, speak(u: any) { if (u.text) { w.read.push(u.text); voice.now = u; u.onstart?.(); } }, cancel() { const u = voice.now; voice.now = null; u?.onend?.(); }, ends() { const u = voice.now; voice.now = null; u.onend(); } };
    Object.defineProperty(w, "speechSynthesis", { value: speaks ? voice : undefined, configurable: true });
  }, [hears, speaks]);
  await page.goto(api.url + "/app/");
}
const button = (page: Page) => page.getByTestId("talk-aloud");
const state = (page: Page) => page.getByTestId("talk-aloud-state").getByRole("status");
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
    await expect(state(page)).toHaveText("Listening. A short pause sends what you said.");
    await hears(page, "Make a page");
    await expect(page.getByTestId("transcript-compose")).toHaveValue("Make a page");
    await hears(page, "Make a page", "for my shop");
    expect(sent, "nobody has paused yet").toEqual([]);
    await page.screenshot({ path: info.outputPath("aloud.png") });
    expect(await paleTexts(page, ".compose")).toEqual([]);
    await expect.poll(() => sent, "after a pause").toEqual(["Make a page for my shop"]);
    await expect(page.getByTestId("transcript-compose")).toHaveValue("");
    expect(await read(page), "neither the old message nor the own one").toEqual([]);

    await comes(page, { ...from("lead", "Write the page"), delivered: ["helper"] }, from("lead", "**What** is the name of the shop?\n\n- I suggest `Blue`."));
    await expect(state(page)).toHaveText("Reading what lead wrote.");
    expect(await read(page), "only what is for the person").toEqual(["What is the name of the shop?"]);
    expect(await listening(page), "it does not hear itself").toBe(0);
    await ends(page);
    await expect.poll(() => read(page)).toEqual(["What is the name of the shop?", "I suggest Blue."]);
    await ends(page);
    await expect(state(page)).toHaveText(/^Listening/);
    expect(await listening(page)).toBe(1);

    await button(page).click();
    expect(await listening(page), "it listens only while the person wants it").toBe(0);
    await expect(page.getByTestId("talk-aloud-state")).toHaveCount(0);
  });
}

test("a person can stop the reading, and then speaks at once", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await comes(page, from("lead", "One. Two. Three."), from("lead", "And four."));
  await expect(state(page)).toHaveText("Reading what lead wrote.");
  await page.getByRole("button", { name: "Stop reading" }).click();
  await expect(state(page)).toHaveText(/^Listening/);
  expect(await read(page)).toEqual(["One."]);
  await hears(page, "Go on");
  await expect.poll(() => sent).toEqual(["Go on"]);
});

test("what was typed before stays in front of what is said", async ({ page }) => {
  await talk(page);
  await page.getByTestId("transcript-compose").fill("@lead");
  await button(page).click();
  await hears(page, "good");
  await hears(page, "good morning");
  await expect.poll(() => sent).toEqual(["@lead good morning"]);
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
  await expect(state(page)).toHaveText("Not listening any more: nobody has spoken for a minute.");
  expect(await listening(page)).toBe(0);
  await comes(page, from("lead", "Done."));
  await expect.poll(() => read(page)).toEqual(["Done."]);
  await ends(page);
  await expect(state(page)).toHaveText(/^Listening/);
  await page.clock.runFor(61_000);
  await page.getByRole("button", { name: "Listen again" }).click();
  expect(await listening(page)).toBe(1);
});

test("without the right to the microphone the page says so, and still reads", async ({ page }) => {
  await talk(page);
  await button(page).click();
  await page.evaluate(() => (window as any).ears.at(-1).onerror({ error: "not-allowed" }));
  await expect(state(page)).toHaveText("The browser may not use the microphone. Allow it in the address bar, then try again.");
  await comes(page, from("lead", "Done."));
  await expect.poll(() => read(page)).toEqual(["Done."]);
  await ends(page);
  await expect(state(page)).toHaveText(/may not use the microphone/);
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(state(page)).toHaveText(/^Listening/);
});

test("a browser that cannot listen reads only, and one that can do neither offers nothing", async ({ page, browser }) => {
  await talk(page, { hears: false });
  await expect(button(page)).toHaveText("Read answers aloud");
  await button(page).click();
  await expect(state(page)).toContainText("It reads the answers to you.");
  const other = await browser.newPage();
  await talk(other, { hears: false, speaks: false });
  await expect(button(other)).toHaveCount(0);
  await other.close();
});


for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`a person speaks to the lead from the first screen on, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    api.sessions = []; api.messages = [];
    api.vault = [{ id: "c1", label: "my account", provider: "claude-oauth" }];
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
    await expect(button(page), "Talk goes on aloud").toHaveText("Stop talking aloud");
    expect(api.launched[0].goal).toBe("A website. It is for my shop with a menu");
    expect(await listening(page)).toBe(1);
    await comes(page, from("lead", "What is its name?"));
    await expect.poll(() => read(page)).toEqual(["What is its name?"]);
  });
}

test("who typed the first message is not read to", async ({ page }) => {
  api.sessions = []; api.messages = [];
  api.vault = [{ id: "c1", label: "my account", provider: "claude-oauth" }];
  await opens(page);
  await page.getByTestId("ws-start").getByRole("textbox").fill("A website");
  await page.getByTestId("ws-start").getByRole("button", { name: "Send" }).click();
  await expect(button(page)).toHaveText("Talk aloud");
  expect(await listening(page)).toBe(0);
});
