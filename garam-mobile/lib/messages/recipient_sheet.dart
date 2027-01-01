/// Choosing whom a message is to: people and bots of the person's
/// organizations in one list, the latest written to first.
library;

import 'dart:async';
import 'dart:math';

import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../devices/sheet.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_sheets.dart';
import 'face.dart';
import 'messages_port.dart';

/// How long typing rests before the names are asked for.
const _rest = Duration(milliseconds: 300);

Future<Recipient?> chooseRecipient(
  BuildContext context,
  MessagesPort messages,
) => showSheet<Recipient>(
  context,
  (_) => _Recipients(messages),
  radius: NewTaskMeasures.sheetRadius,
  scrim: MessageMeasures.scrim,
);

class _Recipients extends StatefulWidget {
  const _Recipients(this.messages);

  final MessagesPort messages;

  @override
  State<_Recipients> createState() => _RecipientsState();
}

class _RecipientsState extends State<_Recipients> {
  final _query = TextEditingController();
  final _focus = FocusNode();
  Timer? _waiting;

  /// The pages read for [_query]; null until the first came.
  List<Recipient>? _found;
  RecipientPage? _last;
  var _unread = false;
  var _reading = false;
  var _asked = 0;

  @override
  void initState() {
    super.initState();
    _focus.addListener(() => setState(() {}));
    unawaited(_read());
  }

  @override
  void dispose() {
    _waiting?.cancel();
    _query.dispose();
    _focus.dispose();
    super.dispose();
  }

  void _typed(String _) {
    _waiting?.cancel();
    // An answer for what was typed before is not told.
    _asked++;
    setState(() {
      _found = null;
      _last = null;
      _unread = false;
    });
    _waiting = Timer(_rest, () => unawaited(_read()));
  }

  /// Reads the first page, or the one after what is read.
  Future<void> _read({String? after}) async {
    final asked = ++_asked;
    _reading = true;
    try {
      final page = await widget.messages.recipients(
        _query.text.trim(),
        pageToken: after,
      );
      if (!mounted || asked != _asked) return;
      setState(() {
        _found = [if (after != null) ...?_found, ...page.recipients];
        _last = page;
        _unread = false;
      });
    } on MessagesUnread {
      if (!mounted || asked != _asked) return;
      setState(() => _unread = true);
    }
    _reading = false;
  }

  /// A page that did not come is asked for again only by a press.
  bool _near(ScrollNotification scroll) {
    final next = _last?.next;
    if (next != null &&
        !_reading &&
        !_unread &&
        scroll.metrics.extentAfter < MessageMeasures.row * 4) {
      unawaited(_read(after: next));
    }
    return false;
  }

