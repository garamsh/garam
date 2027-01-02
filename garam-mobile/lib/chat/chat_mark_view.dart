import 'package:flutter/material.dart';

import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/bot_chat.dart';

/// The mark in front of a chat's name: the ring of a running turn, or the
/// dot in a circle of one that waits for the owner.
class ChatMarkView extends StatelessWidget {
  const ChatMarkView(this.mark, {super.key, this.size = ChatMarkMeasures.side});

  final ChatMark mark;
  final double size;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return SizedBox.square(
      dimension: size,
      child: switch (mark) {
        ChatMark.none => null,
        ChatMark.working => Center(child: WorkingRing(palette.info)),
        ChatMark.yours => Line(
          LineIcon.question,
          size: size,
          color: palette.warn,
        ),
      },
    );
  }
}
