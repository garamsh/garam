import 'dart:async';

import 'package:flutter/material.dart';

import '../auth/lock_gate.dart';
import '../chat/space_mark.dart';
import '../cowork/cowork_notice.dart';
import '../cowork/cowork_port.dart';
import '../cowork/cowork_words.dart';
import '../cowork/link_sheet.dart';
import '../cowork/page_body.dart';
import '../cowork/page_screen.dart';
import '../design/back_arrow.dart';
import '../design/head_button.dart';
import '../design/bot_avatar.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/theme.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart' show Organization;
import '../inbox/inbox_port.dart' show InboxSender;
import '../inbox/sender_name.dart';
import '../l10n/app_localizations.dart';
import 'comment_row.dart';
import 'comments_port.dart';
import 'reply.dart';

/// A comment of the Inbox, opened: who wrote, where, the conversation and
/// a box to reply in.
class CommentScreen extends StatefulWidget {
  const CommentScreen({
    super.key,
    required this.port,
    required this.cowork,
    required this.place,
    required this.title,
    required this.now,
    this.from,
    this.others = 0,
    this.onOpenPlace,
    this.openLink = openInBrowser,
  });

  final CommentsPort port;
  final CoworkPort cowork;
  final CommentPlace place;

  /// The row's title, shown for what answers none of its own.
  final String title;

  /// Who wrote the row's newest, and how many others wrote rows of it.
  final InboxSender? from;
  final int others;
  final DateTime Function() now;

  /// Opens the document or the task the comment is on. Absent where
  /// there is no screen to go to.
  final void Function(BuildContext)? onOpenPlace;
  final LinkOpener openLink;

  @override
  State<CommentScreen> createState() => _CommentScreenState();
}

class _CommentScreenState extends State<CommentScreen> {
  late final _reply = ReplyDraft()..addListener(() => setState(() {}));

