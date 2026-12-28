import 'account.dart';

/// Opens [account], telling it where this is the first run after an
/// install: an iPhone keeps its key store past the app, so what an
/// earlier one left there is deleted then. Where the store cannot be
/// used on what may be a first run, nothing is read or deleted, and it
/// is settled before a sign-in.
Future<void> openAccount(
  Account account, {
  required Future<bool?> Function() ran,
  required Future<void> Function() setRan,
}) async {
  Future<void> open(bool before) async {
    await account.open(firstRun: !before);
    if (!before) await setRan();
  }

  final before = await ran() ?? false;
  if (before || await account.vault.readable()) return open(before);
  account.openUnread(() async {
    if (!await account.vault.readable()) throw Exception('key store');
    await open(false);
  });
}
