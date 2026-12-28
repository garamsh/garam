import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/provider_colours.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'apple_button.dart';
import 'provider_ways.dart';
import 'session_port.dart';

/// The room between [againButtons], which Apple's own button widens.
double againGap(Set<SignInWith> ways) => ways.contains(SignInWith.apple)
    ? DeletionMeasures.providerGap
    : DeletionMeasures.buttonGap;

/// The buttons a person signs in once more with: the providers of [ways]
/// and, with [password], the password.
List<Widget> againButtons(
  BuildContext context, {
  required Set<SignInWith> ways,
  required bool busy,
  required void Function(SignInWith way) onProvider,
  required VoidCallback onPassword,
  bool password = true,
}) {
  final words = Words.of(context);
  final apple = ways.contains(SignInWith.apple);
  final edge = ProviderColours.edgeBeside(Theme.of(context).brightness);
  return [
    if (apple)
      AppleButton(busy: busy, onPressed: () => onProvider(SignInWith.apple)),
    if (ways.contains(SignInWith.google))
      GoogleButton(
        label: words.signInGoogle,
        beside: apple,
        busy: busy,
        onPressed: () => onProvider(SignInWith.google),
      ),
    if (password)
      WideButton(
        label: words.signInPassword,
        height: apple
            ? StartMeasures.appleButtonHeight
            : ButtonMeasures.tallHeight,
        text: apple ? StartMeasures.appleRowLabel : ButtonMeasures.label,
        edge: ways.isEmpty ? null : edge,
        busy: busy,
        onPressed: onPassword,
      ),
  ];
}
