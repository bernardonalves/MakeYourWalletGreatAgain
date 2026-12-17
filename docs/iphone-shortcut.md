# Log card payments with an iPhone Shortcut

Tap your card, and mwga asks three quick questions: which account, which category, how much. Then the transaction is in. No typing the store name, no opening the app. Tremendous.

## The three shortcuts

| Shortcut | Source | Job |
|---|---|---|
| **Tap Card Automation** | [`shortcuts/tap-card-automation.cherri`](shortcuts/tap-card-automation.cherri) | Holds the Wallet trigger. On each payment it hands the payment to Simple Log to mwga. Asks nothing. iOS 27. |
| **Simple Log to mwga** | [`shortcuts/simple-log-to-mwga.cherri`](shortcuts/simple-log-to-mwga.cherri) | Asks the account, the category and the amount (filled in), and saves the payment in mwga. |
| **Screenshot Log to mwga** | [`shortcuts/screenshot-log-to-mwga.cherri`](shortcuts/screenshot-log-to-mwga.cherri) | Everything Simple Log to mwga does, plus logging a payment from a screenshot of it in Wallet, for when the trigger is late or never fires. |

How they fit together:

```
Pay with a Wallet card
  -> Tap Card Automation            (holds the trigger)
       -> Simple Log to mwga        (or Screenshot Log to mwga)
            -> asks Account, Category, Amount
            -> saves it in mwga, shows "Saved 3,40 to Checking"

The trigger was late, or never fired:
  screenshot of the payment in Wallet
    -> Share -> Screenshot Log to mwga
         -> asks Account, Category, Amount, Payee (read from the picture)
         -> saves it in mwga with the payment's date
```

**Which ones to install:**
- **Recommended, on iOS 27:** Tap Card Automation, plus Simple Log to mwga or Screenshot Log to mwga. Tap Card Automation runs Simple Log to mwga; point it at Screenshot Log to mwga if you install that one instead.
- **Simplest:** only Simple Log to mwga or Screenshot Log to mwga, with the trigger on it. On iOS 27, updating it then means adding the trigger again, because deleting a shortcut deletes its trigger.

**Only one shortcut may have the Wallet trigger**, or every payment is logged twice.

## How each shortcut works

### Tap Card Automation

1. **Starts:** when you pay with one of the cards picked in its Transaction trigger.
2. **Builds one line of text** from the payment: `Transaction: <name> - Merchant: <store> - Amount: <amount>`, for example `Transaction: Normal Batalha - Merchant: Normal Batalha - Amount: 3,40 EUR`.
3. **Stores it** as "Last Transaction" (Store Content, an iOS 27 action), so the last payment stays around.
4. **Runs Simple Log to mwga** with that text as its input.

It talks to nothing else and asks nothing. Since it holds the trigger, the mwga shortcut behind it can be deleted and re-imported freely. The trigger itself isn't in the file: Cherri can't write it, so it is added on the iPhone after importing (Part 2).

### Simple Log to mwga

1. **Finds the payment** in its input:
   - **From the trigger:** the payment itself, with its amount and store.
   - **From Tap Card Automation:** its line of text. The amount is the first number with two decimals after `Amount:`, the store what sits between `Merchant: ` and ` - Amount:`.
   - **Run by hand:** nothing; you type the amount, and the payee stays empty.
2. **Asks the account,** from mwga's open accounts (`GET /api/v1/accounts`).
3. **Asks the category,** from the categories of that account's budget that the budget shows (`GET /api/v1/categories?visible=true&account=<account>`). The first choice, **Let rules decide**, sends no category, so mwga's rules (Settings > Rules) pick it, and rename a payee like "CONTINENTE BATALHA 1234" while they're at it. Rules run either way; a category you pick wins over them.
4. **Asks the amount,** filled in with what was paid. Tap Done, or fix it.
5. **Saves it** with `POST /api/v1/transactions`: that account and category, the amount as money out (negative), the store as payee, not cleared, dated today by the server.
6. **Shows** "Saved 3,40 to Checking", or an alert with mwga's error.

### Screenshot Log to mwga

It works like Simple Log to mwga, with more places to find the payment. It checks its input in this order and uses the first that fits:

1. **The trigger's payment.**
2. **Tap Card Automation's text,** read the same way.
3. **A shared picture:** a screenshot of the payment's screen in Wallet, sent through the Share sheet.
4. **Nothing** (run from the Home Screen, the Action button or Back Tap): your latest screenshot, if it was taken in the last 15 minutes. An older one is ignored, so an unrelated picture never fills in a payment.

A picture is read with Live Text, on the iPhone; it never leaves the phone:
- **Amount:** the first number with two decimals, like `3,40`, `12.30` or `1.234,56`, whatever the currency sign.
- **Payee:** the line under the amount, the store's name.
- **Date:** the first date written day first, like `12/12/2026`.

Then it asks the account, the category and the amount, and also the **payee** whenever the store didn't come from the trigger or its text, since a picture can be misread. It saves the same way, plus the payment's date when one was read; otherwise mwga uses today. The notification then says "Saved 3,40 to Checking on 2026-12-12".

