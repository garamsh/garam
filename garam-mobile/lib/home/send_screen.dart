import 'dart:async';

import 'package:flutter/material.dart';

import '../chat/space_mark.dart';
import '../design/back_arrow.dart';
import '../design/choice_buttons.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'bot_heading.dart';
import 'hidden_marks.dart';

/// The whole of a message a bot asks leave to send, read from the PC for
/// this one approval. It offers no button it cannot show the whole for,
/// sends only what was scrolled to its end, and closes itself once the
/// request no longer waits.
class SendScreen extends StatefulWidget {
  const SendScreen({
    super.key,
    required this.host,
    required this.cardId,
    required this.now,
  });

  final HostPort host;
  final String cardId;
  final DateTime Function() now;

  @override
  State<SendScreen> createState() => _SendScreenState();
}

class _SendScreenState extends State<SendScreen> {
  StreamSubscription<Home>? _homes;
  PcView? _pc;
  Entry? _entry;
  SendValue? _value;
  Refusal? _refused;
  var _reading = false;

  /// Why the last answer did not end well.
  Refusal? _failed;
  Timer? _renewal;
  final _scroll = ScrollController();

  /// The digest of what was last scrolled to its end.
  String? _readToEnd;

  /// Set while the person is asked for the key and the PC answers: a value
  /// read meanwhile would end the one being signed.
  var _answering = false;

  /// Set where a read was wanted while [_answering].
  var _due = false;

