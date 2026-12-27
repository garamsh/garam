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

## Approval (APP)

- **APP-1.** An approval that is over 2 minutes old, or was used, is refused.
- **APP-2.** By QR code: a changed offer, a changed proof and a code of the same side are each refused.
- **APP-3.** By numbers: an offer that does not match the commitment, a second commitment and a wrong number are each refused.
- **APP-4.** Both devices work out the same two numbers, and either differs where any member of either offer does.
- **APP-5.** The fifth wrong number within an hour ends approvals by numbers for an hour, also after a restart.
- **APP-6.** A new device refuses a list that does not hold the hash it was told, and one in which its own entry is signed by another device or holds another object.
- **APP-7.** A new device of another kind than the person chose is refused.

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
- **HST-10.** Nothing but `erase` is sealed to a browser more than 5 minutes after its last request.
- **HST-11.** `erase` is sent at each connection until `erased` names it.
- **HST-12.** No word of a viewer whose earlier number is missing begins by itself.

## Viewer (VWR)

- **VWR-1.** Once every page of a whole view came, what `have` does not name is deleted. With a page missing nothing is.
- **VWR-2.** Words are shown as received only after the host's receipt.
- **VWR-3.** A removal is shown as done at a host only after `list.confirmed`.
- **VWR-4.** A card that cannot be shown whole has no button.
- **VWR-5.** A value the reader does not know is read as Section 10 and the schema say, and an unknown member is passed over.

## Relay (REL)

- **REL-1.** An entry that does not name the last one is refused, and the list stays as it was.
- **REL-2.** An envelope of an unknown version, form or size is refused, and nothing of it is logged.
- **REL-3.** An envelope from a session that did not claim the sending device is refused.
- **REL-4.** Of `latest` one is held for each sender and recipient.
- **REL-5.** The head of a `kept` envelope that ended is given out for 30 days without its ciphertext.
- **REL-6.** A removal, a sign-out and a leaving each end the device's session and connection and delete what waits for it.
- **REL-7.** A part of an approval that was given cannot be changed.
- **REL-8.** The word it gives a push service is the same for every envelope.
