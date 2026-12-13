# Shortcut: log a payment from a Wallet screenshot

Goal: when the Wallet trigger runs late or not at all (for example with the phone locked), log the payment from a screenshot of its screen in Wallet. Share the screenshot to **Log to mwga**, or run **Log to mwga** by hand right after taking it. The shortcut reads the amount and the store from the image, then asks the usual questions with those filled in.

Out of scope:
- **The Wallet trigger's own path:** it keeps working as today.
- **The date:** a payment logged on a later day gets that day's date; fix it in mwga.
- **The account from the card:** the screenshot shows the card, but the account is still picked from the list.
- **Deleting the screenshot** after saving.
- **Logging while the phone is locked:** that needs a shortcut that asks nothing, a separate change.
- **Server changes:** none; it uses the same `POST /api/v1/transactions`.

## Done when

1. Sharing a screenshot of a Wallet transaction to Log to mwga asks Account, Category, Amount and Payee, with Amount and Payee filled in from the screenshot, and saves the transaction.
2. Running Log to mwga by hand within 15 minutes of taking such a screenshot does the same, without sharing.
3. Run by hand with no screenshot from the last 15 minutes, it asks the same four questions with Amount and Payee empty.
4. A real card payment through the Wallet trigger still works as today.
5. A fresh import of the built shortcut appears in the Share sheet without turning anything on.
6. `mise run shortcut` builds it, and `docs/iphone-shortcut.md` describes both ways to use it.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Where the payment comes from | **Wallet trigger:** its amount and merchant, as today. **Shared image:** that image. **Nothing** (run by hand): the latest screenshot, if it was taken in the last 15 minutes. | One shortcut for every case. The time limit keeps an old, unrelated screenshot from filling in a payment |
| Share sheet | `#define from sharesheet` in the Cherri file. The input types stay at "any". | The setting survives a re-import. Limiting input to images might drop the Wallet trigger's data, and Apple doesn't document what type that data is. Cost: Log to mwga shows in every Share sheet |
| Reading the image | Live Text on the iPhone (`extractImageText`). | Built in and offline: the picture never leaves the phone |
| Amount | The first number with exactly two decimals: `\d{1,3}([.,\s]\d{3})*[.,]\d{2}`. It matches `12,30`, `12.30`, `1.234,56` and `1 234,56` (`\s` also covers the non-breaking spaces iOS groups thousands with). The clock (`14:05`), the date and the card's last digits don't match. | Wallet always shows two decimals. The prompt reads the number in the iPhone's own format, which is the one Wallet shows |
| Payee | To be set from a real screenshot before building: most likely the line next to the amount, skipping the clock, "Back", status words like "Pending" and the card's name. | Wallet's layout isn't documented and depends on the language |
| Questions | **From a picture:** Account, Category, Amount, Payee. **From the trigger:** Account, Category, Amount, as today. | Payee is asked only when it was read from a picture, since only then can it be wrong |
| Nothing read | Amount and Payee start empty, to type in. | Same as running it by hand |
| What is sent | The same request as the trigger: money out, not cleared, the payee as answered. The server sets today's date. | No server change |

## The shortcut (`docs/shortcuts/log-to-mwga.cherri`)

```
if Shortcut Input has an Amount:                  # the Wallet trigger
    amount default = Shortcut Input Amount; payee = Shortcut Input Merchant
else:
    image = Shortcut Input, or else the latest screenshot if taken in the last 15 minutes
    text  = Extract Text from Image (when there is an image)
    amount default = first match of the amount pattern in text
    payee default  = the payee rule applied to text
Account, Category (as today)
Amount (number, prefilled)
Payee (text, prefilled; only when not from the trigger)
POST /api/v1/transactions (as today)
```

"Taken in the last 15 minutes" compares the screenshot's Date Taken with the current time minus 15 minutes (`adjustDate`), both formatted as `yyyyMMddHHmm` numbers. Cherri has no "time between dates" action.

## Tests

Shortcuts run only on the iPhone, so the owner runs these after importing the build:

1. Share a Wallet transaction screenshot: Amount and Payee are filled in, and the saved transaction matches.
2. Take a screenshot, then run Log to mwga from the Home Screen within 15 minutes: the same.
3. Run it with no recent screenshot: empty Amount and Payee; typing them in saves.
4. Pay with a card: the trigger path asks Account, Category and Amount, as today.
5. After a fresh import, Log to mwga is in the Share sheet.

Here: `mise run shortcut` compiles and signs it. The amount pattern is checked against sample texts (Portuguese and English formats, the clock, a date, card digits) before it goes into the shortcut.

## Implementation order

1. Get a sample Wallet transaction screenshot from the owner and set the payee rule.
2. Change `log-to-mwga.cherri` and build it.
3. The owner runs the five tests on the iPhone.
4. Docs: the "When the trigger is late" section in `docs/iphone-shortcut.md`, and decision 25.
