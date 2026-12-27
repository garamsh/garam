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

/// The whole of a message a bot asks leave to send, read from the PC for
/// this one approval. It offers no button it cannot show the whole for,
/// and closes itself once the request no longer waits.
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
  var _failed = false;
  Timer? _renewal;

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
    _homes = widget.host.watchHome().listen(_see);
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
      if (changed || !pc!.on) {
        _renewal?.cancel();
        _value = null;
        _refused = null;
      }
    });
    if (pc!.on && _value == null && _refused == null) _read();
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
    setState(() => _failed = false);
    _answering = true;
    try {
      await widget.host.answerSend(value, button);
    } catch (error) {
      if (mounted) {
        _renewal?.cancel();
        setState(() {
          _value = null;
          _failed = true;
        });
        _due = true;
      }
      rethrow;
    } finally {
      _answering = false;
      if (_due && mounted) {
        _due = false;
        unawaited(_read());
      }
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
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final entry = _entry;
    final pc = _pc;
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
      bar = ChoiceButtons(
        key: ValueKey(value.value),
        tall: true,
        gap: SendMeasures.barGap,
        [
          for (final (button, label) in [
            (SendButton.rejectOnce, words.refuseSend),
            (SendButton.allowOnce, words.allowSend),
          ])
            if (value.buttons.contains(button))
              (
                label: label,
                primary: button == SendButton.allowOnce,
                onPressed: () => _answer(value, button),
              ),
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
          if (_failed && pc.on) ...[
            Semantics(liveRegion: true, child: said(words.answerFailed)),
            const SizedBox(height: SendMeasures.barTop),
          ],
          bar,
        ],
      ),
    );
  }
}

class _Message extends StatelessWidget {
  const _Message(
    this.entry, {
    required this.bot,
    required this.value,
    required this.now,
  });

  final Entry entry;
  final Bot? bot;

  /// Null until the PC has given the whole.
  final SendValue? value;
  final DateTime Function() now;

  /// Where the message goes. One the PC does not know is said to be so.
  List<Widget> _space(Words words, Space space, Color muted) {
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
      Text(name, style: style),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final value = this.value;
    return SelectionArea(
      child: ListView(
        padding: const EdgeInsets.fromLTRB(
          SendMeasures.side,
          SendMeasures.top,
          SendMeasures.side,
          0,
        ),
        children: [
          BotHeading(bot, at: entry.at, now: now),
          const SizedBox(height: SendMeasures.titleTop),
          Semantics(
            header: true,
            child: Text(
              entry.title ?? words.sendQuestion,
              style: SendMeasures.title.style(palette.foreground),
            ),
          ),
          if (value != null) ...[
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
                    Text(
                      words.sendTo,
                      style: SendMeasures.toLabel.style(muted),
                    ),
                    const SizedBox(width: SendMeasures.toLabelGap),
                    InitialAvatar(value.recipient, size: SendMeasures.toFace),
                    const SizedBox(width: SendMeasures.toGap),
                    Text(
                      value.recipient,
                      style: SendMeasures.toName.style(palette.foreground),
                    ),
                    const SizedBox(width: SendMeasures.spaceGap),
                    ..._space(words, value.recipientSpace, muted),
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
                    Text(
                      paragraph,
                      style: SendMeasures.body.style(palette.foreground),
                    ),
                ],
              ),
            ),
            for (final fact in value.facts) ...[
              const SizedBox(height: SendMeasures.factTop),
              Text(
                '${fact.name}: ${fact.value}',
                style: SendMeasures.toLabel.style(muted),
              ),
            ],
          ],
        ],
      ),
    );
  }
}