  /// Ahead of the two minutes a value is good for.
  static const _renewAfter = Duration(seconds: 100);

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_reachEnd);
    _homes = widget.host.watchHome().listen(_see);
  }

  void _reachEnd() {
    final digest = _value?.digest;
    if (!mounted || digest == null || digest == _readToEnd) return;
    if (!_scroll.hasClients || _scroll.position.extentAfter > 1) return;
    setState(() => _readToEnd = digest);
  }

  void _see(Home home) {
    if (home is! HostHome) return;
    PcView? pc;
    Entry? entry;
    for (final candidate in home.pcs) {
      for (final found in candidate.entries) {
        if (found.id == widget.cardId && found.answered == null) {
          (pc, entry) = (candidate, found);
        }
      }
    }
    if (entry == null) {
      final route = ModalRoute.of(context);
      if (_entry != null && route != null && route.isActive) {
        Navigator.of(context).removeRoute(route);
      }
      return;
    }
    final changed = _entry != null && _entry!.digest != entry.digest;
    setState(() {
      _pc = pc;
      _entry = entry;
      // What is being answered stays until the answer ends.
      if ((changed || !pc!.on) && !_answering) _forget();
    });
    if (pc!.on && _value == null && _refused == null) _read();
  }

  void _forget() {
    _renewal?.cancel();
    _value = null;
    _refused = null;
  }

  Future<void> _read() async {
    if (_reading) return;
    if (_answering) {
      _due = true;
      return;
    }
    _reading = true;
    final asked = _entry?.digest;
    var again = false;
    try {
      final value = await widget.host.openSend(widget.cardId);
      if (!mounted || !(_pc?.on ?? false)) return;
      if (_answering) {
        _due = true;
        return;
      }
      if (value.digest == _entry?.digest) {
        _renewal?.cancel();
        _renewal = Timer(_renewAfter, _read);
        setState(() => _value = value);
      } else {
        // Of another card than the one shown. Where the card changed
        // meanwhile, ask again; else the view that shows it is on its
        // way and asks then.
        again = asked != _entry?.digest;
      }
    } on HostRefusal catch (refusal) {
      _drop(refusal.reason);
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      _drop(Refusal.unavailable);
    } finally {
      _reading = false;
      if (again) unawaited(_read());
    }
  }

  void _drop(Refusal reason) {
    if (!mounted) return;
    _renewal?.cancel();
    setState(() {
      _value = null;
      _refused = reason;
    });
  }

  /// The value is spent whatever comes of it, so a failed answer reads
  /// the message again before another press.
  Future<void> _answer(SendValue value, SendButton button) async {
    if (_answering) return;
    setState(() => _failed = null);
    _answering = true;
    try {
      await widget.host.answerSend(value, button, stands: () => _stands(value));
    } catch (error) {
      if (mounted) {
        _renewal?.cancel();
        setState(() {
          _value = null;
          _failed = error is HostRefusal ? error.reason : Refusal.unavailable;
        });
        _due = true;
      }
      rethrow;
    } finally {
      _answering = false;
      if (mounted) _catchUp();
    }
  }

  /// Whether [value] is still of the request this screen shows.
  bool _stands(SendValue value) =>
      mounted &&
      (ModalRoute.of(context)?.isActive ?? false) &&
      (_pc?.on ?? false) &&
      _entry?.digest == value.digest;

  /// Takes up what waited for an answer to end.
  void _catchUp() {
    final value = _value;
    final on = _pc?.on ?? false;
    if (value != null && (!on || value.digest != _entry?.digest)) {
      setState(_forget);
      _due = true;
    }
    if (_due && on) {
      _due = false;
      unawaited(_read());
    }
  }

  void _retry() {
    setState(() => _refused = null);
    _read();
  }

  @override
  void dispose() {
    _homes?.cancel();
    _renewal?.cancel();
    _scroll.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final entry = _entry;
    final pc = _pc;
    // A text that fits is at its end without being scrolled.
    if (_value != null && _value!.digest != _readToEnd) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _reachEnd());
    }
    return Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              constraints: const BoxConstraints(
                minHeight: ChatHeaderMeasures.minHeight,
              ),
              padding: const EdgeInsets.only(left: ChatHeaderMeasures.start),
              alignment: Alignment.centerLeft,
              child: const BackArrow(),
            ),
            if (entry != null && pc != null) ...[
              Expanded(
                child: _Message(
                  entry,
                  bot: pc.bots[entry.botId],
                  value: _value,
                  scroll: _scroll,
                  now: widget.now,
                ),
              ),
              _bar(context, pc),
            ],
          ],
        ),
      ),
    );
  }

  Widget _bar(BuildContext context, PcView pc) {
    final words = Words.of(context);
    final muted = SendMeasures.toLabel.style(
      paletteOf(context).mutedForeground,
    );
    Widget said(String text) =>
        Text(text, textAlign: TextAlign.center, style: muted);
    final value = _value;
    final Widget bar;
    if (!pc.on) {
      bar = said(words.answerWhenOn);
    } else if (_refused == Refusal.answerOnHost) {
      bar = said(words.answerOnPc);
    } else if (_refused != null) {
      bar = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          said(words.loadFailed),
          const SizedBox(height: SendMeasures.barTop),
          ChoiceButtons(tall: true, [
            (
              label: words.reload,
              primary: false,
              onPressed: () async => _retry(),
            ),
          ]),
        ],
      );
    } else if (value == null) {
      bar = said(words.loading);
    } else {
      final read = value.digest == _readToEnd;
      final known = _known(value);
      final named = seen(value.recipient).isNotEmpty;
      final choices = ChoiceButtons(
        key: ValueKey(value.value),
        tall: true,
        gap: SendMeasures.barGap,
        [
          for (final (button, label) in [
            (SendButton.rejectOnce, words.refuseSend),
            (SendButton.allowOnce, words.allowSend),
          ])
            if (value.buttons.contains(button) &&
                (button == SendButton.rejectOnce || known && named))
              (
                label: label,
                primary: button == SendButton.allowOnce,
                onPressed: button == SendButton.rejectOnce || read
                    ? () => _answer(value, button)
                    : null,
              ),
        ],
      );
      bar = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (!known) ...[
            said(words.sendOnPc),
            const SizedBox(height: SendMeasures.barTop),
          ] else if (!read) ...[
            said(words.moreBelow),
            const SizedBox(height: SendMeasures.barTop),
          ],
          choices,
        ],
      );
    }
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        SendMeasures.side,
        SendMeasures.barTop,
        SendMeasures.side,
        SendMeasures.barBottom,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (_failed != null && pc.on) ...[
            Semantics(
              liveRegion: true,
              child: said(
                _failed == Refusal.unknown
                    ? words.sendUnknown
                    : words.answerFailed,
              ),
            ),
            const SizedBox(height: SendMeasures.barTop),
          ],
          bar,
        ],
      ),
    );
  }
}

