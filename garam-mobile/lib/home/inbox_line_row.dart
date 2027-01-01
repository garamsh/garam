import 'package:flutter/material.dart';

import '../chat/chat_row.dart';
import '../design/bot_avatar.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart';
import '../inbox/inbox_port.dart';
import '../inbox/inbox_sections.dart';
import '../l10n/app_localizations.dart';
import '../tasks/tasks_port.dart';
import 'entry_row.dart';

/// A line of the Inbox. A row this build does not know draws its title
/// alone and opens nothing.
class InboxLineRow extends StatelessWidget {
  const InboxLineRow(
    this.line, {
    super.key,
    required this.now,
    required this.onOpen,
  });

  final InboxLine line;
  final DateTime Function() now;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final head = line.head;
    final title = head.title.isNotEmpty
        ? head.title
        : head.link.contains('/iam/document/')
        ? words.newsPage
        : words.newsHidden;
    if (head.what == InboxWhat.unknown) {
      return HomeRow(
        face: null,
        title: title,
        from: '',
        space: null,
        time: '',
        onOpen: null,
      );
    }
    final from = head.from;
    final others = {for (final row in line.rows) ?row.from?.id}
      ..remove(from?.id);
    return HomeRow(
      face: switch (from) {
        null => null,
        InboxSender(bot: true, :final look) => BotAvatar(
          look: look ?? const BotLook(BotColor.indigo),
          state: null,
          size: HomeMeasures.rowFace,
        ),
        _ => InitialAvatar(from.name, size: HomeMeasures.rowFace),
      },
      title: title,
      from: from == null
          ? ''
          : others.isEmpty
          ? from.name
          : words.andOthers(from.name, others.length),
      space: switch (head.orgName) {
        final name? => Organization(name),
        null when from?.bot ?? false => const Personal(),
        null => null,
      },
      time: chatTime(line.at, now(), words),
      kind: _kind(words),
      onOpen: onOpen,
    );
  }

  /// What came, or where a begun task of the person's only moved, where
  /// it stands (ADR-0496).
  String _kind(Words words) {
    final head = line.head;
    final later = line.rows
        .map((row) => row.later)
        .nonNulls
        .where((at) => at.isAfter(now()))
        .firstOrNull;
    if (later != null) return words.whyLater(chatTime(later, now(), words));
    const moves = {InboxWhat.assign, InboxWhat.sentBack, InboxWhat.reopen};
    if (!head.asks && moves.contains(head.what)) {
      switch (line.task?.stage) {
        case TaskStage.doing:
          return words.stageDoing;
        case TaskStage.waiting:
          return words.stageWaiting;
        default:
      }
    }
    final why = switch (head.what) {
      InboxWhat.assign => words.newTask,
      InboxWhat.take => words.whyTake,
      InboxWhat.progress => words.whyProgress,
      InboxWhat.wait => words.stageWaiting,
      InboxWhat.ask || InboxWhat.question => words.whyAsk,
      InboxWhat.answer => words.whyAnswer,
      InboxWhat.withdraw => words.whyWithdraw,
      InboxWhat.sentBack => words.whyReturn,
      InboxWhat.finish => words.whyFinish,
      InboxWhat.reopen => words.whyReopen,
      InboxWhat.unassign => words.whyUnassign,
      InboxWhat.comment => words.whyComment,
      InboxWhat.mention => words.whyMention,
      InboxWhat.reply => words.whyReply,
      InboxWhat.shared => words.whyShared,
      InboxWhat.gone => words.whyGone,
      InboxWhat.mail => words.whyMail,
      InboxWhat.permission => words.whyPermission,
      InboxWhat.send => words.whySend,
      InboxWhat.connector => words.whyConnector,
      InboxWhat.company => words.whyCompany,
      InboxWhat.notice || InboxWhat.unknown => words.whyNotice,
    };
    return line.rows.length > 1 ? '$why ${line.rows.length}' : why;
  }
}
