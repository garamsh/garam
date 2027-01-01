/// A reply being written to a conversation, apart from the screen that
/// draws its box.
library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../api/new_id.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'comments_port.dart';

/// The longest words a reply takes.
const replyLimit = 2000;

class ReplyDraft extends ChangeNotifier {
  final words = TextEditingController();
  var sending = false;

  /// What is said under the box where a reply did not go.
  String? problem;

  /// The ID of the words last sent, kept while they are unchanged so
  /// that a task takes them once.
  String? _id, _sent;
  var _gone = false;

  /// Sends what is written, then reads again with [then], so that what
  /// was or was not written shows.
  Future<void> send(
    CommentsPort port,
    CommentPlace place,
    CommentTalk? talk,
    Words said, {
    required Future<void> Function() then,
  }) async {
    final body = words.text.trim();
    if (sending || talk == null || body.isEmpty) return;
    if (body != _sent) _id = null;
    sending = true;
    problem = null;
    notifyListeners();
    String? failed;
    try {
      await port.reply(place, talk, body, id: _id ??= newId());
      _id = null;
      if (!_gone) words.clear();
    } on ReplyUnsure {
      failed = said.replyUnsure;
    } on ReplyRefused {
      failed = said.replyFailed;
    }
    _sent = body;
    if (_gone) return;
    problem = failed;
    notifyListeners();
    await then();
    if (_gone) return;
    sending = false;
    notifyListeners();
  }

  @override
  void dispose() {
    _gone = true;
    words.dispose();
    super.dispose();
  }
}

/// The box a reply is written in. With a [sendLabel] a button to send
/// shows once something is written.
class ReplyBox extends StatelessWidget {
  const ReplyBox(
    this.draft, {
    super.key,
    required this.hint,
    required this.onSend,
    this.sendLabel,
  });

  final ReplyDraft draft;
  final String hint;
  final Future<void> Function() onSend;
  final String? sendLabel;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final border = OutlineInputBorder(
      borderRadius: BorderRadius.circular(CommentMeasures.boxRadius),
      borderSide: BorderSide(color: palette.input),
    );
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: CommentMeasures.boxMin),
      child: ListenableBuilder(
        listenable: draft.words,
        builder: (context, _) => TextField(
          controller: draft.words,
          enabled: !draft.sending,
          minLines: 1,
          maxLines: 6,
          textInputAction: TextInputAction.send,
          inputFormatters: [LengthLimitingTextInputFormatter(replyLimit)],
          // Not onSubmitted alone, which would close the keyboard on an
          // empty box.
          onEditingComplete: () => unawaited(onSend()),
          style: CommentMeasures.box.style(palette.foreground),
          decoration: InputDecoration(
            hintText: hint,
            hintStyle: CommentMeasures.box.style(palette.mutedForeground),
            isDense: true,
            contentPadding: const EdgeInsets.symmetric(
              horizontal: CommentMeasures.boxSide,
              vertical: CommentMeasures.boxPadding,
            ),
            suffixIcon: sendLabel == null || draft.words.text.trim().isEmpty
                ? null
                : IconButton(
                    tooltip: sendLabel,
                    onPressed: draft.sending ? null : () => unawaited(onSend()),
                    icon: Line(
                      LineIcon.arrowUp,
                      size: TaskScreenMeasures.sheetIcon,
                      color: palette.foreground,
                    ),
                  ),
            enabledBorder: border,
            disabledBorder: border,
            focusedBorder: border.copyWith(
              borderSide: BorderSide(color: palette.ring, width: 2),
            ),
          ),
        ),
      ),
    );
  }
}