  @override
  Widget build(BuildContext context) {
    final media = MediaQuery.of(context);
    final top = _focus.hasFocus
        ? media.viewPadding.top + MessageMeasures.searchingTop
        : MessageMeasures.sheetTop;
    final height = max(media.size.height - top, media.size.height * 0.5);
    final keyboard = media.viewInsets.bottom;
    return SizedBox(
      height: height,
      child: Padding(
        padding: EdgeInsets.only(
          bottom: keyboard > 0 ? keyboard : media.padding.bottom,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _search(),
            Expanded(child: _list()),
          ],
        ),
      ),
    );
  }

  Widget _search() {
    final words = Words.of(context);
    final palette = paletteOf(context);
    OutlineInputBorder border(Color color) => OutlineInputBorder(
      borderRadius: BorderRadius.circular(NewTaskMeasures.chipRadius),
      borderSide: BorderSide(color: color),
    );
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        NewTaskMeasures.optionSide,
        MessageMeasures.searchTop,
        NewTaskMeasures.optionSide,
        MessageMeasures.searchBottom,
      ),
      child: TextField(
        controller: _query,
        focusNode: _focus,
        onChanged: _typed,
        textInputAction: TextInputAction.search,
        style: MessageMeasures.person.style(palette.foreground),
        decoration: InputDecoration(
          hintText: words.taskFind,
          hintStyle: MessageMeasures.person.style(palette.mutedForeground),
          prefixIcon: Padding(
            padding: const EdgeInsets.only(
              left: NewTaskMeasures.searchPad,
              right: NewTaskMeasures.searchGap,
            ),
            child: Line(
              LineIcon.search,
              size: NewTaskMeasures.searchIcon,
              color: palette.mutedForeground,
            ),
          ),
          prefixIconConstraints: const BoxConstraints(),
          isDense: true,
          constraints: const BoxConstraints(minHeight: NewTaskMeasures.search),
          contentPadding: const EdgeInsets.symmetric(vertical: 11),
          enabledBorder: border(palette.input),
          focusedBorder: border(palette.input),
        ),
      ),
    );
  }

  Widget _list() {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final found = _found;
    final last = _last;
    Widget said(String text) => Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: NewTaskMeasures.optionSide,
        vertical: MessageMeasures.textTop,
      ),
      child: Text(
        text,
        style: MessageMeasures.org.style(palette.mutedForeground),
      ),
    );
    Widget retry() => Center(
      child: TextButton(
        onPressed: () {
          setState(() => _unread = false);
          unawaited(_read(after: _last?.next));
        },
        child: Text(words.retry),
      ),
    );
    if (found == null) {
      return _unread
          ? Column(children: [said(words.messageRecipientsUnread), retry()])
          : const Center(child: CircularProgressIndicator.adaptive());
    }
    final gaps = last!.gaps;
    // One organization and no bot of their own says nothing by a name.
    final orgs = last.organizations > 1 || found.any((one) => one.mine);
    return NotificationListener<ScrollNotification>(
      onNotification: _near,
      child: ListView(
        padding: EdgeInsets.zero,
        children: [
          if (gaps.notYet.isNotEmpty)
            said(words.notHereNames(gaps.notYet.join(', '))),
          if (gaps.slow.isNotEmpty)
            said(words.slowSources(gaps.slow.join(', '))),
          if (found.isEmpty)
            said(
              _query.text.trim().isEmpty
                  ? words.messageNoRecipients
                  : words.messageNoName,
            ),
          for (final one in found)
            _Row(one, showOrg: orgs || one.teams.isNotEmpty),
          if (_unread)
            retry()
          else if (last.next != null)
            const Padding(
              padding: EdgeInsets.all(MessageMeasures.textTop),
              child: Center(child: CircularProgressIndicator.adaptive()),
            ),
        ],
      ),
    );
  }
}

class _Row extends StatelessWidget {
  const _Row(this.one, {required this.showOrg});

  final Recipient one;
  final bool showOrg;

  @override
  Widget build(BuildContext context) => MergeSemantics(
    child: Semantics(
      button: true,
      child: InkWell(
        onTap: () => Navigator.of(context).pop(one),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: MessageMeasures.row),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: NewTaskMeasures.optionSide,
            ),
            child: Row(
              children: [
                MessageFace(
                  bot: one.bot,
                  name: one.name,
                  look: one.look,
                  size: MessageMeasures.face,
                ),
                const SizedBox(width: NewTaskMeasures.optionGap),
                Expanded(child: _said(context)),
              ],
            ),
          ),
        ),
      ),
    ),
  );

  /// The name, with where they are at the row's end, or under the name
  /// in large text.
  Widget _said(BuildContext context) {
    final name = Text(
      one.name,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: MessageMeasures.person.style(paletteOf(context).foreground),
    );
    if (!showOrg) return name;
    final large =
        MediaQuery.textScalerOf(context).scale(1) >=
        MessageMeasures.largeTextScale;
    if (large) {
      return Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [name, RecipientPlace(one)],
      );
    }
    return LayoutBuilder(
      builder: (context, room) => Row(
        spacing: NewTaskMeasures.optionGap,
        children: [
          Expanded(child: name),
          ConstrainedBox(
            constraints: BoxConstraints(maxWidth: room.maxWidth / 2),
            child: RecipientPlace(one),
          ),
        ],
      ),
    );
  }
}

/// Where a recipient is: their organization, with their team where two
/// there have one name, or that it is the person's own bot.
class RecipientPlace extends StatelessWidget {
  const RecipientPlace(this.one, {super.key});

  final Recipient one;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final name = one.mine
        ? words.messageMyBot
        : [one.orgName, ...one.teams].join(' ');
    return Row(
      mainAxisSize: MainAxisSize.min,
      spacing: NewTaskMeasures.chipInner,
      children: [
        OrgMark(
          one.mine ? words.personalMark : one.orgName,
          size: NewTaskMeasures.orgMark,
        ),
        Flexible(
          child: Text(
            name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: MessageMeasures.org.style(
              paletteOf(context).mutedForeground,
            ),
          ),
        ),
      ],
    );
  }
}
