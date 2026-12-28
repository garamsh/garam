import 'account.dart';

/// Opens [account], telling it where this is the first run after an
/// install: an iPhone keeps its key store past the app, so what an
/// earlier one left there is deleted then. Where the store cannot be
/// used, what says whether the app has run cannot be trusted either,
/// and nothing is deleted.
Future<void> openAccount(
  Account account, {
  required Future<bool?> Function() ran,
  required Future<void> Function() setRan,
}) async {
  if (!await account.vault.readable()) return account.open(firstRun: false);
  final before = await ran() ?? false;
  await account.open(firstRun: !before);
  if (!before) await setRan();
}
