import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';

import '../design/back_arrow.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'refusal_words.dart';
import 'session_port.dart';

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
    return Scaffold(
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
                      padding: const EdgeInsets.only(top: AgeMeasures.nameTop),
                      child: Text(
                        words.accountName(name),
                        style: AgeMeasures.name.style(palette.mutedForeground),
                      ),
                    ),
                  const SizedBox(height: AgeMeasures.boxTop),
                  _age(context),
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
                  _again(context),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _age(BuildContext context) {
    final palette = paletteOf(context);
    return MergeSemantics(
      child: Semantics(
        checked: _confirmed,
        child: InkWell(
          onTap: () => setState(() => _confirmed = !_confirmed),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: AgeMeasures.rowHeight),
            child: Row(
              spacing: AgeMeasures.boxGap,
              children: [
                Container(
                  width: AgeMeasures.box,
                  height: AgeMeasures.box,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: _confirmed ? palette.primary : null,
                    borderRadius: BorderRadius.circular(AgeMeasures.boxRadius),
                    border: Border.all(
                      width: AgeMeasures.boxEdge,
                      color: _confirmed
                          ? palette.primary
                          : _missed
                          ? palette.danger
                          : palette.input,
                    ),
                  ),
                  child: _confirmed
                      ? Line(
                          LineIcon.check,
                          size: AgeMeasures.tick,
                          color: palette.primaryForeground,
                        )
                      : null,
                ),
                Expanded(
                  child: Text(
                    Words.of(context).ageLabel,
                    style: AgeMeasures.age.style(palette.foreground),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _again(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Wrap(
      alignment: WrapAlignment.center,
      crossAxisAlignment: WrapCrossAlignment.center,
      spacing: AgeMeasures.againGap,
      children: [
        Text(
          words.haveAccount,
          style: AgeMeasures.again.style(palette.mutedForeground),
        ),
        Semantics(
          container: true,
          link: true,
          child: InkWell(
            onTap: () => Navigator.of(context).pop(),
            child: ConstrainedBox(
              constraints: const BoxConstraints(
                minHeight: StartMeasures.legalHeight,
              ),
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: AgeMeasures.linkSide,
                ),
                child: Center(
                  widthFactor: 1,
                  heightFactor: 1,
                  child: Text(
                    words.signIn,
                    style: AgeMeasures.againLink.style(palette.foreground),
                  ),
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}
