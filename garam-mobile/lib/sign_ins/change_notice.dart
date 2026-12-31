import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/small_button.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'method_words.dart';
import 'ways_port.dart';

/// Says that a way to sign in was added or taken off, with the way to the
/// list and a press that closes it.
class ChangeNotice extends StatelessWidget {
  const ChangeNotice(
    this.change, {
    super.key,
    required this.onOpen,
    required this.onClose,
  });

  final SignInChange change;
  final VoidCallback onOpen;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final day = change.at.toLocal();
    final known = const [
      'google',
      'apple',
      'email',
      'username',
    ].contains(change.kind);
    final name = methodName(words, change.kind);
    return Semantics(
      container: true,
      liveRegion: true,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          HomeMeasures.side,
          HomeMeasures.offlineGap,
          HomeMeasures.offlineGap,
          0,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.only(
                      top: HomeMeasures.offlineGap,
                    ),
                    child: Text(switch ((change.added, known)) {
                      (true, true) => words.wayAdded(name, day),
                      (false, true) => words.wayRemoved(name, day),
                      (true, false) => words.wayAddedOther(day),
                      (false, false) => words.wayRemovedOther(day),
                    }, style: HomeMeasures.offline.style(palette.foreground)),
                  ),
                ),
                IconButton(
                  onPressed: onClose,
                  tooltip: words.close,
                  icon: Line(
                    LineIcon.close,
                    size: HeaderMeasures.icon,
                    color: palette.mutedForeground,
                  ),
                ),
              ],
            ),
            const SizedBox(height: HomeMeasures.offlineGap),
            Align(
              alignment: Alignment.centerLeft,
              child: SmallButton(label: words.signInMethods, onPressed: onOpen),
            ),
            Divider(color: palette.border),
          ],
        ),
      ),
    );
  }
}
