import 'dart:async';

import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/provider_colours.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'apple_button.dart';
import 'forgot_screen.dart';
import 'password_screen.dart';
import 'provider_ways.dart';
import 'refusal_words.dart';
import 'register_screen.dart';
import 'session_port.dart';
import 'wordmark.dart';

/// The first screen of a phone that is not signed in. It offers the ways
/// garam has on, so it reads them before it draws a button.
class StartScreen extends StatefulWidget {
  const StartScreen({super.key, required this.session, this.unsure = false});

  final SessionPort session;

  /// Whether a deletion was asked for and nothing answered.
  final bool unsure;

  @override
  State<StartScreen> createState() => _StartScreenState();
}

class _StartScreenState extends State<StartScreen> {
  Offers? _offers;
  var _unreached = false;
  var _busy = false;
  SignInRefusal? _refused;

  @override
  void initState() {
    super.initState();
    unawaited(_read());
  }

  Future<void> _read() async {
    setState(() => _unreached = false);
    try {
      final offers = await widget.session.offers();
      if (mounted) setState(() => _offers = offers);
    } on SignInRefused {
      if (mounted) setState(() => _unreached = true);
    }
  }

  Future<void> _signIn(SignInWith way) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _refused = null;
    });
    final refused = await signInWithProvider(context, widget.session, way);
    if (!mounted) return;
    setState(() {
      _busy = false;
      _refused = refused;
    });
  }

  void _password() {
    setState(() => _refused = null);
    unawaited(
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => PasswordScreen(
            signIn: widget.session.signIn,
            onRegister: _register,
            onForgot: _offers?.email ?? false ? _forgot : null,
          ),
        ),
      ),
    );
  }

  void _forgot() {
    unawaited(
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) =>
              ForgotScreen(session: widget.session, ways: _offers!.ways),
        ),
      ),
    );
  }

  /// The password screen gives way to it, so back is the first screen.
  void _register() {
    setState(() => _refused = null);
    unawaited(
      Navigator.of(context).pushAndRemoveUntil(
        MaterialPageRoute<void>(
          builder: (_) =>
              RegisterScreen(session: widget.session, offers: _offers!),
        ),
        (route) => route.isFirst,
      ),
    );
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    body: SafeArea(
      child: CustomScrollView(
        slivers: [
          // Fills the screen, and scrolls where large text outgrows it.
          // The padding is inside: the sliver fills past one outside it.
          SliverFillRemaining(
            hasScrollBody: false,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(
                StartMeasures.side,
                0,
                StartMeasures.side,
                StartMeasures.bottom,
              ),
              child: _unreached ? _offline(context) : _start(context),
            ),
          ),
        ],
      ),
    ),
  );

  Widget _offline(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Expanded(
          child: Padding(
            padding: const EdgeInsets.only(bottom: StartMeasures.offlineBottom),
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                const Wordmark(),
                const SizedBox(height: StartMeasures.offlineMarkBottom),
                Semantics(
                  header: true,
                  child: Text(
                    words.offlineTitle,
                    textAlign: TextAlign.center,
                    style: StartMeasures.offlineTitle.style(palette.foreground),
                  ),
                ),
                const SizedBox(height: StartMeasures.offlineBodyTop),
                Text(
                  words.offlineBody,
                  textAlign: TextAlign.center,
                  style: StartMeasures.offlineBody.style(
                    palette.mutedForeground,
                  ),
                ),
              ],
            ),
          ),
        ),
        if (widget.unsure) _unsure(context),
        WideButton(label: words.retry, primary: true, onPressed: _read),
      ],
    );
  }

  Widget _start(BuildContext context) {
    final offers = _offers;
    final apple = offers?.ways.contains(SignInWith.apple) ?? false;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        // Shrunk where large letters would take it past a narrow screen.
        const Expanded(
          child: Center(
            child: FittedBox(fit: BoxFit.scaleDown, child: Wordmark()),
          ),
        ),
        if (offers != null)
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: apple
                ? StartMeasures.appleButtonGap
                : StartMeasures.buttonGap,
            children: _ways(context, offers.ways, apple: apple),
          ),
      ],
    );
  }

  List<Widget> _ways(
    BuildContext context,
    Set<SignInWith> offers, {
    required bool apple,
  }) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final edge = ProviderColours.edgeBeside(Theme.of(context).brightness);
    final height = apple
        ? StartMeasures.appleButtonHeight
        : ButtonMeasures.tallHeight;
    return [
      if (widget.unsure) _unsure(context),
      if (_refused case final why?)
        Padding(
          padding: const EdgeInsets.only(bottom: StartMeasures.refusalBottom),
          child: Semantics(
            liveRegion: true,
            child: Text(
              refusalWords(words, why),
              textAlign: TextAlign.center,
              style: StartMeasures.refusal.style(palette.danger),
            ),
          ),
        ),
      if (apple)
        AppleButton(busy: _busy, onPressed: () => _signIn(SignInWith.apple)),
      if (offers.contains(SignInWith.google))
        GoogleButton(
          label: words.signInGoogle,
          beside: apple,
          busy: _busy,
          onPressed: () => _signIn(SignInWith.google),
        ),
      WideButton(
        label: words.signInPassword,
        height: height,
        text: apple ? StartMeasures.appleRowLabel : ButtonMeasures.label,
        edge: offers.isEmpty ? null : edge,
        busy: _busy,
        onPressed: _password,
      ),
      _textButton(
        words.createAccount,
        StartMeasures.create.style(palette.foreground),
        _register,
      ),
      Wrap(
        alignment: WrapAlignment.center,
        spacing: StartMeasures.legalGap,
        children: [
          _legal(context, LegalPage.privacy, words.privacyShort),
          _legal(context, LegalPage.terms, words.termsShort),
        ],
      ),
    ];
  }

  Widget _unsure(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: StartMeasures.refusalBottom),
    child: Semantics(
      liveRegion: true,
      child: Text(
        Words.of(context).deletionUnsure,
        textAlign: TextAlign.center,
        style: StartMeasures.refusal.style(paletteOf(context).foreground),
      ),
    ),
  );

  Widget _legal(BuildContext context, LegalPage page, String label) =>
      Semantics(
        container: true,
        link: true,
        child: InkWell(
          onTap: () => widget.session.read(
            page,
            korean: Localizations.localeOf(context).languageCode == 'ko',
          ),
          child: ConstrainedBox(
            constraints: BoxConstraints(
              minWidth: StartMeasures.legalWidth,
              minHeight: _pressHeight(context),
            ),
            child: Center(
              widthFactor: 1,
              heightFactor: 1,
              child: Text(
                label,
                style: StartMeasures.legal.style(
                  paletteOf(context).mutedForeground,
                ),
              ),
            ),
          ),
        ),
      );

  double _pressHeight(BuildContext context) =>
      Theme.of(context).platform == TargetPlatform.android
      ? StartMeasures.legalHeightAndroid
      : StartMeasures.legalHeight;

  Widget _textButton(String label, TextStyle style, VoidCallback onPressed) =>
      Semantics(
        container: true,
        button: true,
        child: InkWell(
          onTap: onPressed,
          child: ConstrainedBox(
            constraints: BoxConstraints(minHeight: _pressHeight(context)),
            child: Center(heightFactor: 1, child: Text(label, style: style)),
          ),
        ),
      );
}
