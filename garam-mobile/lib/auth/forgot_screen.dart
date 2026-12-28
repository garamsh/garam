import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'form_input.dart';
import 'form_page.dart';
import 'refusal_words.dart';
import 'reset_screen.dart';
import 'session_port.dart';

final _address = RegExp(r'^[!-?A-~]+@[!-?A-~]+$');

/// Asking for a code to set a new password with.
class ForgotScreen extends StatefulWidget {
  const ForgotScreen({super.key, required this.session, this.ways = const {}});

  final SessionPort session;

  /// The providers this phone can sign in with.
  final Set<SignInWith> ways;

  @override
  State<ForgotScreen> createState() => _ForgotScreenState();
}

class _ForgotScreenState extends State<ForgotScreen> {
  final _email = TextEditingController();
  var _unfit = false;
  var _busy = false;
  SignInRefusal? _refused;

  @override
  void dispose() {
    _email.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    if (_busy) return;
    final email = _email.text.trim();
    final fit = _address.hasMatch(email);
    setState(() {
      _unfit = !fit;
      _refused = null;
      _busy = fit;
    });
    if (!fit) return;
    try {
      final code = await widget.session.mailCode(email);
      if (!mounted) return;
      setState(() => _busy = false);
      await Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => ResetScreen(
            session: widget.session,
            email: email,
            code: code,
            ways: widget.ways,
          ),
        ),
      );
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        _refused = refusal.why;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return FormPage(
      title: words.forgotPassword,
      children: [
        FormInput(
          label: words.emailField,
          controller: _email,
          hints: const [AutofillHints.email],
          keyboard: TextInputType.emailAddress,
          action: TextInputAction.done,
          onDone: _send,
          locked: _busy,
          error: _unfit || _refused == SignInRefusal.notAddress
              ? words.emailRefused
              : null,
        ),
        if (_refused case final why? when why != SignInRefusal.notAddress)
          FormRefusal(refusalWords(words, why), top: FormMeasures.refusalTop),
        const SizedBox(height: FormMeasures.buttonTop),
        WideButton(
          label: _busy ? words.sendingCode : words.sendCode,
          primary: true,
          busy: _busy,
          onPressed: _send,
        ),
        const SizedBox(height: FormMeasures.linkTop),
        Center(
          child: FormLink(
            words.backToSignIn,
            onPressed: () => Navigator.of(context).pop(),
          ),
        ),
      ],
    );
  }
}
