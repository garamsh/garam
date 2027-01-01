/// A seat that waits, read and answered.
library;

import 'package:flutter/material.dart';

import '../chat/chat_row.dart';
import '../comments/comment_screen.dart';
import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/theme.dart';
import '../inbox/inbox_port.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_sheets.dart';
import 'seat_rows.dart';
import 'seats_port.dart';

class SeatScreen extends StatefulWidget {
  const SeatScreen({
    super.key,
    required this.port,
    required this.wait,
    required this.now,
  });

  final SeatsPort port;
  final SeatWait wait;
  final DateTime Function() now;

  @override
  State<SeatScreen> createState() => _SeatScreenState();
}

class _SeatScreenState extends State<SeatScreen> {
  SeatTerms? _terms;
  var _read = false;
  var _unread = false;

  /// What an approval may give, once read; null of an older app's.
  List<SeatRight>? _rights;
  var _rightsRead = false;
  var _rightsUnread = false;

  /// The rights taken off, kept over a reread.
  final _off = <String>{};
  var _sending = false;

  /// Why the last answer was not taken.
  String? _problem;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _read = false;
      _unread = false;
      _rightsRead = false;
      _rightsUnread = false;
    });
    final SeatTerms? terms;
    try {
      terms = await widget.port.read(widget.wait);
    } on SeatsUnread {
      if (mounted) setState(() => _unread = true);
      return;
    }
    if (!mounted) return;
    setState(() {
      _terms = terms;
      _read = true;
    });
    if (terms == null || terms.wait.stand != SeatStand.application) return;
    try {
      final rights = await widget.port.rights(terms);
      if (!mounted) return;
      setState(() {
        _rights = rights;
        _rightsRead = true;
      });
    } on SeatsUnread {
      if (mounted) setState(() => _rightsUnread = true);
    }
  }

  /// An answer that was not taken reads the seat again and is never
  /// sent again by itself.
  Future<void> _send(Future<void> Function() answer) async {
    final words = Words.of(context);
    setState(() {
      _sending = true;
      _problem = null;
    });
    try {
      await answer();
      if (mounted) Navigator.of(context).pop();
    } on SeatRefused catch (refused) {
      if (!mounted) return;
      setState(
        () => _problem = refused.changed ? words.seatChanged : words.seatFailed,
      );
      await _load();
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final wait = _terms?.wait ?? widget.wait;
    final from = wait.stand == SeatStand.application
        ? wait.member
        : wait.orgName;
    final terms = _terms;
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SenderHeading(
              from: from.isEmpty ? null : InboxSender(from, from),
              others: 0,
              orgName: wait.orgName,
              time: chatTime(wait.at, widget.now(), words),
            ),
            Expanded(
              child: _unread
                  ? _Retry(words.seatUnread, onRetry: _load)
                  : !_read
                  ? const Center(child: CircularProgressIndicator.adaptive())
                  : terms == null
                  ? Notice(words.seatGone)
                  : _body(terms, words),
            ),
          ],
        ),
      ),
    );
  }

  Widget _body(SeatTerms terms, Words words) {
    final palette = paletteOf(context);
    final note = CommentMeasures.note.style(palette.mutedForeground);
    final body = CommentMeasures.note.style(palette.foreground);
    final wait = terms.wait;
    final application = wait.stand == SeatStand.application;

    Widget part(String label, String text) => Padding(
      padding: const EdgeInsets.only(top: CommentMeasures.gap),
      child: MergeSemantics(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label, style: note),
            Text(text, style: body),
          ],
        ),
      ),
    );

    final rights = _rights;
    final rows = <Widget>[
      Semantics(
        header: true,
        child: Text(
          seatSubject(wait, words),
          style: CommentMeasures.title.style(palette.foreground),
        ),
      ),
      if (terms.job.isNotEmpty) part(words.seatJob, terms.job),
      if (terms.instructions case final instructions?)
        part(words.seatInstructions, instructions),
      if (terms.accepted case final accepted?)
        part(words.seatAccepted, accepted),
      if (application && _rightsRead)
        if (rights == null)
          Padding(
            padding: const EdgeInsets.only(top: CommentMeasures.gap),
            child: Text(words.seatOlder, style: note),
          )
        else ...[
          Padding(
            padding: const EdgeInsets.only(top: CommentMeasures.gap),
            child: Semantics(
              header: true,
              child: Text(words.seatRights, style: note),
            ),
          ),
          if (rights.isEmpty) Text(words.seatNoRights, style: note),
          for (final right in rights) _right(right, words),
        ],
      if (application && _rightsUnread) ...[
        Padding(
          padding: const EdgeInsets.only(top: CommentMeasures.gap),
          child: Text(words.seatRightsUnread, style: note),
        ),
        ChoiceButtons([(label: words.retry, primary: false, onPressed: _load)]),
      ],
      if (_problem case final problem?)
        Padding(
          padding: const EdgeInsets.only(top: CommentMeasures.gap),
          child: Semantics(
            liveRegion: true,
            child: Text(
              problem,
              style: CommentMeasures.note.style(palette.danger),
            ),
          ),
        ),
      const SizedBox(height: CommentMeasures.gap),
      if (application)
        ChoiceButtons(tall: true, [
          (
            label: words.seatApprove,
            primary: true,
            onPressed: _sending || !_rightsRead
                ? null
                : () => _send(
                    () => widget.port.approve(
                      terms,
                      rights == null
                          ? null
                          : [
                              for (final right in rights)
                                if (right.givable && !_off.contains(right.id))
                                  right.id,
                            ],
                    ),
                  ),
          ),
        ])
      else
        Padding(
          padding: const EdgeInsets.only(bottom: ButtonMeasures.gap),
          child: Text(words.seatOnDesktop, style: note),
        ),
      if (application) const SizedBox(height: ButtonMeasures.gap),
      ChoiceButtons(tall: true, [
        (
          label: words.seatDecline,
          primary: false,
          onPressed: _sending
              ? null
              : () => _send(() => widget.port.decline(terms)),
        ),
      ]),
    ];
    return ListView.builder(
      padding: EdgeInsets.fromLTRB(
        CommentMeasures.side,
        CommentMeasures.top,
        CommentMeasures.side,
        CommentMeasures.bottom + MediaQuery.paddingOf(context).bottom,
      ),
      itemCount: rows.length,
      itemBuilder: (_, index) => rows[index],
    );
  }

  Widget _right(SeatRight right, Words words) {
    final name = right.name ?? words.seatRightUnseen;
    // A page's role is a word of the server's; a role's is its name.
    final role = right.kind != SeatRightKind.page
        ? right.role
        : switch (right.role) {
            'view' => words.seatPageView,
            'comment' => words.seatPageComment,
            'edit' => words.seatPageEdit,
            'manage' => words.seatPageManage,
            final other => other,
          };
    return SheetOption(
      key: ValueKey(right.id),
      side: 0,
      whole: true,
      name: role == null ? name : '$name ($role)',
      aside: switch (right.kind) {
        SeatRightKind.team => words.seatKindTeam,
        SeatRightKind.project => words.seatKindProject,
        SeatRightKind.role => words.seatKindRole,
        SeatRightKind.page => words.seatKindPage,
        SeatRightKind.appConnection => words.seatKindConnector,
        SeatRightKind.policy => words.seatByHand,
        null => null,
      },
      chosen: right.givable && !_off.contains(right.id),
      onTap: !right.givable || _sending
          ? null
          : () => setState(() {
              if (!_off.remove(right.id)) _off.add(right.id);
            }),
    );
  }
}

class _Retry extends StatelessWidget {
  const _Retry(this.text, {required this.onRetry});

  final String text;
  final Future<void> Function() onRetry;

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: NoticeMeasures.padding),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Notice(text),
          ChoiceButtons([
            (
              label: Words.of(context).retry,
              primary: false,
              onPressed: onRetry,
            ),
          ]),
        ],
      ),
    ),
  );
}
