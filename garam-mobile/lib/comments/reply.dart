/// A reply being written to a conversation, apart from the screen that
/// draws its box.
library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../api/new_id.dart';
import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/bot_look.dart';
import '../l10n/app_localizations.dart';
import 'comments_port.dart';
import 'mentions.dart';

/// The longest words a reply takes.
const replyLimit = 2000;

class ReplyDraft extends ChangeNotifier {
  final words = TextEditingController();
  var sending = false;

  /// What is said under the box where a reply did not go.
  String? problem;

  /// What is said under the box about whom a reply did not tell.
  String? note;

  /// Who was picked for the `@name`s in [words].
  var _picked = <Picked>[];

  /// The ID of the words last sent, kept while they are unchanged so
  /// that a task takes them once.
  String? _id, _sent;
  var _gone = false;

  /// What [words] say as a comment is written.
  String get body => mention(words.text.trim(), _picked);

  /// Starts over with the words of a comment there is.
  void start(String body) {
    final (text, picked) = unmention(body);
    _picked = picked;
    words.text = text;
    problem = null;
    note = null;
  }

  /// What is typed of a name at the cursor, after an `@`; null where
  /// none is being typed.
  String? get calling {
    final at = _at;
    return at == null
        ? null
        : words.text.substring(at + 1, words.selection.baseOffset);
  }

  int? get _at {
    final selection = words.selection;
    if (!selection.isValid || !selection.isCollapsed) return null;
    final match = RegExp(r'(?:^|\s)@[^\s@]*$')
        .firstMatch(words.text.substring(0, selection.baseOffset));
    return match == null ? null : words.text.indexOf('@', match.start);
  }

  /// Puts [person] where their name was being typed.
  void call(Mentionable person) {
    final at = _at;
    if (at == null) return;
    final before = '${words.text.substring(0, at)}@${person.name} ';
    final after = words.text.substring(words.selection.baseOffset);
    _picked.add((ref: person.ref, name: person.name));
    words.value = TextEditingValue(
      text: '$before$after',
      selection: TextSelection.collapsed(offset: before.length),
    );
  }

  /// Sends what is written, then reads again with [then], so that what
  /// was or was not written shows.
  Future<void> send(
    CommentsPort port,
    CommentPlace place,
    CommentTalk? talk,
    Words said, {
    required Future<void> Function() then,
  }) async {
    final body = this.body;
    if (talk == null || body.isEmpty) return;
    if (body != _sent) _id = null;
    await _write(
      body,
      () async {
        final unreached = await port.reply(
          place,
          talk,
          body,
          id: _id ??= newId(),
        );
        _id = null;
        if (_gone) return;
        words.clear();
        _picked = [];
        if (unreached.isNotEmpty) {
          note = said.commentUnreached(unreached.join(', '));
        }
      },
      unsure: said.replyUnsure,
      refused: said.replyFailed,
      then: then,
    );
    _sent = body;
  }

  /// Writes the words over [comment], answering whether it was kept.
  Future<bool> change(
    CommentsPort port,
    CommentPlace place,
    String comment,
    Words said, {
    required Future<void> Function() then,
  }) async {
    final body = this.body;
    if (body.isEmpty) return false;
    return _write(
      body,
      () => port.change(place, comment, body),
      unsure: said.commentChangeUnsure,
      refused: said.commentChangeFailed,
      then: then,
    );
  }

  Future<bool> _write(
    String body,
    Future<void> Function() write, {
    required String unsure,
    required String refused,
    required Future<void> Function() then,
  }) async {
    if (sending) return false;
    sending = true;
    problem = null;
    note = null;
    notifyListeners();
    String? failed;
    try {
      await write();
    } on ReplyUnsure {
      failed = unsure;
    } on ReplyRefused {
      failed = refused;
    }
    if (_gone) return failed == null;
    problem = failed;
    notifyListeners();
    await then();
    if (_gone) return failed == null;
    sending = false;
    notifyListeners();
    return failed == null;
  }

  @override
  void dispose() {
    _gone = true;
    words.dispose();
    super.dispose();
  }
}

/// Whom of [people] what is being typed can call, above the box it is
/// typed in.
class MentionList extends StatelessWidget {
  const MentionList(this.draft, this.people, {super.key});

