import '../l10n/app_localizations.dart';
import 'session_port.dart';

/// What a screen says of a sign-in garam did not open.
String refusalWords(Words words, SignInRefusal why) => switch (why) {
  SignInRefusal.wrong => words.wrongPassword,
  SignInRefusal.tooMany => words.tooManyTries,
  SignInRefusal.erasing => words.accountErasing,
  SignInRefusal.expired => words.signInUnfinished,
  SignInRefusal.unreachable => words.unreachable,
  SignInRefusal.unanswered => words.maybeMade,
  SignInRefusal.passwordUnsure => words.passwordMaybeChanged,
  SignInRefusal.mailOff => words.mailOff,
  SignInRefusal.notAddress => words.emailRefused,
  SignInRefusal.addedRecently => words.addedRecently,
  SignInRefusal.clock => words.clockWrong,
  SignInRefusal.nameTaken => words.usernameTaken,
  SignInRefusal.codeRejected => words.codeRejected,
  SignInRefusal.accountAbsent => words.accountAbsent,
  SignInRefusal.accountExists || SignInRefusal.elsewhere => words.accountExists,
  SignInRefusal.mailSuppressed => words.mailSuppressed,
  SignInRefusal.notTaken => words.notTaken,
  SignInRefusal.otherAccount => words.otherAccount,
};

/// What a screen says of an address whose accounts have no password:
/// [made] are the providers they were made with, and [here] says this
/// phone has a button for one of them.
String madeElsewhereWords(
  Words words,
  Set<SignInWith> made, {
  required bool here,
  required bool iPhone,
}) {
  if (!here && !iPhone && made.length == 1 && made.first == SignInWith.apple) {
    return words.madeWithAppleElsewhere;
  }
  final names = [
    for (final way in SignInWith.values)
      if (made.contains(way))
        switch (way) {
          SignInWith.google => 'Google',
          SignInWith.apple => 'Apple',
        },
  ].join('·');
  return here ? words.madeWith(names) : words.madeWithElsewhere(names);
}
