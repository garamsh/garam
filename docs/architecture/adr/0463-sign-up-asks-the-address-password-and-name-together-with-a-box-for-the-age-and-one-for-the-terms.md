# ADR 0463: Sign-up asks the address, password and name together, with a box for the age and one for the terms

> Status: accepted, not built; supersedes in part
> [ADR-0421](./0421-a-mailed-code-proves-an-address-and-then-sets-a-password-which-makes-and-recovers-an-email-account-and-an-accounts-identifier-is-drawn-and-never-derived.md)
> (decision 21, the sign-up page and what `account_exists` says there)
> Date: 2026-12-27

## Context

The screens confirmed for sign-up are not the ones ADR-0421 decision 21
wrote down: it asked a name and an address first, and the password with
the code.

## Decision

1. **Sign-up asks the address, the password and the name on one step**,
   and the code alone on the next. The password and the name stay in the
   page until the code is spent, and no address, storage or cookie holds
   them.
2. **Two boxes stand before an account is made**: that the person is 14
   or older, and that they agree to the Terms of Service. The privacy
   policy is read and never agreed to. A provider's button is not held
   back by them, but the age is said with it only while both are checked,
   so a first sign-in without both makes no account until both are given.
3. **A right code for an address that has an account asks, at sign-up,
   in these words**, with the address above them:

   | | Korean | English |
   | --- | --- | --- |
   | Title | 이미 계정이 있습니다 | You already have an account |
   | Question | 방금 적은 비밀번호로 바꾸고 로그인할까요? 다른 기기는 모두 로그아웃됩니다. | Change its password to the one you just typed and sign in? Every other device is signed out. |

The rest of decision 21 stands: "비밀번호를 잊었나요?" asks the address,
then the code and a new password, and says to use Google's or Apple's
button where the account was made with it. Sign-up needs no such
sentence, the two buttons being on its first step.

## Consequences

- A person types everything once, before the mail is sent.
- Loading the page again after the code was mailed begins again.

## Signs the decision was wrong

- People leave the code step to read the mail and find an empty form.

## Options considered

- **The password with the code, as ADR-0421 decision 21 had it.** It
  keeps no password in the page while the mail is on its way, and splits
  what a person chooses over two steps.
- **One sentence under the button in place of the terms box.** A
  provider's button above it could make an account for someone who never
  read it.
