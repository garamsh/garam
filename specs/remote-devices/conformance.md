# Conformance

These are the checkable statements for each role in [spec.md](spec.md). IDs are stable. A statement that changes meaning gets a new ID, and a removed ID is not reused.

## Every device (DEV)

- **DEV-1.** A document whose bytes are not the form of Section 3.1, or that has a missing, unknown or repeated member, is refused.
- **DEV-2.** Two implementations given the same values write the same bytes.
- **DEV-3.** A signature made for one purpose is refused for every other.
- **DEV-4.** A document with `v` other than 1 is refused with `version`.
- **DEV-5.** Base64url with padding, or with unused bits that are not zero, is refused.
- **DEV-6.** A name with a character of Section 3.2's list is refused.
- **DEV-7.** Each rule of Section 5.2, broken alone, refuses the entry and leaves the list as it was.
- **DEV-8.** An entry signed by a browser is refused, whatever its signature.
- **DEV-9.** A list that ends before the last entry the device took is refused, also after a restart.
- **DEV-10.** A key document with a lower `sequence`, or the same one with other bytes, is refused.
- **DEV-11.** An envelope that breaks one check of Section 8.4 is refused with that check's reason, and none of checks 1 to 9 is preceded by opening it.
- **DEV-12.** An envelope of a suite the recipient's entry does not name is refused unopened, also where the device could open it.
- **DEV-13.** A `live` or `latest` number that is not higher than the last is dropped.
- **DEV-14.** The same `kept` word sealed again, to a new key too, gets the same receipt and is done once. Another word under a used number is refused.
- **DEV-15.** A `kept` number is not used up by an envelope that could not be opened.
- **DEV-16.** No number is given to two words, also when the app stops between giving the number and sending.
- **DEV-17.** A leaving of a browser removes it, and one of any other kind is refused.
- **DEV-18.** The plaintext is padded to the smallest size that holds it, and a body with a padding byte that is not zero is refused.
- **DEV-19.** A `kept` word that is refused after it was opened uses its number, and what follows is not held up. An unknown word is refused with `unknown_word`, and one the sender may not say with `word`.
- **DEV-20.** A list in which a browser left, or was voided at one host, is the same list for every device, and an entry that removes that browser is taken.
- **DEV-21.** A public key that is not on the curve, is the point at infinity or is not in strict DER is refused with `device`. A receiving key that is not of its suite's curve is refused with `device`. An X25519 key that gives zeros opens and seals nothing.
- **DEV-22.** `at` rises with each envelope to one recipient, also after a restart and with a clock that went back by 5 minutes or less.
- **DEV-23.** An envelope sealed again has its first `until`, but in the case of DEV-28, and one that ended is refused however late it comes.
- **DEV-24.** A lower `received` or `oldest` than one seen before changes nothing.
- **DEV-25.** The highest `live` and `latest` numbers hold across restarts.
- **DEV-26.** A device does not act by an entry of its own before the relay took it.
- **DEV-27.** Each device tells of a device that was added, by a notice that stays.
- **DEV-28.** A sender whose last `at` is more than 5 minutes ahead of its clock counts from the clock again, and seals anew the `kept` envelopes that were not taken, under their numbers, and its last `erase`. After a clock that was a year ahead for one envelope, the next one is taken.
- **DEV-29.** A key document that has another key under a number the last one had, or a new key with a lower number, is refused with `device`.
- **DEV-30.** A browser that left is still one that left after a restart, and nothing is sealed to it.
- **DEV-31.** A head without its ciphertext ends a number only where its form, both devices, their roles, the signature and the list entry hold, its class is `kept` and its `until` is more than 5 minutes past. One that is not over is refused with `not_ended`.
- **DEV-32.** A word that lacks a member the schema requires, has `null` for one, repeats a name or writes it in other capitals is refused with `word`. A `letter` without `outside` is one.
- **DEV-33.** The `id` and the receipt of a used number are kept until its envelope ended, and forgotten then. A number that was forgotten is refused with `ended`.
- **DEV-34.** Where the app stops before what an envelope changed was stored, the same envelope is taken anew, and once.
- **DEV-35.** Of two checks that both fail, the earlier one of Section 8.4 gives the reason.
- **DEV-36.** A device that is told that a key is gone sends again its last `latest` word that is not known to be carried out, sealed to the new key and under a new number. It sends nothing where its newest key for the device is the one that is gone.
- **DEV-37.** An unknown member beside `document` and `signature`, or beside `head`, `signature` and `ciphertext`, is passed over. One in the `keyDocument` of a device object is refused with `form`.
- **DEV-38.** A word that nests 10,000 deep is read, and one that nests deeper, or has a byte order mark before it, is refused with `word`.
- **DEV-39.** Of two envelopes of one sender that come at once, the second is opened after what the first changed is stored. The same one twice is done once.

