# Shortcut: log a payment from a Wallet screenshot

Goal: when the Wallet trigger runs late or not at all (for example with the phone locked), log the payment from a screenshot of its screen in Wallet. Share the screenshot to **Screenshot Log to mwga**, or run it by hand right after taking it. The shortcut reads the amount, the store and the date from the image, then asks the usual questions with the amount and the store filled in.

Out of scope:
- **The Wallet trigger's own path:** it keeps working as today.
- **The account from the card:** the screenshot shows the card, but the account is still picked from the list.
- **Deleting the screenshot** after saving.
- **Logging while the phone is locked:** that needs a shortcut that asks nothing, a separate change.
- **Server changes:** none; it uses the same `POST /api/v1/transactions`.

## Done when

1. Sharing a screenshot of a Wallet transaction to Screenshot Log to mwga asks Account, Category, Amount and Payee, with Amount and Payee filled in from the screenshot, and saves the transaction on the payment's date.
2. Running Screenshot Log to mwga by hand within 15 minutes of taking such a screenshot does the same, without sharing.
3. Run by hand with no screenshot from the last 15 minutes, it asks the same four questions with Amount and Payee empty.
4. A real card payment through the Wallet trigger still works as today.
5. A fresh import of the built shortcut appears in the Share sheet without turning anything on.
6. `mise run shortcut` builds it, and `docs/iphone-shortcut.md` describes both ways to use it.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Where the payment comes from | **Wallet trigger:** its amount and merchant, as today. **Shared image:** that image. **Nothing** (run by hand): the latest screenshot, if it was taken in the last 15 minutes. | One shortcut for every case. The time limit keeps an old, unrelated screenshot from filling in a payment |
| Share sheet | `#define from sharesheet` in the Cherri file. The input types stay at "any". | The setting survives a re-import. Limiting input to images might drop the Wallet trigger's data, and Apple doesn't document what type that data is. Cost: Screenshot Log to mwga shows in every Share sheet |
| Reading the image | Live Text on the iPhone (`extractImageText`). | Built in and offline: the picture never leaves the phone |
| Amount | The first number with exactly two decimals: `\d{1,3}([.,\s\u00A0\u202F]\d{3})*[.,]\d{2}`. It matches `3,40`, `12.30`, `1.234,56` and `1 234,56`, with plain or non-breaking spaces between thousands. The clock (`20:29`) and the date don't match. | Wallet always shows two decimals. The prompt reads the number in the iPhone's own format, which is the one Wallet shows. mwga accepts either decimal separator |
| Payee | The first non-empty line after the line holding the amount. | Live Text reads Wallet's screen top to bottom: the amount, the store, the date and time, the status, the card, then "Total" and the amount again (checked on the owner's sample from 2026-12-12) |
| Date | The first `(\d{1,2})[./-](\d{1,2})[./-](\d{4})`, day first, sent as `yyyy-mm-dd` (`12/12/2026` becomes `2026-12-12`). No date found ("Yesterday", a cropped screenshot): left out, so the server uses today. Not asked; the final notification shows it. | The point is logging a payment late, so its own date matters. Wallet writes dates day first on this household's iPhones |
| Questions | **From a picture:** Account, Category, Amount, Payee. **From the trigger:** Account, Category, Amount, as today. | Payee is asked only when it was read from a picture, since only then can it be wrong |
| Nothing read | Amount and Payee start empty, to type in. | Same as running it by hand |
| What is sent | The same request as the trigger: money out, not cleared, the payee as answered, plus `date` when one was read. Without it the server uses today. | No server change: the API already takes a date |

## The shortcut (`docs/shortcuts/screenshot-log-to-mwga.cherri`)

```
if Shortcut Input has an Amount:                  # the Wallet trigger
    amount default = Shortcut Input Amount; payee = Shortcut Input Merchant
else:
    image = Shortcut Input, or else the latest screenshot if taken in the last 15 minutes
    text  = Extract Text from Image (when there is an image)
    amount default = first match of the amount pattern in text
    payee default  = first non-empty line after that amount's line
    date           = first date match, as yyyy-mm-dd (or none)
Account, Category (as today)
Amount (number, prefilled)
Payee (text, prefilled; only when not from the trigger)
POST /api/v1/transactions (as today, plus date when read)
Show "Saved <amount> to <account>" (plus "on <date>" when read)
```

"Taken in the last 15 minutes" compares the screenshot's Date Taken with the current time minus 15 minutes (`adjustDate`), both formatted as `yyyyMMddHHmm` numbers. Cherri has no "time between dates" action.

## Tests

Shortcuts run only on the iPhone, so the owner runs these after importing the build:

1. Share a Wallet transaction screenshot: Amount and Payee are filled in, and the saved transaction has the payment's date.
2. Take a screenshot, then run Screenshot Log to mwga from the Home Screen within 15 minutes: the same.
3. Run it with no recent screenshot: empty Amount and Payee; typing them in saves.
4. Pay with a card: the trigger path asks Account, Category and Amount, as today.
5. After a fresh import, Screenshot Log to mwga is in the Share sheet.

Here: `mise run shortcut` compiles and signs it. The three rules were checked with a throwaway Go script on what Apple's Vision framework (the engine behind Live Text) reads from the owner's sample screenshot, and on five other texts: dot decimals, thousands with dots and with non-breaking spaces, no date, and a clock above the amount. All six gave the right amount, store and date.

## Implementation order

1. ~~Get a sample Wallet transaction screenshot and set the payee rule.~~ Done 2026-12-13.
2. ~~Change `log-to-mwga.cherri` and build it.~~ Done 2026-12-13. The owner then kept the original as `simple-log-to-mwga.cherri` (Simple Log to mwga) and moved this one to `screenshot-log-to-mwga.cherri` (Screenshot Log to mwga).
3. The owner runs the five tests on the iPhone.
4. ~~Docs: the "When the trigger is late" section in `docs/iphone-shortcut.md`, and decision 25.~~ Done 2026-12-13.
