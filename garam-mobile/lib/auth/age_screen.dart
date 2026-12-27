import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';

import '../design/back_arrow.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'form_page.dart';
import 'lock_gate.dart';
import 'refusal_words.dart';
import 'session_port.dart';
import 'tick_row.dart';

/// The confirmation of age before a provider's sign-in makes an account.
/// What the provider gave lives as long as this screen: leaving it or the
/// app drops it. It pops with why the first screen has to say something.
class AgeScreen extends StatefulWidget {
  const AgeScreen({super.key, required this.session, required this.account});

  final SessionPort session;
  final NewAccount account;

  @override
  State<AgeScreen> createState() => _AgeScreenState();
}

class _AgeScreenState extends State<AgeScreen> {
  late final AppLifecycleListener _life;
  late final _terms = TapGestureRecognizer()
    ..onTap = () => _read(LegalPage.terms);
  late final _privacy = TapGestureRecognizer()
    ..onTap = () => _read(LegalPage.privacy);
  var _confirmed = false;
  var _missed = false;
  var _busy = false;
  var _reading = false;
  SignInRefusal? _refused;

  @override
  void initState() {
    super.initState();
    _life = AppLifecycleListener(
      onHide: () {
        // A page opened to be read covers the app without leaving it.
        if (!_reading) Navigator.of(context).pop();
      },
      onResume: () => _reading = false,
    );
  }

  @override
  void dispose() {
    _life.dispose();
    _terms.dispose();
    _privacy.dispose();
    super.dispose();
  }

  void _read(LegalPage page) {
    _reading = true;
    unawaited(
      widget.session.read(
        page,
        korean: Localizations.localeOf(context).languageCode == 'ko',
      ),
    );
  }

  Future<void> _create() async {
    if (_busy) return;
    if (!_confirmed) return setState(() => _missed = true);
    setState(() {
      _busy = true;
      _refused = null;
    });
    try {
      await widget.account.create();
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      if (refusal.why case SignInRefusal.expired || SignInRefusal.erasing) {
        return Navigator.of(context).pop(refusal.why);
      }
      setState(() {
        _busy = false;
        _refused = refusal.why;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final consent = AgeMeasures.consent.style(palette.mutedForeground);
    final link = TextStyle(
      color: palette.foreground,
      decoration: TextDecoration.underline,
    );
    return Concealed(
      child: Scaffold(
        body: SafeArea(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const SizedBox(
                height: ChatHeaderMeasures.minHeight,
                child: Padding(
                  padding: EdgeInsets.only(left: ChatHeaderMeasures.start),
                  child: Align(
                    alignment: Alignment.centerLeft,
                    child: BackArrow(),
                  ),
                ),
              ),
              Expanded(
                child: ListView(
                  padding: const EdgeInsets.fromLTRB(
                    FormMeasures.side,
                    FormMeasures.top,
                    FormMeasures.side,
                    FormMeasures.side,
                  ),
                  children: [
                    Semantics(
                      header: true,
                      child: Text(
                        words.createAccount,
                        style: FormMeasures.title.style(palette.foreground),
                      ),
                    ),
                    if (widget.account.name case final name?)
                      Padding(
                        padding: const EdgeInsets.only(
                          top: AgeMeasures.nameTop,
                        ),
                        child: Text(
                          words.accountName(name),
                          style: AgeMeasures.name.style(
                            palette.mutedForeground,
                          ),
                        ),
                      ),
                    const SizedBox(height: AgeMeasures.boxTop),
                    TickRow(
                      checked: _confirmed,
                      missed: _missed,
                      onChanged: _busy
                          ? null
                          : (value) => setState(() => _confirmed = value),
                      words: TextSpan(text: words.ageLabel),
                      label: words.ageLabel,
                    ),
                    if (_missed && !_confirmed)
                      Semantics(
                        liveRegion: true,
                        child: Text(
                          words.ageRefused,
                          style: AgeMeasures.error.style(palette.danger),
                        ),
                      ),
                    if (_refused case final why?)
                      Padding(
                        padding: const EdgeInsets.only(
                          top: FormMeasures.refusalTop,
                        ),
                        child: Semantics(
                          liveRegion: true,
                          child: Text(
                            refusalWords(words, why),
                            style: FormMeasures.refusal.style(palette.danger),
                          ),
                        ),
                      ),
                    const SizedBox(height: AgeMeasures.buttonTop),
                    WideButton(
                      label: words.createAccount,
                      primary: true,
                      busy: _busy,
                      onPressed: _create,
                    ),
                    const SizedBox(height: AgeMeasures.consentTop),
                    Text.rich(
                      TextSpan(
                        children: [
                          TextSpan(text: words.consentBefore),
                          TextSpan(
                            text: words.terms,
                            style: link,
                            recognizer: _terms,
                          ),
                          TextSpan(text: words.consentBetween),
                          TextSpan(
                            text: words.privacyPolicy,
                            style: link,
                            recognizer: _privacy,
                          ),
                          TextSpan(text: words.consentAfter),
                        ],
                      ),
                      textAlign: TextAlign.center,
                      style: consent,
                    ),
                    const SizedBox(height: AgeMeasures.againTop),
                    FormAside(
                      question: words.haveAccount,
                      answer: words.signIn,
                      onPressed: () => Navigator.of(context).pop(),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
