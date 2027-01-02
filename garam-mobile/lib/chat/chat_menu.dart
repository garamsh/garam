/// The sheet a held chat opens.
library;

import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../devices/sheet.dart';
import '../host/bot_chat.dart';
import '../l10n/app_localizations.dart';

enum ChatAction { rename, archive, unarchive, delete }

Future<ChatAction?> chooseChatAction(
  BuildContext context,
  BotChat chat, {
  required bool archived,
}) => showSheet<ChatAction>(context, (context) {
  final words = Words.of(context);
  final palette = paletteOf(context);
  Widget item(ChatAction action, LineIcon icon, String label) {
    final danger = action == ChatAction.delete;
    return InkWell(
      onTap: () => Navigator.of(context).pop(action),
      child: Container(
        constraints: const BoxConstraints(minHeight: ChatMenuMeasures.row),
        padding: const EdgeInsets.symmetric(horizontal: ChatMenuMeasures.side),
        child: Row(
          spacing: ChatMenuMeasures.gap,
          children: [
            Line(
              icon,
              size: ChatMenuMeasures.icon,
              color: danger ? palette.danger : palette.mutedForeground,
            ),
            Expanded(
              child: Text(
                label,
                style: ChatMenuMeasures.item.style(
                  danger ? palette.danger : palette.foreground,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  return SafeArea(
    top: false,
    child: SingleChildScrollView(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Container(
            padding: const EdgeInsets.fromLTRB(
              ChatMenuMeasures.side,
              ChatMenuMeasures.headTop,
              ChatMenuMeasures.side,
              ChatMenuMeasures.headBottom,
            ),
            decoration: BoxDecoration(
              border: Border(bottom: BorderSide(color: palette.border)),
            ),
            child: Semantics(
              header: true,
              child: Text(
                chat.name,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: ChatMenuMeasures.head.style(palette.foreground),
              ),
            ),
          ),
          const SizedBox(height: ChatMenuMeasures.listTop),
          item(ChatAction.rename, LineIcon.pencil, words.renameChat),
          archived
              ? item(
                  ChatAction.unarchive,
                  LineIcon.archive,
                  words.unarchiveChat,
                )
              : item(ChatAction.archive, LineIcon.archive, words.archiveChat),
          item(ChatAction.delete, LineIcon.trash, words.deleteChat),
          const SizedBox(height: ChatMenuMeasures.listBottom),
        ],
      ),
    ),
  );
});
