// Prints the pages beside this file as PDF, as a browser does, with a line above and below each page. The tests of the reader
// compare the PDF with the page: what stands in it is known word for word.
//
//   go test ./internal/memory -run TestAPrintedPageIsReadWordForWord -update   (writes the pages of the exam, and is red until they are printed)
//   cd web && node ../internal/memory/testdata/pdf/make.mjs
import { createRequire } from 'node:module';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { join } from 'node:path';

const { chromium } = createRequire(join(process.cwd(), 'package.json'))('@playwright/test');
const here = fileURLToPath(new URL('.', import.meta.url));
const line = (text) => `<div style="font-size:8px;width:100%;text-align:center">${text}</div>`;
const browser = await chromium.launch();
const exam = ['delivery', 'lease', 'staff', 'haus', 'uyelik'].map((name) => [`exam-${name}`, 'Printed', false]);
for (const [name, above, tagged] of [['supply', 'ACME Bakery GmbH, confidential', true], ['lease-ar', 'مخبز الميناء', true], ['news', 'Nummer 3', false], ...exam]) {
  const page = await browser.newPage();
  await page.goto(pathToFileURL(join(here, `${name}.html`)).href);
  await page.pdf({
    path: join(here, `${name}.pdf`), preferCSSPageSize: true, printBackground: true, tagged, displayHeaderFooter: true,
    headerTemplate: line(above), footerTemplate: line('<span class="pageNumber"></span> / <span class="totalPages"></span>'),
  });
}
await browser.close();