## Approval (APP)

- **APP-1.** An approval that is over 2 minutes old, or was used, is refused.
- **APP-2.** By QR code: a changed offer, a changed proof and a code of the same side are each refused.
- **APP-3.** By numbers: an offer that does not match the commitment, a second commitment and a wrong number are each refused.
- **APP-4.** Both devices work out the same two numbers, and either differs where any member of either offer does.
- **APP-5.** The fifth wrong number within an hour ends approvals by numbers for an hour, also after a restart.
- **APP-6.** A new device refuses a list that does not hold the hash it was told, and one in which its own entry is signed by another device or holds another object.
- **APP-7.** A new device of another kind than the person chose is refused.
- **APP-8.** No step of an approval is taken before the one before it, or twice. The listed device's offer by numbers is not made before the commitment came.
- **APP-9.** By numbers, a new device whose open approval gives way to another stops, and takes no part in the new one until the person asks.

## Host (HST)

- **HST-1.** A fork, and an envelope that names an unknown entry, each stop all remote use.
- **HST-2.** From a removal on nothing is opened from the device or sealed to it.
- **HST-3.** A word that is not in the table, or from a device that may not say it, is refused.
- **HST-4.** A request that names a thing the host does not serve gets the same answer as one that names a thing that never was.
- **HST-5.** No count, number or gap differs by what is left out.
- **HST-6.** A send approval is refused for another card, digest, button, device, host or value, a second time, and after 2 minutes.
- **HST-7.** A passkey's assertion is refused for another origin or site, and with the flag UV not set.
- **HST-8.** A browser is refused on the 30th day after its last `opened` and not before, and is not taken back.
- **HST-9.** The limits of Section 10.7 hold across restarts.
- **HST-10.** Nothing but `erase` and `taken_back` is sealed to a browser more than 5 minutes after its last request.
- **HST-11.** `erase` is sent at each connection until `erased` names it.
- **HST-12.** No word of a viewer whose earlier number is missing begins by itself.
- **HST-13.** A browser that never said `opened` is voided 30 days after the host took its entry.
- **HST-14.** An unknown `list` hash stops remote use, and the host names the device that sent it. Removing that device ends the stop where the relay's list has no such entry.
- **HST-15.** A word whose `chat.take_back` came first is not done.
- **HST-16.** No ID of a host shows an order or a count.
- **HST-17.** Every turn that a word from another device started is marked as begun away.
- **HST-18.** The limits of a browser count any 60 minutes and any 24 hours, and not the calendar's.
- **HST-19.** Each send a browser approved is told at the host and on the phones.
- **HST-20.** An `erase` that does not fit in one word has `all`, with `undelivered` still given.
- **HST-21.** A thing that is served again is not in the next `erase`.
- **HST-22.** What has the form of a secret is not in a command or an output that leaves the host.
- **HST-23.** Client data in another order, with a repeated name or with white space is refused, and so is a signature in the form of the other algorithm.
- **HST-24.** An envelope of a browser that the host voided is opened and answered `released`, and nothing else is sealed to that browser.
- **HST-25.** A host that was off for more than 30 days takes an `opened` that waited before it judges the browser, also where another word of that browser came first.
- **HST-26.** An entry without a known sender has no `sender`, and one with a sender has the name alone.
- **HST-27.** A `send.value` whose recipient's space the host does not know has no `recipientSpace`. A send approval made before that space changed is refused.