/// What a PC says beside the message, by the names it gives them
/// (garam-desktop/internal/ask/kinds.go).
@visibleForTesting
const sendFacts = {
  'title',
  'move',
  'due',
  'parent',
  'question',
  'button',
  'thread',
  'before',
  'quote',
  'after',
  'unshown',
  'organization',
};

const _moves = {'assign', 'ask'};

/// Whether every fact of [value] is one this screen can say. A choice
/// is offered more than once; of any other fact only one is drawn.
bool _known(SendValue value) {
  final once = <String>{};
  return value.facts.every(
    (fact) =>
        sendFacts.contains(fact.name) &&
        (fact.name == 'button' || once.add(fact.name)) &&
        (fact.name != 'move' || _moves.contains(fact.value)),
  );
}

class _Message extends StatelessWidget {
  const _Message(
    this.entry, {
    required this.bot,
    required this.value,
    required this.scroll,
    required this.now,
  });

  final Entry entry;
  final Bot? bot;

  /// Null until the PC has given the whole.
  final SendValue? value;
  final ScrollController scroll;
  final DateTime Function() now;

  /// [text] with a mark at each hidden character.
  Widget _marked(
    BuildContext context,
    String text,
    TextStyle style, {
    bool lines = true,
  }) => Text.rich(
    TextSpan(children: _spans(context, text, lines: lines)),
    style: style,
  );

  List<TextSpan> _spans(
    BuildContext context,
    String text, {
    bool lines = true,
    TextStyle? style,
  }) => [
    for (final piece in marked(text, lines: lines))
      TextSpan(
        text: piece.text,
        style: piece.mark
            ? TextStyle(
                backgroundColor: paletteOf(context).muted,
                fontWeight: FontWeight.w600,
              )
            : style,
      ),
  ];

  bool _hides(SendValue value) {
    bool any(String text, {bool lines = true}) =>
        marked(text, lines: lines).any((piece) => piece.mark);
    return any(value.recipient, lines: false) ||
        any(switch (value.recipientSpace) {
          Organization(:final name) => name,
          _ => '',
        }, lines: false) ||
        any(value.text) ||
        value.facts.any((fact) => any(fact.value));
  }

  /// Where the message goes. One the PC does not know is said to be so.
  List<Widget> _space(BuildContext context, Space space, Color muted) {
    final words = Words.of(context);
    final style = ChatRowMeasures.preview.style(muted);
    final name = switch (space) {
      Personal() => words.personalSpace,
      Organization(:final name) => name,
      SpaceNotKnown() => words.spaceNotKnown,
    };
    return [
      if (space is! SpaceNotKnown) ...[
        SpaceMark(space),
        const SizedBox(width: SendMeasures.toGap),
      ],
      // A text of its own, so that a name turns nothing but itself.
      _marked(context, name, style, lines: false),
    ];
  }

