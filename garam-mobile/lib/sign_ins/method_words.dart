import '../l10n/app_localizations.dart';
import 'ways_port.dart';

/// What a way to sign in is called.
String methodName(Words words, String kind) => switch (kind) {
  'google' => 'Google',
  'apple' => 'Apple',
  'email' => words.emailWay,
  'username' => words.usernameWay,
  _ => words.otherWayName,
};

/// What a refusal is said as where no sheet of its own says it.
String methodRefusalWords(Words words, MethodRefusal why) => switch (why) {
  MethodRefusal.tooMany => words.tooManyTries,
  MethodRefusal.proof => words.signInUnfinished,
  MethodRefusal.codeRejected => words.codeRejected,
  MethodRefusal.notTaken => words.notTaken,
  MethodRefusal.mailOff => words.mailOff,
  MethodRefusal.mailSuppressed => words.mailSuppressed,
  MethodRefusal.notAddress => words.emailRefused,
  MethodRefusal.signInAgain => words.methodsSignInAgain,
  MethodRefusal.elsewhere => words.emailElsewhere,
  MethodRefusal.otherWay ||
  MethodRefusal.addedRecently ||
  MethodRefusal.last ||
  MethodRefusal.exists ||
  MethodRefusal.unreachable => words.unreachable,
};
