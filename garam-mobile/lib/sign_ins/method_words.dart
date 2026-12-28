import '../l10n/app_localizations.dart';

/// What a way to sign in is called.
String methodName(Words words, String kind) => switch (kind) {
  'google' => 'Google',
  'apple' => 'Apple',
  'email' => words.emailWay,
  'username' => words.usernameWay,
  _ => words.otherWayName,
};
