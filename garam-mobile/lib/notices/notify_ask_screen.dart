/// Asks once whether to be told of new messages, where the system does not
/// ask itself (Android 11 and 12).
library;

import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../devices/link_page.dart';
import '../devices/page_tile.dart';
import '../l10n/app_localizations.dart';
import 'notices_port.dart';

class NotifyAskScreen extends StatelessWidget {
  const NotifyAskScreen({super.key, required this.notices});

  final NoticesPort notices;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    Future<void> answer(bool on) async {
      final navigator = Navigator.of(context);
      await notices.turn(on);
      if (context.mounted) navigator.pop();
    }

    return LinkPage(
      back: false,
      middle: const PageTile(LineIcon.bell, iconSize: NotifyMeasures.tileIcon),
      title: words.notifyAsk,
      lines: [words.notifyAskSays],
      foot: [
        ChoiceButtons(tall: true, gap: NotifyMeasures.buttonGap, [
          (
            label: words.notifyDecline,
            primary: false,
            onPressed: () => answer(false),
          ),
          (
            label: words.notifyAccept,
            primary: true,
            onPressed: () => answer(true),
          ),
        ]),
      ],
    );
  }
}
