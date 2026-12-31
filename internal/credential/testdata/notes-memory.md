# What I have learnt about this project

## Deutsch, aus der Übergabe vom November

- Die Preise stehen in Cent, als ganze Zahlen, seit dem Rundungsfehler vom 11. Dezember.
- Der Export der Bestellungen läuft jede Nacht um 02:30 und dauert 4 Minuten.
- Abgelehnt: eine Warteschlange zwischen Laden und Lager. Sie kostete 340 ms je Bestellung.
- Die Anmeldung läuft über Keycloak, der Bereich heißt kettle.
- Offen: das Lieferdatum auf der Seite der Bestellung zeigen.
- Der Schlüssel einer Bestellung ist eine ULID, keine laufende Nummer.
- Passwörter speichern wir nie selbst, das macht Keycloak.
- Nach drei Mahnungen geht der Fall an das Büro in Bremen.
- Rechnungen haben 14 Tage Ziel, ab 500 EUR gibt es 2 % Skonto.
- Der Steuerberater will die Rechnungen als PDF/A, nicht als normales PDF.

## Türkçe

- Fiyatlar kuruş olarak tam sayı tutuluyor.
- Sipariş sayfasında teslim tarihi görünecek, bu iş açık.
- Depo ile mağaza arasındaki kuyruk reddedildi, her sipariş 340 ms sürüyordu.
- Giriş sayfası tek sayfa oldu, eski adres 410 veriyor.
- Şifreleri biz saklamıyoruz, Keycloak saklıyor.
- Testler 9 dakika sürüyor, eskiden 14 dakikaydı.

## العربية

- الأسعار أرقام صحيحة بالسنت منذ خطأ التقريب في 11 ديسمبر.
- صفحة الطلب ستعرض تاريخ التسليم، وهذا العمل ما زال مفتوحا.
- رفضنا طابورا بين المتجر والمخزن لأنه كلف 340 ms لكل طلب.
- لا نخزن كلمات المرور عندنا، يخزنها Keycloak.
- النسخة الاحتياطية كل ليلة في الساعة 02:00.

## Handover of 19 December

The person said: "Do not ask me about colours again, take the ones of the logo." The colours are #1a3c5e, #f4b942 and #ffffff.
The person said: "I want to see the whole order on one page, no tabs."
The person said: "Speed first, then the pictures."

What the last session did:

1. Read the whole of `internal/orders` (2,140 lines) and wrote down how a refund goes: docs/refund.md.
2. Moved the pictures to the object store, 3,214 files, 1.8 GB. Old links are redirected with 301 until March.
3. Tried three libraries for PDF: gofpdf (no longer cared for), chromedp (needs 400 MB), and typst (took it, 38 MB, 90 ms for one page).
4. Found that `SELECT ... ORDER BY created_at` had no index. 1.9 s before, 12 ms after migration 0029.
5. Wrote the ticket about accessibility: contrast 4.5:1, focus ring 2px, 44 px to tap.

Commands that I used often:

- `go test ./internal/orders/ -run TestRefund -count=1`
- `kubectl -n kettle-staging logs deploy/shop-api --since=1h | grep ERROR`
- `gh pr checks 412 --watch`
- `git log --oneline origin/main..HEAD`
- `helm diff upgrade shop chart/ -f values-staging.yaml`
- `psql -c 'select count(*) from orders where paid_at is null'`
- `curl -s https://staging.kettle.example.org/api/v2/health | jq .version`

What is still odd:

- The first request after a deploy takes 2.4 s. I think it is the pool of the database, not proven.
- `stock.changed.v2` comes twice for the products 1180 to 1199. The supplier sends them twice.
- The iPhone 15 shows the page of an order 8 px too wide.
- On 17 December between 14:05 and 14:20 nobody could pay. The provider had a fault, their page says so.
- The number of open baskets falls each Monday at 06:00. That is the clean-up job.

What nobody should do again:

- Do not start the import by hand while the nightly one runs, there is no lock on it.
- Do not change `Order.Total` without the invoice: they have to be the same to the cent.
- Do not use the test card in production. It is refused and the provider writes a mail to Ada.
- Do not raise the replicas of `cron`, it is not made for two.

Sizes for the plan: 1 point is half a day. The export was 3 points, the refund 5, the phone app would be 13 at least.
Speed of the last four weeks: 21, 18, 24, 19 points.