  /// Whom a reply can call, read once one is first called.
  List<Mentionable> _people = const [];
  var _peopleAsked = false;
  CommentTalk? _talk;
  CoworkWhy? _why;
  var _shut = false;
  var _asked = 0;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final shut = LockShut.of(context);
    if (shut == _shut && _asked > 0) return;
    _shut = shut;
    if (shut) {
      _asked++;
      _talk = null;
      _why = null;
    } else {
      unawaited(_read());
    }
  }

  @override
  void dispose() {
    _reply.dispose();
    super.dispose();
  }

  @override
  void initState() {
    super.initState();
    _reply.words.addListener(_readPeople);
  }

  Future<void> _readPeople() async {
    if (_peopleAsked || _reply.calling == null) return;
    _peopleAsked = true;
    final people = await widget.port.mentionable(widget.place);
    if (!mounted) return;
    // None read is tried again at the next name.
    _peopleAsked = people.isNotEmpty;
    setState(() => _people = people);
  }

  Future<void> _read() async {
    final asked = ++_asked;
    try {
      final talk = await widget.port.read(widget.place);
      if (!mounted || asked != _asked) return;
      setState(() {
        _talk = talk;
        _why = null;
      });
    } on CoworkRefused catch (refused) {
      if (!mounted || asked != _asked) return;
      setState(() {
        if (!canRetry(refused.why)) _talk = null;
        _why = refused.why;
      });
    }
  }

  Future<void> _send() => _reply.send(
    widget.port,
    widget.place,
    _talk,
    Words.of(context),
    then: _read,
  );

  Future<void> _follow(String address) async {
    switch (readLink(address)) {
      case PageTarget(:final id):
        await Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => PageScreen(
              port: widget.cowork,
              org: CoworkOrg(
                slug: widget.place.org,
                name: widget.place.orgName,
              ),
              id: id,
              now: widget.now,
              openLink: widget.openLink,
            ),
          ),
        );
      case WebTarget(:final url):
        await askToOpen(context, url, widget.openLink);
      case null:
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final talk = _talk;
    final why = _why;
    final gone = why == CoworkWhy.gone;
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SenderHeading(
              from: widget.from,
              others: widget.others,
              orgName: widget.place.orgName,
              openLabel: widget.place.task
                  ? words.openTaskButton
                  : words.openDocument,
              onOpen: switch (widget.onOpenPlace) {
                final open? when !gone && !_shut => () => open(context),
                _ => null,
              },
            ),
            if (talk != null && why != null) CoworkStale(staleSays(why, words)),
            Expanded(
              child: talk != null
                  ? RefreshIndicator.adaptive(
                      onRefresh: _read,
                      child: SelectionArea(child: _list(talk, words)),
                    )
                  : why == null
                  ? const Center(child: CircularProgressIndicator.adaptive())
                  : gone && widget.place.task
                  ? Center(child: Notice(words.commentTaskGone))
                  : CoworkNotice(why, onRetry: _read),
            ),
          ],
        ),
      ),
    );
  }

  Widget _list(CommentTalk talk, Words words) {
    final palette = paletteOf(context);
    final title = talk.title.isEmpty ? widget.title : talk.title;
    final note = CommentMeasures.note.style(palette.mutedForeground);
    final rows = <Widget>[
      Semantics(
        header: true,
        child: Text(
          title,
          style: CommentMeasures.title.style(palette.foreground),
        ),
      ),
      for (final said in talk.said)
        CommentRow(said, now: widget.now, onLink: _follow),
      if (talk.none case final none?)
        Padding(
          padding: const EdgeInsets.only(top: CommentMeasures.gap),
          child: Text(switch (none) {
            NoComment.gone => words.commentGone,
            NoComment.older =>
              widget.place.task ? words.commentOlderTask : words.commentOlder,
          }, style: note),
        ),
      if (talk.resolved)
        Padding(
          padding: const EdgeInsets.only(top: CommentMeasures.boxTop),
          child: Text(words.commentResolved, style: note),
        ),
      if (talk.mayReply)
        Padding(
          padding: const EdgeInsets.only(top: CommentMeasures.boxTop),
          child: ReplyBox(
            _reply,
            hint: words.replyComment,
            onSend: _send,
            // A task's own screen calls those in it.
            people: widget.place.task ? const [] : _people,
          ),
        ),
      if (_reply.problem case final problem?)
        Padding(
          padding: const EdgeInsets.only(top: CommentMeasures.problemTop),
          child: Semantics(
            liveRegion: true,
            child: Text(
              problem,
              style: CommentMeasures.note.style(palette.danger),
            ),
          ),
        ),
      if (_reply.note case final told?)
        Padding(
          padding: const EdgeInsets.only(top: CommentMeasures.problemTop),
          child: Semantics(liveRegion: true, child: Text(told, style: note)),
        ),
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
}

/// Who sent what a screen opens, and where from.
class SenderHeading extends StatelessWidget {
  const SenderHeading({
    super.key,
    required this.from,
    required this.others,
    required this.orgName,
    this.openLabel = '',
    this.onOpen,
    this.time,
  });

  final InboxSender? from;
  final int others;
  final String orgName, openLabel;
  final VoidCallback? onOpen;

  /// When it came, beside the name.
  final String? time;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final scaler = MediaQuery.textScalerOf(context)
        .clamp(maxScaleFactor: ChatHeaderMeasures.maxTextScale);
    final from = this.from;
    return Container(
      constraints: const BoxConstraints(
        minHeight: ChatHeaderMeasures.minHeight,
      ),
      padding: const EdgeInsets.only(
        left: ChatHeaderMeasures.start,
        right: ChatHeaderMeasures.end,
      ),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: palette.border)),
      ),
      child: Row(
        children: [
          const BackArrow(),
          if (from != null) ...[
            if (from.bot)
              BotAvatar(
                look: from.look ?? const BotLook(BotColor.indigo),
                state: null,
                size: ChatHeaderMeasures.face,
              )
            else
              InitialAvatar(from.called(words), size: ChatHeaderMeasures.face),
            const SizedBox(width: ChatHeaderMeasures.faceGap),
          ],
          Expanded(
            child: MergeSemantics(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (from != null)
                    Text.rich(
                      TextSpan(
                        text: others == 0
                            ? from.called(words)
                            : words.andOthers(from.called(words), others),
                        children: [
                          if (time case final time?)
                            TextSpan(
                              text: '  $time',
                              style: ChatHeaderMeasures.second.style(
                                palette.mutedForeground,
                              ),
                            ),
                        ],
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      textScaler: scaler,
                      style: ChatHeaderMeasures.name.style(palette.foreground),
                    ),
                  Row(
                    spacing: ChatRowMeasures.markGap,
                    children: [
                      SpaceMark(Organization(orgName)),
                      Expanded(
                        child: Text(
                          orgName,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          textScaler: scaler,
                          style: ChatHeaderMeasures.second.style(
                            palette.mutedForeground,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          if (onOpen case final open?) ...[
            const SizedBox(width: CommentMeasures.openGap),
            HeadButton(openLabel, onPressed: open, scaler: scaler),
            const SizedBox(width: CommentMeasures.openEnd),
          ],
        ],
      ),
    );
  }
}
