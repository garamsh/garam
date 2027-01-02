import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../home/hidden_marks.dart';
import '../host/host_port.dart';

/// A bot's question in its chat, as plain words: a press opens the
/// card, which offers what can be answered on a phone.
class CardLineView extends StatelessWidget {
  const CardLineView(this.line, {super.key, required this.onOpen});

  final CardLine line;

  /// Null where the card cannot be opened.
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: ConversationMeasures.gap),
      child: Semantics(
        container: true,
        button: onOpen != null,
        onTap: onOpen,
        excludeSemantics: true,
        label: seen(line.text),
        child: InkWell(
          onTap: onOpen,
          child: ConstrainedBox(
            constraints: const BoxConstraints(
              // Android's least target, above the iPhone's 44.
              minHeight: kMinInteractiveDimension,
            ),
            child: Row(
              spacing: SendLineMeasures.gap,
              children: [
                Line(
                  LineIcon.question,
                  size: SendLineMeasures.icon,
                  color: line.waits ? palette.warn : palette.mutedForeground,
                ),
                Expanded(
                  child: Text(
                    seen(line.text),
                    maxLines: 3,
                    overflow: TextOverflow.ellipsis,
                    style: SendLineMeasures.text.style(
                      line.waits ? palette.foreground : palette.mutedForeground,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
