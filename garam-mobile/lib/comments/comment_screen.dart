import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../api/new_id.dart';
import '../auth/lock_gate.dart';
import '../chat/space_mark.dart';
import '../cowork/cowork_notice.dart';
import '../cowork/cowork_port.dart';
import '../cowork/cowork_words.dart';
import '../cowork/link_sheet.dart';
import '../cowork/page_blocks.dart';
import '../cowork/page_body.dart';
import '../cowork/page_screen.dart';
import '../design/back_arrow.dart';
import '../design/bot_avatar.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/theme.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart' show Organization;
import '../inbox/inbox_port.dart' show InboxSender;
import '../l10n/app_localizations.dart';
import '../tasks/task_list_screen.dart' show taskTime;
import 'comments_port.dart';

/// The longest words a reply takes.
const replyLimit = 2000;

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
    this.onOpenDocument,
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

  /// Absent where there is no screen to go to.
  final void Function(BuildContext)? onOpenDocument;
  final LinkOpener openLink;

  @override
  State<CommentScreen> createState() => _CommentScreenState();
}

class _CommentScreenState extends State<CommentScreen> {
  final _words = TextEditingController();
  CommentTalk? _talk;
  CoworkWhy? _why;
  var _shut = false;
  var _asked = 0;
  var _sending = false;

  /// What is said under the box where a reply did not go.
  String? _problem;

  /// The ID of the words last sent, kept while they are unchanged so
  /// that a task takes them once.
  String? _id, _sent;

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
    _words.dispose();
    super.dispose();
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

  Future<void> _send() async {
    final talk = _talk;
    final body = _words.text.trim();
    if (_sending || talk == null || body.isEmpty) return;
    if (body != _sent) _id = null;
    setState(() {
      _sending = true;
      _problem = null;
    });
    String? problem;
    try {
      await widget.port.reply(widget.place, talk, body, id: _id ??= newId());
      _id = null;
      if (mounted) _words.clear();
    } on ReplyUnsure {
      if (mounted) problem = Words.of(context).replyUnsure;
    } on ReplyRefused {
      if (mounted) problem = Words.of(context).replyFailed;
    }
    _sent = body;
    if (!mounted) return;
    setState(() => _problem = problem);
    // Read again, so that what was or was not written shows.
    await _read();
    if (mounted) setState(() => _sending = false);
  }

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
            _Heading(
              from: widget.from,
              others: widget.others,
              orgName: widget.place.orgName,
              onOpen: switch (widget.onOpenDocument) {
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
        _Comment(said, now: widget.now, onLink: _follow),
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
      if (talk.mayReply) _box(words),
      if (_problem case final problem?)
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

  Widget _box(Words words) {
    final palette = paletteOf(context);
    final border = OutlineInputBorder(
      borderRadius: BorderRadius.circular(CommentMeasures.boxRadius),
      borderSide: BorderSide(color: palette.input),
    );
    return Padding(
      padding: const EdgeInsets.only(top: CommentMeasures.boxTop),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: CommentMeasures.boxMin),
        child: TextField(
          controller: _words,
          enabled: !_sending,
          minLines: 1,
          maxLines: 6,
          textInputAction: TextInputAction.send,
          inputFormatters: [LengthLimitingTextInputFormatter(replyLimit)],
          // Not onSubmitted alone, which would close the keyboard on an
          // empty box.
          onEditingComplete: () => unawaited(_send()),
          style: CommentMeasures.box.style(palette.foreground),
          decoration: InputDecoration(
            hintText: words.replyComment,
            hintStyle: CommentMeasures.box.style(palette.mutedForeground),
            isDense: true,
            contentPadding: const EdgeInsets.symmetric(
              horizontal: CommentMeasures.boxSide,
              vertical: CommentMeasures.boxPadding,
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

class _Heading extends StatelessWidget {
  const _Heading({
    required this.from,
    required this.others,
    required this.orgName,
    required this.onOpen,
  });

  final InboxSender? from;
  final int others;
  final String orgName;
  final VoidCallback? onOpen;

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
              InitialAvatar(from.name, size: ChatHeaderMeasures.face),
            const SizedBox(width: ChatHeaderMeasures.faceGap),
          ],
          Expanded(
            child: MergeSemantics(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (from != null)
                    Text(
                      others == 0
                          ? from.name
                          : words.andOthers(from.name, others),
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
            _Open(words.openDocument, onPressed: open, scaler: scaler),
            const SizedBox(width: CommentMeasures.openEnd),
          ],
        ],
      ),
    );
  }
}

class _Open extends StatelessWidget {
  const _Open(this.label, {required this.onPressed, required this.scaler});

  final String label;
  final VoidCallback onPressed;
  final TextScaler scaler;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final radius = BorderRadius.circular(CommentMeasures.openRadius);
    return Semantics(
      container: true,
      button: true,
      label: label,
      excludeSemantics: true,
      onTap: onPressed,
      child: InkWell(
        onTap: onPressed,
        borderRadius: radius,
        child: Container(
          constraints: const BoxConstraints(
            minHeight: CommentMeasures.openHeight,
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: CommentMeasures.openSide,
          ),
          decoration: BoxDecoration(
            borderRadius: radius,
            border: Border.all(color: palette.border),
          ),
          child: Center(
            widthFactor: 1,
            heightFactor: 1,
            child: Text(
              label,
              textScaler: scaler,
              style: CommentMeasures.open.style(palette.foreground),
            ),
          ),
        ),
      ),
    );
  }
}

class _Comment extends StatelessWidget {
  const _Comment(this.said, {required this.now, required this.onLink});

  final Said said;
  final DateTime Function() now;
  final OnLink onLink;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    return Padding(
      padding: const EdgeInsets.only(top: CommentMeasures.gap),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (said.bot)
            BotAvatar(
              look: said.look ?? const BotLook(BotColor.indigo),
              state: null,
              size: CommentMeasures.face,
            )
          else
            InitialAvatar(said.name, size: CommentMeasures.face),
          const SizedBox(width: CommentMeasures.faceGap),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                // As tall as the face beside it, the name at its top.
                ConstrainedBox(
                  constraints: const BoxConstraints(
                    minHeight: CommentMeasures.face,
                  ),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      ConstrainedBox(
                        constraints: const BoxConstraints(
                          minHeight: CommentMeasures.nameLine,
                        ),
                        child: Row(
                          spacing: CommentMeasures.timeGap,
                          children: [
                            Expanded(
                              child: Text(
                                said.name,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: CommentMeasures.name.style(
                                  palette.foreground,
                                ),
                              ),
                            ),
                            Text(
                              taskTime(said.at, now(), words),
                              style: CommentMeasures.time.style(muted),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: CommentMeasures.textTop),
                if (said.unreadable)
                  Text(
                    words.commentUnreadable,
                    style: CommentMeasures.note.style(muted),
                  )
                else
                  MarkedWords(
                    said.body,
                    markMentions: true,
                    style: CommentMeasures.text.style(palette.foreground),
                    onLink: onLink,
                  ),
                if (said.outside)
                  Text(
                    words.questionOutside,
                    style: CommentMeasures.note.style(muted),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
