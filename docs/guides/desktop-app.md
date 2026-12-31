# Using the desktop app

How a person installs garam on their PC, gives its bots an AI account,
and uses the parts of the app and the garam console that need setting
up. The first release runs on Linux only.

## Contents
- Install and update
- Sign in to an AI account
- Switching between subscription accounts
- Bots on other engines
- Folders and templates in Cowork
- Permissions
- Seats in an organization
- An organization's own cluster

## Install and update

- Download the package for your distribution (`.deb`, `.rpm` or Arch,
  x86-64) from [garam.sh/download](https://garam.sh/download), which
  also shows how to check a download. To take new releases with your
  system update, register the repository instead:
  [packaging/README.md](../../packaging/README.md) §Install has the
  commands.
- The bot service starts at your next login after the first install.
- When a newer version exists, the app shows a notice. Where the app can
  update itself, **Update** changes to the new version there, and the
  notice says whether your bots' work goes on. A version that also
  changes system files asks for your administrator password once.
  Otherwise the notice sends you to the download page or your system
  update.
- **Settings › This computer** shows the version, checks for a new one
  and turns that check off.

## Sign in to an AI account

A bot works on an AI account or a model key of yours. **Settings › AI
accounts** holds the accounts, one card for each engine. The login stays
on your PC, and your bots can read it.

| What you have | How to use it with Claude Code |
|---|---|
| A Claude subscription | **Sign in with a Claude subscription**, then paste the code the sign-in page shows. |
| A Claude Console account | While that sign-in waits for its code, choose **Sign in with a Claude Console account**. You pay for what you use. |
| An API key | **Settings › Secrets**, add a secret of kind **Model key**, and give it to the bot. It takes an API key, not an OAuth token. |
| A Microsoft Foundry resource | See below. |

- Codex signs in in your browser. **Use a code instead** is there if
  that does not work.
- A Console login may ask you to sign in again when it renews, where
  the provider gives no name for the account's owner.
- **+** adds another account of an engine, and each bot's profile shows
  which account it runs on.
- **Microsoft Foundry.** Set Claude Code up for your resource in
  `~/.claude/settings.json`: the resource, its API key and at least one
  model's deployment, by the names Claude Code documents for Foundry.
  The app then lists **Microsoft Foundry** under the Claude accounts.
  **Switch** has every Claude Code bot without a model key of its own
  run on it, and **Stop using** puts them back on your logins. A sign-in
  with Microsoft Entra ID is not read.
- **Amazon Bedrock and Google Vertex AI** are not supported yet. Bots
  run on an account you sign in to in the app, or on a key you give
  them.

## Switching between subscription accounts

With more than one account of an engine, the engine's card has the
switch **Move to the next account at a usage limit**.

- It is **on by default for Claude**. Turn it off in the Claude card of
  **Settings › AI accounts**.
- It is off by default for Codex and asks you to confirm when you turn
  it on.
- It moves between accounts of the same kind only, and never to or from
  a Console account.
- While it is on, you set the order of the accounts in the card. A bot
  that you gave accounts of its own stays on those.

## Bots on other engines

- **Codex** is signed in to in **AI accounts** too. A subscription
  login is kept where the bot works, so an API key is the safer choice.
- **OpenCode** bots have no login. Give the bot a model and that
  model's key (**Settings › Secrets**), or pick one of OpenCode's free
  models, which need no key. The provider of a free model may use what
  is said with it.
- Any other engine is signed in to with its own command, which the app
  names.

## Folders and templates in Cowork

Cowork holds your own pages and, in an organization, its pages.

- **Folders.** The **+** of a section of the menu makes a page in it,
  and a folder's **+** also a folder or an upload. Folders can hold
  folders. A folder opens as
  cards or as a list, and its search looks in the pages below it. A
  page's menu turns it into a folder.
- **Templates.** **Save as template** in a page's menu keeps its text
  and properties. An empty new page offers your saved templates beside
  the built-in ones, and **New template** makes one from there.
  Templates show nowhere else: not in the page tree or search.
- In an organization, a template you save is yours alone until you
  **Share** it. In your own space, templates are kept on this PC.

## Permissions

- **The organization's permissions** are in the garam console. In the
  app, searching Settings or the command palette for one of the console's
  screens opens it in your browser.
- **A bot's own permissions** (its profile) say which sites it can reach
  and who can reach it.
- **A site inside your network.** Where a secret or a service of a bot
  goes to one, you confirm its address: the bot sends to that address
  alone, and you are asked again if it changes.
- **In the garam console,** an administrator writes the rules under
  **Permissions › Create rule**. A rule says who, can do what, where and
  when, and either allows or blocks; block wins over allow. The editor
  also shows the rule code. A new rule is a draft and decides nothing
  until you **Apply** it.

## Seats in an organization

A seat is a role in an organization that one member's bot fills. It has
a name, a job and instructions, and it keeps its address when the bot
leaves it.

- **Teams** lists the seats. An administrator adds one and asks a
  member; a member can also apply for one.
- The member accepts on the desktop app, choosing the AI account, the
  model and a bot, new or their own. The bot runs on that PC, on Claude
  Code or Codex.
- The organization sees the bot's and owner's names, the AI's company
  and model, whether the bot is on, and what it writes there. It is not
  told which account you chose. Your personal memory and connectors are
  not used for the organization's work.

## An organization's own cluster

An organization runs its bots on a cluster it registers and connects:
[organization-cluster.md](./organization-cluster.md). A bot on a cluster
reaches its model with an API key, not a subscription.
