# Log card payments with an iPhone Shortcut

Tap your card, and mwga asks three quick questions: which account, which category, how much. Then the transaction is in. No typing the store name, no opening the app. Tremendous.

How it works:

1. You pay with a card in Apple Wallet.
2. A Shortcuts automation, which you create once on the iPhone in Part 2, starts the shortcut. It shows a list of your accounts, then a list of your categories, then the amount (already filled in with what you paid, so you can just tap Done).
3. The shortcut sends the transaction to mwga's API, with the store name as the payee and not yet cleared, and shows a notification.

## The shortcuts

| Shortcut | Source | What it does |
|---|---|---|
| **Simple Log to mwga** | [`shortcuts/simple-log-to-mwga.cherri`](shortcuts/simple-log-to-mwga.cherri) | The Wallet trigger only: account, category, amount, done. The trigger can also sit in [a shortcut of its own](#or-keep-the-trigger-in-a-shortcut-of-its-own). |
| **Screenshot Log to mwga** | [`shortcuts/screenshot-log-to-mwga.cherri`](shortcuts/screenshot-log-to-mwga.cherri) | The same, plus logging a payment from a screenshot of it in Wallet when the trigger is late or never fires (a locked phone, a slow card provider): see [When the trigger is late](#when-the-trigger-is-late-log-it-from-a-screenshot-screenshot-log-to-mwga). It shows in the Share sheet and needs Photos access. |

| **Tap Card Automation** | [`shortcuts/tap-card-automation.cherri`](shortcuts/tap-card-automation.cherri) | Optional. Holds the Wallet trigger and hands each payment to Simple Log to mwga, so that one can be re-imported without losing the trigger: see [Or keep the trigger in a shortcut of its own](#or-keep-the-trigger-in-a-shortcut-of-its-own). |

Pick Simple or Screenshot Log to mwga; the rest of this guide works for both. Their names differ, so both can be installed, but only one shortcut may have the Wallet trigger (Part 2), or every payment is logged twice: one of the two, or Tap Card Automation.

## Before you start

- **iOS 17 or later**, and the card added to Apple Wallet. The "Transaction" automation trigger only fires for payments made with Wallet cards.
- **mwga reachable from the iPhone over HTTPS**, for example `https://mwga.example.com`. If it sits behind your WireGuard tunnel, the tunnel must be on when you pay, or the shortcut can't connect.
- **An API token.** Create one on the server; it is shown only once:

  ```sh
  docker exec mwga /mwga create-token <username> iphone-shortcuts
  ```

  It looks like `mwga_...`. Keep it handy: the shortcut asks for it.
- **Unique category names.** The shortcut sends the category by name. If two groups both have a category with the same name, rename one of them, or mwga answers "matches more than one category".

## Part 1: get the shortcut

Both shortcuts are written as code in [`shortcuts/`](shortcuts/) and compiled with [Cherri](https://github.com/electrikmilk/cherri). Importing the compiled file is the fast way. Building Simple Log to mwga by tapping through the Shortcuts app also works, and is below.

### The fast way: import it

1. On a Mac with this repository, build the signed shortcuts (Cherri is pinned in `mise.toml`, and signing needs macOS):

   ```sh
   mise install
   mise run shortcut
   ```

   This writes `docs/shortcuts/Simple Log to mwga.shortcut`, `Screenshot Log to mwga.shortcut` and `Tap Card Automation.shortcut`.
2. AirDrop the one you picked to the iPhone (or put it in iCloud Drive and open it from Files). Tap **Add Shortcut**.
3. Shortcuts asks two questions. Answer them:
   - **Your mwga address**: like `https://mwga.example.com`, without a trailing slash.
   - **Your mwga API token**: the `mwga_...` token from above.

   They are stored only in your copy of the shortcut, never in the repository.
4. **Screenshot Log to mwga** only: the import also puts it in the Share sheet, for [logging from a screenshot](#when-the-trigger-is-late-log-it-from-a-screenshot-screenshot-log-to-mwga).
5. Now do Part 2. The import brings only the shortcut: a shortcut file can't carry the automation that runs it after each payment. Without Part 2, nothing starts it when you pay, and run by hand it has no payment to fill in the amount from.

To update it later, delete the old copy from Shortcuts first (including a **Log to mwga** from before the split into two), then import the new build; otherwise you get "Screenshot Log to mwga 2". Your automation from Part 2 then needs to point at the new one.

### The manual way: build it in the app

This builds **Simple Log to mwga**. Open the **Shortcuts** app, go to the **Shortcuts** tab, tap **+**, and name the shortcut **Simple Log to mwga**. Add the actions below in order. Use the search field at the bottom ("Search for apps and actions") to find each one.

#### 1. Server address

1. Add **Text**. Type your mwga address without a trailing slash, for example `https://mwga.example.com`.
2. Add **Set Variable**. Name the variable `Server`. Its input is the Text above.

#### 2. API token

1. Add **Text**. Paste the `mwga_...` token.
2. Add **Set Variable**. Name it `Token`.

#### 3. Pick the account

1. Add **Get Contents of URL**. Set the URL to `Server` (insert the variable) followed by `/api/v1/accounts`. Tap **Show More**:
   - Method: **GET**
   - Headers: add one header. Key `Authorization`, value `Bearer ` (with a trailing space) followed by the `Token` variable.
2. Add **Repeat with Each**. Its input is **Contents of URL**.
3. Inside the repeat, add **Get Dictionary Value**: "Get **Value** for **name** in **Repeat Item**".
4. After **End Repeat**, add **Choose from List**. Its input is **Repeat Results**. Tap **Show More** and set the prompt to `Account`.
5. Add **Set Variable**. Name it `Account`.

This lists only open accounts, so closed ones never show up.

#### 4. Pick the category

1. Add **Get Contents of URL**. URL: `Server` followed by `/api/v1/categories?visible=true`. Method **GET**, and the same `Authorization` header as in step 3.
2. Add **Repeat with Each** over **Contents of URL**.
3. Inside, add **Get Dictionary Value**: "Get **Value** for **name** in **Repeat Item**".
4. After **End Repeat**, add **Choose from List** with **Repeat Results**, prompt `Category`.
5. Add **Set Variable**. Name it `Category`.

`?visible=true` leaves out hidden categories, the same ones the budget hides.

#### 5. Confirm the amount

1. Add **Ask for Input**. Input type: **Number**. Prompt: `Amount`.
2. Tap **Default Answer**, choose **Shortcut Input**, then tap the inserted **Shortcut Input** and pick **Amount**. When the automation runs, this fills in what you paid; you only change it if you want.
3. Add **Calculate**: **Provided Input**, operation **multiply**, number **-1**. Card payments are money going out, and mwga stores money out as negative amounts.

#### 6. Send it to mwga

1. Add **Get Contents of URL**. URL: `Server` followed by `/api/v1/transactions`. Tap **Show More**:
   - Method: **POST**
   - Headers: the same `Authorization` header.
   - Request Body: **JSON**, with these fields:

     | Key | Type | Value |
     |---|---|---|
     | `account` | Text | the `Account` variable |
     | `category` | Text | the `Category` variable |
     | `amount` | Number | **Calculation Result** |
     | `payee` | Text | **Shortcut Input**, then pick **Merchant** |
     | `cleared` | Boolean | off (false) |

   The date is today on the server. The transaction stays uncleared until you tick **Cleared** in mwga, for example when you check it against your statement.

#### 7. Show what happened

1. Add **Get Dictionary Value**: "Get **Value** for **error** in **Contents of URL**".
2. Add **If**: "**Dictionary Value** **has any value**".
   - Inside **If**, add **Show Alert** with the text `mwga: ` followed by **Dictionary Value**.
   - Inside **Otherwise**, add **Show Notification** with the text `Saved ` followed by **Provided Input** (the amount) and ` to ` followed by the `Account` variable.

Tap the **x** in a field to remove anything you inserted by mistake. Then tap **Done**.

Logging from a screenshot is only in the imported **Screenshot Log to mwga**.

### Try it

Tap the shortcut once. Pick an account and a category, type an amount, tap **Done**. You should get "Saved ..." and see the transaction (negative, with today's date) in that account in mwga.
- **Simple Log to mwga:** run by hand, there is no store name, so the payee is empty; that's fine.
- **Screenshot Log to mwga:** it also asks for the payee. If you took a screenshot in the last 15 minutes, it reads that first ([see below](#when-the-trigger-is-late-log-it-from-a-screenshot-screenshot-log-to-mwga)), so the amount and payee may already be filled in.

## Part 2: run it when you tap your card

1. In Shortcuts, open the **Automation** tab and tap **+** (or **New Automation**).
2. Choose **Transaction**.
3. Under **Card or Pass**, pick the cards that should trigger it. You can also narrow it down by **Categories** or **Merchants**, or leave those on "Any".
4. Choose **Run Immediately**, so it doesn't ask "Run Simple Log to mwga?" every time. Turn **Notify When Run** off; the shortcut shows its own notification.
5. Tap **Next** and pick the shortcut you imported: **Simple Log to mwga** or **Screenshot Log to mwga**, not both.

Pay with one of those cards, and the account, category and amount prompts appear right after the payment. Many people are saying it's the fastest way to track spending. Ever.

### Or keep the trigger in a shortcut of its own

On iOS 27 the trigger lives inside the shortcut, so deleting a shortcut to import a new build deletes its trigger too. **Tap Card Automation** holds the trigger instead and hands each payment to the mwga shortcut, which then updates freely. Both mwga shortcuts understand what it sends: "Transaction: ... - Merchant: ... - Amount: ...".

To import it:
1. AirDrop `docs/shortcuts/Tap Card Automation.shortcut` to the iPhone and tap **Add Shortcut**. It has no questions.
2. Open it, and from the action library's **Automation** category add the **Transaction** trigger, with your cards. Cherri can't write that trigger into the file.
3. It runs **Simple Log to mwga**. To use Screenshot Log to mwga, or a copy under another name, change its **Run Shortcut** action.
4. Remove the trigger from the mwga shortcut, if it has one.

Once imported, leave Tap Card Automation alone when updating the mwga shortcut; deleting it deletes the trigger.

To build it in the Shortcuts app instead:
1. Make a new shortcut and add the **Transaction** trigger to it.
2. Add **Text**: `Transaction: ` **Shortcut Input > Name**, ` - Merchant: ` **Shortcut Input > Merchant**, ` - Amount: ` **Shortcut Input > Amount**. Keep `Merchant: ` and ` - Amount: ` exactly as written; that's how the mwga shortcut finds the store and the amount.
3. Optional: **Store Content** with the key `Last Transaction`, to keep the last payment around.
4. Add **Run Shortcut**: **Simple Log to mwga** (or **Screenshot Log to mwga**), with the Text as its input.

If you rename the mwga shortcut, or a new import arrives under its own name, point **Run Shortcut** at it again.

## When the trigger is late: log it from a screenshot (Screenshot Log to mwga)

The Wallet trigger sometimes fires minutes or hours late, or not at all, for example while the phone is locked. The payment is still in Wallet, so log it from there:

1. In Wallet, tap the card, then the payment. Its screen shows the amount, the store and the date.
2. Take a screenshot (side button and volume up).
3. Send it to the shortcut, either way:
   - Tap the screenshot's thumbnail, then **Share**, then **Screenshot Log to mwga** (at the bottom of the list, below Copy).
   - Or dismiss the screenshot and run **Screenshot Log to mwga** from the Home Screen, the Action button or Back Tap within 15 minutes. It reads your latest screenshot; an older one is ignored, so it never fills in an unrelated picture.
4. Pick the account and the category. Amount and Payee are filled in from the picture; fix them if they were misread, then tap **Done**.
5. The notification says "Saved ... on 2026-12-12": the transaction gets the payment's date, not today's.

How it reads the screenshot, all on the iPhone with Live Text (the picture never leaves the phone):
- **Amount:** the first number with two decimals, like `3,40`, `12.30` or `1.234,56`, whatever the currency sign.
- **Payee:** the next line under the amount, the store's name.
- **Date:** the first date written day first, like `12/12/2026`. With none on screen, mwga uses today.

The first time it reads a screenshot, iOS asks to let Screenshot Log to mwga access Photos; allow it. Screenshots stay in Photos; delete them when you like.

## When something goes wrong

| What you see | Why | Fix |
|---|---|---|
| "Could not connect to the server" | The iPhone can't reach mwga | Turn on WireGuard, check the address in step 1 (https, no trailing slash) |
| `mwga: invalid or revoked token` | The token in step 2 is wrong or was revoked | Create a new one with `create-token` and paste it again |
| `mwga: unknown account ...` | The account was renamed or closed since the list loaded | Run the shortcut again |
| `mwga: category "X" matches more than one category ...` | Two groups have a category with that name | Rename one of them in mwga |
| The account or category list is empty | The `Authorization` header is missing in step 3 or 4 | Check `Bearer ` plus the token, with the space |
| A refund was logged as money out | The shortcut always records money out | Edit the transaction in mwga and switch it to Income |
| Amount or Payee is empty after sharing a screenshot | The screenshot isn't a Wallet payment screen, or Live Text couldn't read it | Type them in, or take the screenshot again with the payment's screen fully open |
| Run by hand, it doesn't read the screenshot | The screenshot is more than 15 minutes old, or Photos access was denied | Share it instead, or allow Photos in Settings > Privacy & Security > Photos |
| `mwga: ...date...` | The date on screen was read as something that isn't a real day | Fix the date in mwga after saving, or share the screenshot again |
| Every payment is logged twice | Both shortcuts have the Wallet trigger | Keep the trigger on only one of them |
| Run from the trigger's own shortcut, the amount and payee are empty | Its Text doesn't contain `Merchant: ... - Amount: ...` | Rebuild the Text as in [Or keep the trigger in a shortcut of its own](#or-keep-the-trigger-in-a-shortcut-of-its-own) |
| "Couldn't find shortcut" from the trigger's own shortcut | Its **Run Shortcut** points at a name that no longer exists | Pick the mwga shortcut in it again |
| The account's cards say they don't add up to the account | The shortcut doesn't record which mwga card paid, so only the account balance moved | Edit the transaction in mwga and pick its card |

To stop a token from working, for example if you lose the phone:

```sh
docker exec mwga /mwga revoke-token <username> iphone-shortcuts
```
