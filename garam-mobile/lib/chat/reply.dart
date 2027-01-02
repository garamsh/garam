import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'chat_row.dart';
import 'selectable_lines.dart';

/// Why a task failed in the reader's language, null for a reason this
/// app has no words for.
String? botFailure(String reason, Words words) => switch (reason) {
  'balanceEmpty' => words.botBalanceEmpty,
  'credentialRefused' => words.botCredentialRefused,
  'usageLimit' => words.botUsageLimit,
  _ => null,
};

/// A reply of the bot, and under a finished one its time and copy.
class ReplyView extends StatelessWidget {
  const ReplyView(
    this.reply, {
    super.key,
    required this.botName,
    required this.now,
  });

  final BotReply reply;
  final String botName;
  final DateTime Function() now;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final text = switch (reply.failure) {
      final reason? => botFailure(reason, words) ?? reply.text,
      null => reply.text,
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Semantics(
          container: true,
          label: botName,
          child: SelectableLines(child: _Text(text)),
        ),
        if (reply.from.isNotEmpty)
          Text(
            '${words.cardFrom}: ${reply.from.join(', ')}',
            style: ConversationMeasures.time.style(palette.mutedForeground),
          ),
        if (!reply.writing)
          // The row hangs into the gap under it.
          Align(
            alignment: Alignment.centerLeft,
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  chatTime(reply.at, now(), words),
                  style: ConversationMeasures.time.style(
                    palette.mutedForeground,
                  ),
                ),
                const SizedBox(width: ConversationMeasures.timeGap),
                Semantics(
                  container: true,
                  button: true,
                  label: words.copy,
                  child: InkResponse(
                    onTap: () {
                      HapticFeedback.selectionClick();
                      Clipboard.setData(ClipboardData(text: text));
                    },
                    child: SizedBox.square(
                      dimension: ConversationMeasures.actions,
                      child: Center(
                        child: Line(
                          LineIcon.copy,
                          size: ConversationMeasures.actionIcon,
                          color: palette.mutedForeground,
                        ),
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        SizedBox(
          height: reply.writing
              ? ConversationMeasures.gap
              : ConversationMeasures.gap - ConversationMeasures.actionsHang,
        ),
      ],
    );
  }
}

class _Text extends StatelessWidget {
  const _Text(this.markdown);

  final String markdown;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final body = ConversationMeasures.text.style(palette.foreground);
    TextStyle heading() => body.copyWith(
      fontWeight: FontWeight.w600,
      fontVariations: const [FontVariation('wght', 600)],
    );
    final box = BoxDecoration(
      color: palette.muted,
      borderRadius: BorderRadius.circular(12),
    );
    return MarkdownBody(
      data: markdown,
      // A reply must not make the phone fetch an address it names.
      imageBuilder: (uri, title, alt) => Text(
        alt == null || alt.isEmpty ? Words.of(context).picture : alt,
        style: ConversationMeasures.text.style(palette.mutedForeground),
      ),
      styleSheet: MarkdownStyleSheet.fromTheme(Theme.of(context)).copyWith(
        textScaler: MediaQuery.textScalerOf(context),
        p: body,
        listBullet: body,
        h1: heading(),
        h2: heading(),
        h3: heading(),
        strong: const TextStyle(
          fontWeight: FontWeight.w600,
          fontVariations: [FontVariation('wght', 600)],
        ),
        code: ConversationMeasures.code
            .style(palette.foreground)
            .copyWith(fontFamily: 'monospace', backgroundColor: palette.muted),
        codeblockDecoration: box,
        blockquoteDecoration: BoxDecoration(
          border: Border(left: BorderSide(color: palette.input, width: 2)),
        ),
      ),
    );
  }
}