  final ReplyDraft draft;
  final List<Mentionable> people;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: draft.words,
    builder: (context, _) {
      final typed = draft.calling?.toLowerCase();
      final found = typed == null
          ? const <Mentionable>[]
          : [
              for (final one in people)
                if (one.name.toLowerCase().contains(typed)) one,
            ];
      if (found.isEmpty) return const SizedBox.shrink();
      final palette = paletteOf(context);
      final row = MediaQuery.textScalerOf(context)
          .clamp(minScaleFactor: 1)
          .scale(MentionMeasures.row);
      return Container(
        margin: const EdgeInsets.only(bottom: MentionMeasures.listBottom),
        padding: const EdgeInsets.only(
          top: MentionMeasures.top,
          bottom: MentionMeasures.bottom,
        ),
        decoration: BoxDecoration(
          border: Border(top: BorderSide(color: palette.border)),
        ),
        constraints: BoxConstraints(
          maxHeight:
              row * MentionMeasures.shown +
              MentionMeasures.top +
              MentionMeasures.bottom +
              1,
        ),
        child: ListView.builder(
          shrinkWrap: true,
          padding: EdgeInsets.zero,
          itemCount: found.length,
          itemBuilder: (context, index) {
            final one = found[index];
            return MergeSemantics(
              child: Semantics(
                button: true,
                child: Material(
                  color: index == 0 ? palette.accent : Colors.transparent,
                  child: InkWell(
                    canRequestFocus: false,
                    onTap: () => draft.call(one),
                    child: Container(
                      constraints: const BoxConstraints(
                        minHeight: MentionMeasures.row,
                      ),
                      padding: const EdgeInsets.symmetric(
                        horizontal: MentionMeasures.side,
                      ),
                      child: Row(
                        spacing: MentionMeasures.gap,
                        children: [
                          if (one.bot)
                            BotAvatar(
                              look: one.look ?? const BotLook(BotColor.indigo),
                              state: null,
                              size: MentionMeasures.face,
                              headOnly: true,
                            )
                          else
                            InitialAvatar(one.name, size: MentionMeasures.face),
                          Expanded(
                            child: Text(
                              one.name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: MentionMeasures.name.style(
                                palette.foreground,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            );
          },
        ),
      );
    },
  );
}

/// The box a comment is changed in, kept above the keyboard.
class ChangeDock extends StatelessWidget {
  const ChangeDock(
    this.draft, {
    super.key,
    required this.people,
    required this.onSend,
    required this.onStop,
  });

  final ReplyDraft draft;
  final List<Mentionable> people;
  final Future<void> Function() onSend;
  final VoidCallback onStop;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Material(
      color: palette.background,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          MentionList(draft, people),
          Divider(height: 1, thickness: 1, color: palette.border),
          Padding(
            padding: EdgeInsets.fromLTRB(
              0,
              MentionMeasures.dockTop,
              0,
              MentionMeasures.dockBottom + MediaQuery.paddingOf(context).bottom,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ConstrainedBox(
                  constraints: const BoxConstraints(
                    minHeight: MentionMeasures.head,
                  ),
                  child: Padding(
                    padding: const EdgeInsets.only(
                      left: MentionMeasures.side,
                      right: MentionMeasures.headEnd,
                    ),
                    child: Row(
                      children: [
                        Expanded(
                          child: Semantics(
                            header: true,
                            child: Text(
                              words.commentEditing,
                              style: MentionMeasures.headWords.style(
                                palette.foreground,
                              ),
                            ),
                          ),
                        ),
                        IconButton(
                          tooltip: words.commentEditStop,
                          onPressed: onStop,
                          padding: EdgeInsets.zero,
                          style: const ButtonStyle(
                            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          ),
                          constraints: const BoxConstraints.tightFor(
                            width: MentionMeasures.head,
                            height: MentionMeasures.head,
                          ),
                          icon: Line(
                            LineIcon.close,
                            size: MentionMeasures.stop,
                            color: palette.mutedForeground,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                Container(
                  margin: const EdgeInsets.symmetric(
                    horizontal: MentionMeasures.boxMargin,
                  ),
                  padding: const EdgeInsets.all(MentionMeasures.boxPadding),
                  decoration: BoxDecoration(
                    border: Border.all(color: palette.input),
                    borderRadius: BorderRadius.circular(
                      MentionMeasures.boxRadius,
                    ),
                  ),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: [
                      Expanded(
                        child: TextField(
                          controller: draft.words,
                          autofocus: true,
                          enabled: !draft.sending,
                          minLines: 1,
                          maxLines: 6,
                          inputFormatters: [
                            LengthLimitingTextInputFormatter(replyLimit),
                          ],
                          style: MentionMeasures.words.style(
                            palette.foreground,
                          ),
                          decoration: const InputDecoration(
                            border: InputBorder.none,
                            isCollapsed: true,
                            contentPadding: EdgeInsets.fromLTRB(
                              MentionMeasures.wordsStart,
                              MentionMeasures.wordsTop,
                              MentionMeasures.wordsEnd,
                              MentionMeasures.wordsTop,
                            ),
                          ),
                        ),
                      ),
                      ListenableBuilder(
                        listenable: draft.words,
                        builder: (context, _) {
                          final ready =
                              !draft.sending &&
                              draft.words.text.trim().isNotEmpty;
                          return IconButton.filled(
                            tooltip: words.openSend,
                            onPressed: ready ? () => unawaited(onSend()) : null,
                            style: IconButton.styleFrom(
                              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                              backgroundColor: palette.primary,
                              disabledBackgroundColor: palette.muted,
                              shape: RoundedRectangleBorder(
                                borderRadius: BorderRadius.circular(
                                  MentionMeasures.sendRadius,
                                ),
                              ),
                            ),
                            constraints: const BoxConstraints.tightFor(
                              width: MentionMeasures.send,
                              height: MentionMeasures.send,
                            ),
                            icon: Line(
                              LineIcon.arrowUp,
                              size: MentionMeasures.sendIcon,
                              color: ready
                                  ? palette.primaryForeground
                                  : palette.mutedForeground,
                            ),
                          );
                        },
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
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
    this.people = const [],
  });

  /// Whom typing `@` offers to call.
  final List<Mentionable> people;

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
    final box = ConstrainedBox(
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
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [MentionList(draft, people), box],
    );
  }
}
