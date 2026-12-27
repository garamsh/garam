import 'package:flutter/material.dart';

import '../host/bot_look.dart';
import 'bot_avatar.dart';
import 'measures.dart';

/// Three bots standing close, as the drawings show them.
class Crew extends StatelessWidget {
  const Crew({super.key});

  static const _bots = [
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
  Widget build(BuildContext context) => Row(
    mainAxisAlignment: MainAxisAlignment.center,
    crossAxisAlignment: CrossAxisAlignment.end,
    children: [for (final bot in _bots) _face(context, bot)],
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