It appears in the Share sheet, and the first time it reads a screenshot iOS asks to let it access Photos.

## Before you start

- **iOS 17 or later**, and the card added to Apple Wallet. The "Transaction" trigger only fires for payments made with Wallet cards. **Tap Card Automation needs iOS 27**, for its Store Content action.
- **mwga reachable from the iPhone over HTTPS**, for example `https://mwga.example.com`. If it sits behind your WireGuard tunnel, the tunnel must be on when you pay, or the shortcut can't connect.
- **An API token.** In mwga, open **Settings > API tokens**, type a name like `iphone-shortcuts` and your password, and tap **Create token**. It is shown only once: tap **Copy**, and paste it when the mwga shortcut asks for it. It looks like `mwga_...`. With access to the server, this does the same:

  ```sh
  docker exec mwga /mwga create-token <username> iphone-shortcuts
  ```
- **Unique category names.** The shortcuts send the category by name. If two groups both have a category with the same name, rename one of them, or mwga answers "matches more than one category".

## Part 1: get the shortcuts

All three are written as code in [`shortcuts/`](shortcuts/) and compiled with [Cherri](https://github.com/electrikmilk/cherri). Importing the compiled files is the fast way. Simple Log to mwga can also be built by tapping through the Shortcuts app, below.

### The fast way: import them

1. On a Mac with this repository, build the signed shortcuts (Cherri is pinned in `mise.toml`, and signing needs macOS):

   ```sh
   mise install
   mise run shortcut
   ```

   This writes `Tap Card Automation.shortcut`, `Simple Log to mwga.shortcut` and `Screenshot Log to mwga.shortcut` in `docs/shortcuts/`.
2. AirDrop the ones you picked to the iPhone (or put them in iCloud Drive and open them from Files). Tap **Add Shortcut** for each.
3. Simple and Screenshot Log to mwga ask two questions. Answer them:
   - **Your mwga address**: like `https://mwga.example.com`, without a trailing slash.
   - **Your mwga API token**: the `mwga_...` token from above.

   They are stored only in your copy of the shortcut, never in the repository. Tap Card Automation asks nothing.
4. Now do Part 2. A shortcut file can't carry the Wallet trigger, so without Part 2 nothing starts them when you pay.

**Updating** Simple or Screenshot Log to mwga: delete the old copy from Shortcuts first (also a **Log to mwga** or **Log Expense** from before), then import the new build; otherwise you get "Simple Log to mwga 2". Then open Tap Card Automation and check that its **Run Shortcut** still points at it. Leave Tap Card Automation itself alone; deleting it deletes the trigger.

### The manual way: build Simple Log to mwga in the app

Open the **Shortcuts** app, go to the **Shortcuts** tab, tap **+**, and name the shortcut **Simple Log to mwga**. Add the actions below in order. Use the search field at the bottom ("Search for apps and actions") to find each one.

This version reads the payment straight from the trigger. It doesn't understand Tap Card Automation's text, so put the trigger on it directly (Part 2), or import the build instead.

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

1. Add **Get Contents of URL**. URL: `Server` followed by `/api/v1/categories?visible=true&account=` and the `Account` variable (through **URL Encode** first, for names with spaces). Method **GET**, and the same `Authorization` header as in step 3.
2. Add **Repeat with Each** over **Contents of URL**.
3. Inside, add **Get Dictionary Value**: "Get **Value** for **name** in **Repeat Item**".
4. After **End Repeat**, add **Choose from List** with **Repeat Results**, prompt `Category`. To offer **Let rules decide**, put a **List** with that one item before the request and add the Repeat Results to it, and after the choice add **If** Chosen Item **is** `Let rules decide`: **Set Variable** `Category` to empty text; **Otherwise**: to the Chosen Item.
5. Without that option, add **Set Variable**. Name it `Category`.

`?visible=true` leaves out hidden categories, the same ones the budget hides. `account=` gives that account's budget's categories; without it you get the Default budget's.

#### 5. Confirm the amount

1. Add **Ask for Input**. Input type: **Number**. Prompt: `Amount`.
2. Tap **Default Answer**, choose **Shortcut Input**, then tap the inserted **Shortcut Input** and pick **Amount**. When the trigger runs it, this fills in what you paid; you only change it if you want.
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

### Try it

Run the mwga shortcut once by hand. Pick an account and a category, type an amount, tap **Done**. You should get "Saved ..." and see the transaction (negative, with today's date) in that account in mwga.
- **Simple Log to mwga:** with no payment, the payee stays empty; that's fine.
- **Screenshot Log to mwga:** it also asks for the payee. If you took a screenshot in the last 15 minutes, it reads that first, so the amount and payee may already be filled in.
- **Tap Card Automation:** run by hand it has no payment either, so Simple Log to mwga opens with an empty amount.

## Part 2: run it when you tap your card

Give the trigger to Tap Card Automation if you installed it, otherwise to the mwga shortcut. Only one shortcut may have it.

### On iOS 27

The trigger goes inside the shortcut:
1. In Shortcuts, open **Tap Card Automation** (or the mwga shortcut) in the editor.
2. Open the action library (the search field at the bottom) and pick the **Automation** category.
3. Tap **Transaction**. It goes to the very top of the shortcut.
4. Pick the cards you pay with, and leave the rest on "Any". If it offers to run immediately or ask first, choose immediately.
5. Check that the toggle at the top of the shortcut is on, then tap **Done**.

### On iOS 26 and earlier

Tap Card Automation's Store Content action doesn't exist there, so attach the automation straight to the mwga shortcut:
1. In Shortcuts, open the **Automation** tab and tap **+** (or **New Automation**).
2. Choose **Transaction**.
3. Under **Card or Pass**, pick the cards that should trigger it. You can also narrow it down by **Categories** or **Merchants**, or leave those on "Any".
4. Choose **Run Immediately**, so it doesn't ask before every run. Turn **Notify When Run** off; the shortcut shows its own notification.
5. Tap **Next** and pick **Simple Log to mwga** or **Screenshot Log to mwga**.

Here the automation lives outside the shortcut, so updating the shortcut only means picking it again in the automation.

Pay with one of those cards, and the account, category and amount questions appear right after the payment. Many people are saying it's the fastest way to track spending. Ever.

### Building Tap Card Automation in the app instead

1. Make a new shortcut, name it **Tap Card Automation**, and add the **Transaction** trigger to it (iOS 27, above).
2. Add **Text**: `Transaction: ` **Shortcut Input > Name**, ` - Merchant: ` **Shortcut Input > Merchant**, ` - Amount: ` **Shortcut Input > Amount**. Keep `Merchant: ` and ` - Amount: ` exactly as written; that's how the mwga shortcuts find the store and the amount.
3. Optional: **Store Content** with the key `Last Transaction`, to keep the last payment around.
4. Add **Run Shortcut**: **Simple Log to mwga** (or **Screenshot Log to mwga**), with the Text as its input.

## When the trigger is late: log it from a screenshot

This needs **Screenshot Log to mwga**. The Wallet trigger sometimes fires minutes or hours late, or not at all, for example while the phone is locked. The payment is still in Wallet, so log it from there:

1. In Wallet, tap the card, then the payment. Its screen shows the amount, the store and the date.
2. Take a screenshot (side button and volume up).
3. Send it to the shortcut, either way:
   - Tap the screenshot's thumbnail, then **Share**, then **Screenshot Log to mwga** (at the bottom of the list, below Copy).
   - Or dismiss the screenshot and run **Screenshot Log to mwga** from the Home Screen, the Action button or Back Tap within 15 minutes.
4. Pick the account and the category. Amount and Payee are filled in from the picture; fix them if they were misread, then tap **Done**.
5. The notification says "Saved ... on 2026-12-12": the transaction gets the payment's date, not today's.

Screenshots stay in Photos; delete them when you like.

## When something goes wrong

| What you see | Why | Fix |
|---|---|---|
| "Could not connect to the server" | The iPhone can't reach mwga | Turn on WireGuard, check the address you gave at import (https, no trailing slash) |
| `mwga: invalid or revoked token` | The token is wrong or was revoked | Create a new one in Settings > API tokens, then re-import the mwga shortcut (or paste it into its Text action) |
| `mwga: unknown account ...` | The account was renamed or closed since the list loaded | Run the shortcut again |
| `mwga: category "X" matches more than one category ...` | Two groups have a category with that name | Rename one of them in mwga |
| The account or category list is empty | The `Authorization` header is missing (manual build, step 3 or 4) | Check `Bearer ` plus the token, with the space |
| A refund was logged as money out | The shortcuts always record money out | Edit the transaction in mwga and switch it to Income |
| Every payment is logged twice | More than one shortcut has the Wallet trigger | Keep the trigger on only one of them |
| Run from Tap Card Automation, the amount and payee are empty | Its Text doesn't contain `Merchant: ... - Amount: ...`, or it runs a manually built Simple Log to mwga | Rebuild the Text as above, or import the Simple Log to mwga build |
| "Couldn't find shortcut" from Tap Card Automation | Its **Run Shortcut** points at a shortcut that was deleted or renamed | Pick the mwga shortcut in it again |
| Amount or Payee is empty after sharing a screenshot | The screenshot isn't a Wallet payment screen, or Live Text couldn't read it | Type them in, or take the screenshot again with the payment's screen fully open |
| Run by hand, it doesn't read the screenshot | The screenshot is more than 15 minutes old, or Photos access was denied | Share it instead, or allow Photos in Settings > Privacy & Security > Photos |
| `mwga: ...date...` | The date on screen was read as something that isn't a real day | Share the screenshot again, or fix the date in mwga after saving |
| The account's cards say they don't add up to the account | The shortcuts don't record which mwga card paid, so only the account balance moved | Edit the transaction in mwga and pick its card |

To stop a token from working, for example if you lose the phone, tap **Revoke** next to it in **Settings > API tokens**. With access to the server, this does the same:

```sh
docker exec mwga /mwga revoke-token <username> iphone-shortcuts
```
