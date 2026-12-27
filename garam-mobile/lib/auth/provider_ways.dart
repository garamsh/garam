import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/provider_colours.dart';
import '../design/wide_button.dart';
import 'age_screen.dart';
import 'session_port.dart';

/// Google's button, in the colours Google sets. [beside] says it stands
/// with Sign in with Apple, whose height and size it then takes.
class GoogleButton extends StatelessWidget {
  const GoogleButton({
    super.key,
    required this.label,
    required this.beside,
    required this.busy,
    required this.onPressed,
  });

  final String label;
  final bool beside;
  final bool busy;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final google = ProviderColours.google(Theme.of(context).brightness);
    return WideButton(
      label: label,
      height: beside
          ? StartMeasures.appleButtonHeight
          : ButtonMeasures.tallHeight,
      text: beside ? StartMeasures.appleRowGoogle : ButtonMeasures.label,
      leading: Image.asset(
        'assets/sign-in/google-g.png',
        width: StartMeasures.providerIcon,
        height: StartMeasures.providerIcon,
        excludeFromSemantics: true,
      ),
      fill: google.fill,
      ink: google.label,
      edge: google.edge,
      busy: busy,
      onPressed: onPressed,
    );
  }
}

/// Signs in with [way], asking a person with no account yet for their age.
/// Answers why nothing opened, where the screen has to say it.
Future<SignInRefusal?> signInWithProvider(
  BuildContext context,
  SessionPort session,
  SignInWith way, {
  bool aged = false,
}) async {
  try {
    final unmade = await session.signInWith(way, aged: aged);
    if (unmade == null || !context.mounted) return null;
    return await Navigator.of(context).push(
      MaterialPageRoute<SignInRefusal>(
        builder: (_) => AgeScreen(session: session, account: unmade),
      ),
    );
  } on SignInRefused catch (refusal) {
    return refusal.why;
  }
}
