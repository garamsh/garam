import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../design/measures.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'form_input.dart';
import 'form_page.dart';
import 'refusal_words.dart';
import 'session_port.dart';

/// Signing in with a password. What is typed lives in this screen alone
/// and goes with it.
class PasswordScreen extends StatefulWidget {
  const PasswordScreen({
    super.key,
    required this.signIn,
    this.onRegister,
    this.onSignedIn,
    this.onForgot,
  });

  /// Throws [SignInRefused].
  final Future<void> Function(String username, String password) signIn;

  /// Goes to making an account; null where none is made from here.
  final VoidCallback? onRegister;

  /// What follows, where the screen is not taken away by the sign-in.
  final VoidCallback? onSignedIn;

  /// Goes to resetting the password; null where garam mails no code.
  final VoidCallback? onForgot;

  @override
  State<PasswordScreen> createState() => _PasswordScreenState();
}

class _PasswordScreenState extends State<PasswordScreen> {
  final _name = TextEditingController();
  final _password = TextEditingController();
  var _busy = false;
  SignInRefusal? _refused;

  @override
  void dispose() {
    _name.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _signIn() async {
    final name = _name.text.trim();
    final password = _password.text;
    if (_busy || name.isEmpty || password.isEmpty) return;
    setState(() {
      _busy = true;
      _refused = null;
    });
    try {
      await widget.signIn(name, password);
      // The phone may offer to keep the password it was typed into.
      TextInput.finishAutofillContext();
      if (mounted) widget.onSignedIn?.call();
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      _password.clear();
      setState(() {
        _busy = false;
        _refused = refusal.why;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return AutofillGroup(
      // Leaving without signing in offers nothing to keep.
      onDisposeAction: AutofillContextAction.cancel,
      child: FormPage(
        title: words.signInTitle,
        children: [
          FormInput(
            label: words.userField,
            controller: _name,
            hints: const [AutofillHints.username, AutofillHints.email],
            keyboard: TextInputType.emailAddress,
          ),
          FormInput(
            label: words.passwordField,
            controller: _password,
            hints: const [AutofillHints.password],
            secret: true,
            action: TextInputAction.done,
            onDone: _signIn,
          ),
          if (_refused case final why?)
            FormRefusal(refusalWords(words, why), top: FormMeasures.refusalTop),
          SizedBox(
            height: _refused == null
                ? FormMeasures.buttonTop
                : FormMeasures.refusedButtonTop,
          ),
          WideButton(
            label: _busy ? words.signingIn : words.signIn,
            primary: true,
            busy: _busy,
            onPressed: _signIn,
          ),
          if (widget.onForgot case final forgot?) ...[
            const SizedBox(height: FormMeasures.linkTop),
            Align(
              alignment: Alignment.centerLeft,
              child: FormLink(words.forgotPassword, onPressed: forgot),
            ),
          ],
          if (widget.onRegister case final register?) ...[
            const SizedBox(height: FormMeasures.asideTop),
            FormAside(
              question: words.noAccount,
              answer: words.createAccount,
              onPressed: register,
            ),
          ],
        ],
      ),
    );
  }
}
