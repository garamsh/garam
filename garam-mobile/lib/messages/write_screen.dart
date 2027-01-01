/// A new message: whom it is to and what it says.
library;

import 'dart:async';

import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'draft.dart';
import 'face.dart';
import 'messages_port.dart';
import 'recipient_sheet.dart';

class WriteScreen extends StatelessWidget {
  const WriteScreen({
    super.key,
    required this.messages,
    required this.draft,
    required this.onSent,
  });

  final MessagesPort messages;

  /// Held by the caller, so that what is written is there again after
  /// closing.
  final MessageDraft draft;

  /// Told whom a message that went was to, on the screen it was
  /// written on.
  final void Function(BuildContext context, Recipient to) onSent;

  Future<void> _choose(BuildContext context) async {
    final to = await chooseRecipient(context, messages);
    if (to != null) draft.to = to;
  }

  Future<void> _send(BuildContext context) async {
    final to = draft.to;
    if (to == null) return;
    final kept = await draft.send(messages, to.org, to.id, Words.of(context));
    // One closed while it was on its way opens nothing.
    if (kept == null || !context.mounted) return;
    if (ModalRoute.of(context)?.isCurrent ?? false) onSent(context, to);
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([draft, draft.words]),
    builder: (context, _) {
      final words = Words.of(context);
      final palette = paletteOf(context);
      return Scaffold(
        body: SafeArea(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _bar(context),
              Expanded(
                child: TextField(
                  controller: draft.words,
                  readOnly: draft.sending,
                  autofocus: true,
                  expands: true,
                  maxLines: null,
                  textAlignVertical: TextAlignVertical.top,
                  keyboardType: TextInputType.multiline,
                  style: MessageMeasures.text.style(palette.foreground),
                  decoration: InputDecoration(
                    hintText: words.messageHint,
                    hintStyle: MessageMeasures.text.style(
                      palette.mutedForeground,
                    ),
                    border: InputBorder.none,
                    isCollapsed: true,
                    contentPadding: const EdgeInsets.fromLTRB(
                      NewTaskMeasures.side,
                      MessageMeasures.textTop,
                      NewTaskMeasures.side,
                      MessageMeasures.textBottom,
                    ),
                  ),
                ),
              ),
              if (draft.problem case final problem?)
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    NewTaskMeasures.side,
                    0,
                    NewTaskMeasures.side,
                    MessageMeasures.textBottom,
                  ),
                  child: Semantics(
                    liveRegion: true,
                    child: Text(
                      problem,
                      style: NewTaskMeasures.unset.style(palette.danger),
                    ),
                  ),
                ),
              Align(
                alignment: Alignment.centerLeft,
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(
                    NewTaskMeasures.side,
                    0,
                    NewTaskMeasures.side,
                    MessageMeasures.chipBottom,
                  ),
                  child: _to(context),
                ),
              ),
            ],
          ),
        ),
      );
    },
  );

  Widget _bar(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final ready = draft.to != null && draft.ready;
    return Container(
      constraints: const BoxConstraints(minHeight: NewTaskMeasures.bar),
      padding: const EdgeInsets.only(
        left: NewTaskMeasures.closeStart,
        right: NewTaskMeasures.side,
      ),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          IconButton(
            onPressed: () => Navigator.of(context).pop(),
            tooltip: words.close,
            constraints: const BoxConstraints.tightFor(
              width: NewTaskMeasures.closeSize,
              height: NewTaskMeasures.closeSize,
            ),
            icon: Line(
              LineIcon.close,
              size: NewTaskMeasures.closeIcon,
              stroke: NewTaskMeasures.closeStroke,
              color: palette.mutedForeground,
            ),
          ),
          FilledButton(
            onPressed: ready ? () => unawaited(_send(context)) : null,
            style: FilledButton.styleFrom(
              backgroundColor: palette.primary,
              foregroundColor: palette.primaryForeground,
              disabledBackgroundColor: palette.muted,
              disabledForegroundColor: palette.mutedForeground,
              minimumSize: const Size(0, NewTaskMeasures.make),
              tapTargetSize: MaterialTapTargetSize.padded,
              padding: const EdgeInsets.symmetric(
                horizontal: NewTaskMeasures.makeSide,
              ),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(NewTaskMeasures.chipRadius),
              ),
              textStyle: NewTaskMeasures.makeLabel.style(
                palette.primaryForeground,
              ),
            ),
            child: Text(words.messageSend),
          ),
        ],
      ),
    );
  }

  Widget _to(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final to = draft.to;
    final muted = palette.mutedForeground;
    final radius = BorderRadius.circular(NewTaskMeasures.chipRadius);
    return MergeSemantics(
      child: Semantics(
        button: true,
        hint: words.messageRecipient,
        child: InkWell(
          borderRadius: radius,
          onTap: draft.sending ? null : () => unawaited(_choose(context)),
          child: Container(
            constraints: const BoxConstraints(minHeight: NewTaskMeasures.chip),
            padding: const EdgeInsets.symmetric(
              horizontal: NewTaskMeasures.chipSide,
            ),
            decoration: BoxDecoration(
              border: Border.all(color: palette.border),
              borderRadius: radius,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              spacing: MessageMeasures.chipInner,
              children: [
                if (to == null)
                  Text(
                    words.messageRecipient,
                    style: NewTaskMeasures.unset.style(muted),
                  )
                else ...[
                  MessageFace(
                    bot: to.bot,
                    name: to.name,
                    look: to.look,
                    size: MessageMeasures.chipFace,
                  ),
                  Flexible(
                    child: Text(
                      to.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: NewTaskMeasures.chosen.style(palette.foreground),
                    ),
                  ),
                  Flexible(child: RecipientPlace(to)),
                ],
                Line(
                  LineIcon.chevronDown,
                  size: NewTaskMeasures.chipIcon,
                  color: muted,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
