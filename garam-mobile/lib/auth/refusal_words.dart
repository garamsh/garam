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
