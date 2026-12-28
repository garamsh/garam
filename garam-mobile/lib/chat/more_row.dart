import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

/// The line that reads more of a chat from the PC: a press, the wait, or
/// that it failed and a press to try again.
class MoreRow extends StatelessWidget {
  const MoreRow(
    this.state, {
    super.key,
    required this.label,
    required this.onRead,
  });

  final More state;
  final String label;
  final VoidCallback onRead;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final style = ConversationMeasures.time.style(
      paletteOf(context).mutedForeground,
    );
    final said = switch (state) {
      More.loading => words.loading,
      More.failed => '${words.loadFailed} · ${words.reload}',
      More.there || More.none => label,
    };
    final press = state == More.loading ? null : onRead;
    return Semantics(
      container: true,
      button: press != null,
      liveRegion: state != More.there,
      child: InkWell(
        onTap: press,
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            minHeight: ConversationMeasures.moreHeight,
          ),
          child: Center(
            heightFactor: 1,
            child: Text(said, textAlign: TextAlign.center, style: style),
          ),
        ),
      ),
    );
  }
}
