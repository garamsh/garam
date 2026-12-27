import 'package:flutter/material.dart';

import '../design/bot_avatar.dart';
import '../design/measures.dart';
import '../design/wide_button.dart';
import '../host/bot_look.dart';
import '../l10n/app_localizations.dart';
import 'password_screen.dart';
import 'session_port.dart';
import 'wordmark.dart';

/// The first screen of a phone that is not signed in.
class StartScreen extends StatelessWidget {
  const StartScreen({super.key, required this.session});

  final SessionPort session;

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

  @override
  Widget build(BuildContext context) => Scaffold(
    body: SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          StartMeasures.side,
          0,
          StartMeasures.side,
          StartMeasures.bottom,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: StartMeasures.buttonGap,
          children: [
            Expanded(
              child: Center(
                child: SingleChildScrollView(
                  child: Column(
                    children: [
                      Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        crossAxisAlignment: CrossAxisAlignment.end,
                        children: [
                          for (final bot in _crew) _face(context, bot),
                        ],
                      ),
                      const SizedBox(height: StartMeasures.markTop),
                      const Wordmark(),
                    ],
                  ),
                ),
              ),
            ),
            WideButton(
              label: Words.of(context).signInPassword,
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => PasswordScreen(session: session),
                ),
              ),
            ),
          ],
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
