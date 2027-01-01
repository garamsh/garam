import 'package:flutter/material.dart';

import '../design/bot_avatar.dart';
import '../design/initial_avatar.dart';
import '../host/bot_look.dart';

/// Whom a message is from or to: a bot's face, or a person's first
/// letter.
class MessageFace extends StatelessWidget {
  const MessageFace({
    super.key,
    required this.bot,
    required this.name,
    this.look,
    required this.size,
  });

  final bool bot;
  final String name;
  final BotLook? look;
  final double size;

  @override
  Widget build(BuildContext context) => bot
      ? ExcludeSemantics(
          child: BotAvatar(
            look: look ?? const BotLook(BotColor.indigo),
            state: null,
            size: size,
            headOnly: true,
          ),
        )
      : InitialAvatar(name, size: size);
}
