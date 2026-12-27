import 'dart:async';

import 'package:flutter/material.dart';

import '../design/bot_avatar.dart';
import '../design/measures.dart';
import '../design/provider_colours.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../host/bot_look.dart';
import '../l10n/app_localizations.dart';
import 'age_screen.dart';
import 'apple_button.dart';
import 'password_screen.dart';
import 'refusal_words.dart';
import 'session_port.dart';
import 'wordmark.dart';

/// The first screen of a phone that is not signed in. It offers the ways
/// garam has on, so it reads them before it draws a button.
class StartScreen extends StatefulWidget {
  const StartScreen({super.key, required this.session});

  final SessionPort session;

  @override
  State<StartScreen> createState() => _StartScreenState();
}

class _StartScreenState extends State<StartScreen> {
  static const _crew = [
    (
      look: BotLook(BotColor.teal, head: BotHeadwear.antenna),
      side: StartMeasures.face,
    ),
    (
      look: BotLook(BotColor.lime, head: BotHeadwear.cap),
      side: StartMeasures.faceLarge,
    ),
    (
      look: BotLook(BotColor.indigo, head: BotHeadwear.headset),
      side: StartMeasures.face,
    ),
  ];

  Set<SignInWith>? _offers;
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
    SignInRefusal? refused;
    try {
      final unmade = await widget.session.signInWith(way);
      if (unmade != null && mounted) {
        refused = await Navigator.of(context).push(
          MaterialPageRoute<SignInRefusal>(
            builder: (_) => AgeScreen(session: widget.session, account: unmade),
          ),
        );
      }
    } on SignInRefused catch (refusal) {
      refused = refusal.why;
    }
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
          builder: (_) => PasswordScreen(session: widget.session),
        ),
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
        WideButton(label: words.retry, primary: true, onPressed: _read),
      ],
    );
  }

  Widget _start(BuildContext context) {
    final offers = _offers;
    final apple = offers?.contains(SignInWith.apple) ?? false;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Expanded(
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Row(
                mainAxisAlignment: MainAxisAlignment.center,
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [for (final bot in _crew) _face(context, bot)],
              ),
              const SizedBox(height: StartMeasures.markTop),
              const Wordmark(),
            ],
          ),
        ),
        if (offers != null)
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: apple
                ? StartMeasures.appleButtonGap
                : StartMeasures.buttonGap,
            children: _ways(context, offers, apple: apple),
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
    final google = ProviderColours.google(Theme.of(context).brightness);
    final height = apple
        ? StartMeasures.appleButtonHeight
        : ButtonMeasures.tallHeight;
    return [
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
        WideButton(
          label: words.signInGoogle,
          height: height,
          text: apple ? StartMeasures.appleRowGoogle : ButtonMeasures.label,
          leading: Image.asset(
            'assets/sign-in/google-g.png',
            width: StartMeasures.providerIcon,
            height: StartMeasures.providerIcon,
            excludeFromSemantics: true,
          ),
          fill: google.fill,
          ink: google.label,
          edge: google.edge,
          busy: _busy,
          onPressed: () => _signIn(SignInWith.google),
        ),
      WideButton(
        label: words.signInPassword,
        height: height,
        text: apple ? StartMeasures.appleRowLabel : ButtonMeasures.label,
        edge: offers.isEmpty ? null : google.edge,
        busy: _busy,
        onPressed: _password,
      ),
      Row(
        mainAxisAlignment: MainAxisAlignment.center,
        spacing: StartMeasures.legalGap,
        children: [
          _legal(context, LegalPage.privacy, words.privacyShort),
          _legal(context, LegalPage.terms, words.termsShort),
        ],
      ),
    ];
  }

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
            constraints: const BoxConstraints(
              minWidth: StartMeasures.legalWidth,
              minHeight: StartMeasures.legalHeight,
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

  /// Each takes a little less room than it is drawn in, so they stand
  /// close.
  Widget _face(BuildContext context, ({BotLook look, double side}) bot) {
    final pixels = (bot.side * MediaQuery.devicePixelRatioOf(context)).round();
    return SizedBox(
      width: bot.side - 2 * StartMeasures.faceOverlap,
      height: bot.side,
      child: OverflowBox(
        maxWidth: bot.side,
        child: Stack(
          children: [
            for (final layer in botLayers(bot.look))
              Image.asset(
                layer,
                width: bot.side,
                height: bot.side,
                cacheWidth: pixels,
                excludeFromSemantics: true,
              ),
          ],
        ),
      ),
    );
  }
}