## Viewer (VWR)

- **VWR-1.** Once every page of a whole view came, what `have` does not name is deleted. With a page missing nothing is.
- **VWR-2.** Words are shown as received only after the host's receipt.
- **VWR-3.** A removal is shown as done at a host only after `list.confirmed`.
- **VWR-4.** A card that cannot be shown whole has no button.
- **VWR-5.** A value the reader does not know is read as Section 10 and the schema say, and an unknown member is passed over.
- **VWR-6.** What was sealed at or before an `erase` and is about a thing it names is passed over when it comes later. An `erase` that comes late does not delete what was sealed after it.
- **VWR-7.** Words that `undelivered` names are set apart before anything is deleted, also with `all`.
- **VWR-8.** An item of an unknown kind is passed over alone, and the rest of its list is read.
- **VWR-9.** An entry whose text is cut has no button.
- **VWR-10.** A `send.value` without `recipientSpace`, and one whose space is of a kind that is not known, is shown as going to a space that is not known, and never as to the owner's own. The name beside an unknown kind is not shown.
- **VWR-11.** An organization named as the viewer names the owner's own space is told apart from it.
- **VWR-12.** A send is approved by a button that its `send.value` named, and for the card, digest and value that were shown.
- **VWR-13.** A name with a character that turns the direction of a text leaves the text around it as it was. The word is read.

## Relay (REL)

- **REL-1.** An entry that does not name the last one is refused, but for the last one itself (REL-15), and the list stays as it was.
- **REL-2.** An envelope of an unknown version, form or size is refused, and nothing of it is logged.
- **REL-3.** An envelope from a session that did not claim the sending device is refused.
- **REL-4.** Of `latest` one is held for each sender and recipient.
- **REL-5.** The head of a `kept` envelope that ended is given out for 30 days without its ciphertext.
- **REL-6.** A removal, a sign-out and a leaving each end the device's session and connection and delete what waits for it.
- **REL-7.** A part of an approval that was given cannot be changed.
- **REL-8.** The word it gives a push service is the same for every envelope.
- **REL-9.** The first entry of a new list is refused from a session signed in more than 10 minutes ago, and where the last entry of the present list is not named.
- **REL-10.** Of two entries on top of the same one, the later is refused with `previous`, and no device is given it.
- **REL-11.** The 201st `kept` envelope that waits for a host, the 1,001st for a viewer and the 257th `live` one of a sender and recipient are each refused, and so is one that takes any of the three past 32 MiB for the account. A full box of one of the three refuses nothing of the other two.
- **REL-12.** A device whose role is `both` has the limit of a host. A head without its ciphertext counts for none of the limits of REL-11.
- **REL-13.** A `kept` envelope that was refused for a full box is taken under the same number once there is room.
- **REL-14.** Where the heads of the ended `kept` envelopes that a device sent take 32 MiB, a new `kept` one of that device is refused as for a full box, and one of another device is taken. Where those of an account take 128 MiB, one of any device is refused. No head is deleted before its 30 days are over, but for those of a device that was removed or left, which are deleted then.
- **REL-15.** The last entry sent again byte for byte is answered as at first, and the list and what the devices are told stay as they were. An earlier entry sent again is refused with `previous`.
- **REL-16.** A session that claimed a device is refused the claim of another. After a sign-out and a new sign-in the claim is taken.
- **REL-17.** The first entry of a list in the place of another is refused from a session whose person signed in more than 10 minutes ago, also where the session itself is newer, and any first entry from a session that is not bound to a key of an app's.
- **REL-18.** A push token is taken from the session of that phone alone, and for no other kind of device. After a removal, a leaving, a sign-out, and an answer of the push service that it does not know the token, none is kept.
- **REL-19.** A phone with an open connection is sent no push. Of those asked close together one is sent.
- **REL-20.** A reader token is given to the session of that phone alone and for no other kind of device, and a new one ends the one before. After a removal, a sign-out and its 30 days it is refused.
- **REL-21.** A reader token reads the `kept` envelopes that wait for its device and asked for it to be woken, at most 5, and reading changes nothing. Every other route refuses it.
