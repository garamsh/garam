import 'dart:async';

import 'package:flutter/material.dart';

import '../auth/again_buttons.dart';
import '../auth/form_page.dart';
import '../auth/password_screen.dart';
import '../auth/refusal_words.dart';
import '../auth/session_port.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'ways_port.dart';

/// Signing in once more by one of the account's ways, which changing them
/// may take. It pops true once signed in.
class AgainScreen extends StatefulWidget {
  const AgainScreen({
    super.key,
    required this.port,
    required this.ways,
    required this.password,
  });

  final WaysPort port;

  /// The providers offered.
  final Set<SignInWith> ways;

  /// Whether the password is one of the ways offered.
  final bool password;

  @override
  State<AgainScreen> createState() => _AgainScreenState();
}

class _AgainScreenState extends State<AgainScreen> {
  var _busy = false;
  SignInRefusal? _refused;

  Future<void> _with(SignInWith way) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _refused = null;
    });
    try {
      if (await widget.port.signInAgainWith(way)) {
        if (mounted) Navigator.of(context).pop(true);
        return;
      }
    } on SignInRefused catch (refusal) {
      _refused = refusal.why;
    }
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _password() async {
    setState(() => _refused = null);
    final signed = await Navigator.of(context).push(
      MaterialPageRoute<bool>(
        builder: (screen) => PasswordScreen(
          signIn: widget.port.signInAgain,
          onSignedIn: () => Navigator.of(screen).pop(true),
        ),
      ),
    );
    if ((signed ?? false) && mounted) Navigator.of(context).pop(true);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final buttons = againButtons(
      context,
      ways: widget.ways,
      password: widget.password,
      busy: _busy,
      onProvider: _with,
      onPassword: _password,
    );
    return FormPage(
      title: words.signInAgainTitle,
      children: [
        Padding(
          padding: const EdgeInsets.only(
            top: CodeMeasures.sentTop,
            bottom: FormMeasures.buttonTop,
          ),
          child: Text(
            words.methodsSignInAgain,
            style: CodeMeasures.sent.style(palette.mutedForeground),
          ),
        ),
        for (final button in buttons) ...[
          button,
          SizedBox(height: againGap(widget.ways)),
        ],
        if (_refused case final why?) FormRefusal(refusalWords(words, why)),
      ],
    );
  }
}