  /// The facts under the message, each value in its own column so that
  /// none of its lines reads as another fact.
  List<Widget> _details(BuildContext context, SendValue value, Color muted) {
    final words = Words.of(context);
    final style = SendMeasures.toLabel.style(muted);
    String? one(String name) =>
        value.facts.where((fact) => fact.name == name).firstOrNull?.value;
    Widget row(String label, Widget child) => Padding(
      padding: const EdgeInsets.only(top: SendMeasures.factTop),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: style),
          const SizedBox(width: SendMeasures.toGap),
          Expanded(child: child),
        ],
      ),
    );
    final (before, quote, after) = (one('before'), one('quote'), one('after'));
    return [
      for (final fact in value.facts)
        if (switch (fact.name) {
              'due' => words.factDue,
              'parent' => words.factParent,
              'question' => words.factQuestion,
              'button' => words.factOption,
              'thread' => words.factThread,
              'organization' => words.factOrganization,
              _ => null,
            }
            case final label?)
          row(label, _marked(context, fact.value, style)),
      if (before != null || quote != null || after != null)
        row(
          words.factQuote,
          Text.rich(
            TextSpan(
              children: [
                ..._spans(context, before ?? ''),
                ..._spans(
                  context,
                  quote ?? '',
                  style: TextStyle(
                    fontWeight: FontWeight.w600,
                    color: paletteOf(context).foreground,
                  ),
                ),
                ..._spans(context, after ?? ''),
              ],
            ),
            style: style,
          ),
        ),
      for (final fact in value.facts)
        // Named as one that nothing here has words for, to be seen.
        if (!sendFacts.contains(fact.name) ||
            fact.name == 'move' && !_moves.contains(fact.value))
          row(fact.name, _marked(context, fact.value, style)),
      if (one('unshown') != null)
        Padding(
          padding: const EdgeInsets.only(top: SendMeasures.factTop),
          child: Text(words.factUnshown, style: style),
        ),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final value = this.value;
    final title = value?.facts
        .where((fact) => fact.name == 'title')
        .firstOrNull
        ?.value;
    final move = value?.facts
        .where((fact) => fact.name == 'move')
        .firstOrNull
        ?.value;
    return SelectionArea(
      // All of it is laid out, so that where its end is is known.
      child: SingleChildScrollView(
        controller: scroll,
        padding: const EdgeInsets.fromLTRB(
          SendMeasures.side,
          SendMeasures.top,
          SendMeasures.side,
          0,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            BotHeading(bot, at: entry.at, now: now),
            const SizedBox(height: SendMeasures.titleTop),
            Semantics(
              header: true,
              child: _marked(
                context,
                title ?? entry.title ?? words.sendQuestion,
                SendMeasures.title.style(palette.foreground),
              ),
            ),
            if (value != null) ...[
              if (_hides(value)) ...[
                const SizedBox(height: SendMeasures.toTop),
                Text(
                  words.hiddenCharacters,
                  style: SendMeasures.toLabel.style(palette.foreground),
                ),
              ],
              const SizedBox(height: SendMeasures.toTop),
              ConstrainedBox(
                constraints: const BoxConstraints(
                  minHeight: SendMeasures.toHeight,
                ),
                child: Align(
                  alignment: Alignment.centerLeft,
                  heightFactor: 1,
                  child: Wrap(
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      if (seen(value.recipient) case final name
                          when name.isNotEmpty) ...[
                        Text(
                          words.sendTo,
                          style: SendMeasures.toLabel.style(muted),
                        ),
                        const SizedBox(width: SendMeasures.toLabelGap),
                        InitialAvatar(name, size: SendMeasures.toFace),
                        const SizedBox(width: SendMeasures.toGap),
                        _marked(
                          context,
                          value.recipient,
                          SendMeasures.toName.style(palette.foreground),
                          lines: false,
                        ),
                      ] else
                        Text(
                          words.recipientNotKnown,
                          style: SendMeasures.toName.style(palette.foreground),
                        ),
                      const SizedBox(width: SendMeasures.spaceGap),
                      ..._space(context, value.recipientSpace, muted),
                      if (_moves.contains(move)) ...[
                        const SizedBox(width: SendMeasures.spaceGap),
                        Text(
                          move == 'assign' ? words.moveAssign : words.moveAsk,
                          style: SendMeasures.toLabel.style(muted),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: SendMeasures.bodySide,
                  vertical: SendMeasures.bodyTop,
                ),
                decoration: BoxDecoration(
                  color: palette.card,
                  border: Border.all(color: palette.border),
                  borderRadius: BorderRadius.circular(SendMeasures.bodyRadius),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  spacing: SendMeasures.paragraphGap,
                  children: [
                    for (final paragraph in value.text.split('\n\n'))
                      _marked(
                        context,
                        paragraph,
                        SendMeasures.body.style(palette.foreground),
                      ),
                  ],
                ),
              ),
              ..._details(context, value, muted),
            ],
          ],
        ),
      ),
    );
  }
}
