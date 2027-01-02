# ADR 0514: A signed-in phone can ask one of the owner's PCs to show its approval code

> Status: accepted, built in part; supersedes in part
> [ADR-0447](./0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
> §1: the first sentence of decision 8, and the last sentence but two of
> decision 11 in the one case of decision 5 below
> Date: 2027-01-02

## Context

An approval begins only in the Settings of a device in use (ADR-0447 §1
decision 8). A person holding a phone has to walk to the PC, find that
screen and choose what to add before the camera has anything to read. A
phone that is signed in and in no list sees no PC at all. The owner
decided (2027-01-02) that the first approval stays a QR code, that the
phone shows the account's PCs after sign-in, and that pressing Connect on
one of them opens the code on that PC.

A PC with remote use off holds no connection to garam (ADR-0488 decision
2), so nothing today can tell it anything, and garam does not know that
it is on.

## Decision

1. **A phone asks a PC to show its code.** The request names the PC and
   the way of checking, `qr`. Another way, such as the two numbers
   between PCs (ADR-0447 §1 decision 8), is a new value and no new route;
   none is built now.
2. **The request has one power: it opens a window.** It carries no key
   and no secret, and the PC takes nothing in it as proof of anything.
   The cryptography of the approval is unchanged: the code's 256-bit
   secret, the offers, their hashes and the HMAC.
3. **Who may ask and be asked.** A session of the same account that has
   claimed no listed device, from the apps. It asks one PC. Garam sends
   the request once on the stream that PC holds and keeps no copy of it:
   a PC that holds none is answered as off, and nothing waits for it. The
   PC answers shortly, to the asking session alone: the window is open,
   the screen is locked, or it takes no request, because its switch is off
   or its hour is used up. With no answer in a few seconds the phone shows
   the PC as off.
4. **Only the asker answers.** The approval a PC begins for a request is
   bound at garam to the session that asked, and garam takes the other
   side's parts from that session alone. This only refuses. Against a
   garam that lies, what stands is what stood before: the code is read
   off a screen, and the PC names the new device before it allows it.
5. **The phone does not ask which device it follows again** where the
   person chose that PC by name and the code it read holds that PC's
   device ID and the hash of its keys, as the list garam hands out gives
   them. Where they differ the approval ends with "Not the PC you chose".
   Where the phone holds nothing to compare, because the PC is in no list
   yet, or where no PC was chosen first, the phone asks as before.
6. **The PC confirms as before.** Its screen names the new device and its
   kind and takes the system's identity check. There is no "always
   allow", and every device still tells of a new one.
7. **The window.** The asking device's name, one line ("Scan it with your
   own phone. Do not send a picture of it to anyone."), closed by its
   button or 2 minutes after the code showed, which leaves out the time
   the identity check to turn remote use on took. There is one window at
   a time, and a request that comes while it is open is refused: a window
   that changed would put another device's code before the person. It covers no work and takes no cursor from
   what is being written. None opens while the screen is locked. A code
   on a shared screen can be read by who watches, which decision 6
   stands against.
8. **Five an hour** for an account and a PC, counted by garam and by the
   PC. Past that the phone is told to open the code in the PC's Settings.
   The window has "Do not show this again", and Settings a switch for it,
   on at first. Both the Settings of a PC and a device already connected
   still add a phone as before.
9. **A new list opens nothing** (ADR-0447 §1 decision 13). A PC that
   follows a list garam no longer holds shows no window for a request.
10. **A PC with remote use off can be asked.** While a person is signed
    in on a PC, garam offers them remote use and the switch of decision 8
    is on, the app holds one stream for requests alone. It tells garam
    the PC's name and that it is on, and nothing of any bot or chat: no
    name, count or state. A request opens a window that asks the person
    to turn remote use on, with the system's identity check, and then shows the
    code. The PC makes its keys and its list only then. A PC with remote
    use on takes requests on the stream it already holds.
    - The stream closes at once at sign-out, as the switch is turned off,
      as garam stops offering the account remote use, and as remote use is
      turned on, when the device's stream takes over.
    - All that comes on it but a request is dropped. The asking device's
      name is outside words: it is cut to a length, and line breaks and
      characters that turn the direction of text are taken out.
11. **Where the account has a list and the PC is not in it,** the PC
    approves nothing and shows no code. The phone says to add it from a
    device in the list.
12. **Before a PC is connected the phone only shows it:** its name and
    whether it is on. Nothing is read from it or sealed for it.

## Consequences

- Garam newly knows, of a PC with remote use off whose person is signed
  in, that it is on. The privacy policy says so before this is released.
- The app opens a connection while remote use is off, which ADR-0488 did
  not: one stream, only where garam offers the account remote use.
- The format spec's rule that an approval begins in Settings
  (`specs/remote-devices/spec.md` §6.1) takes the request as a second
  beginning, in the change that adds the API.

## Alternatives considered

- **Poll garam for requests** while remote use is off. No connection is
  held, and the code comes as late as the interval, or the interval costs
  more than the stream.
- **Only PCs with remote use on can be asked.** No new connection, and
  the first PC still has to be set up at the PC, which is what this
  removes.
- **Keep the request until the PC comes on.** A window that opens hours
  later, over a person who no longer holds the phone to it.
- **Numbers instead of the camera.** The owner kept the QR code.

## Signs the decision was wrong

- A window opens that the account's owner did not ask for.
- People allow a device whose name they did not read because the window
  came by itself.
