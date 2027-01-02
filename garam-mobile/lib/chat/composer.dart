import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';

/// Where the owner writes. It stays in sight above the keyboard, and
/// keeps the keyboard up after sending.
class Composer extends StatefulWidget {
  const Composer({
    super.key,
    required this.botName,
    required this.onSend,
    this.onStop,
    this.draft,
    this.onDraft,
  });

  final String botName;
  final Future<void> Function(String text) onSend;

  /// Set while a turn runs that can be stopped from here. An empty
  /// field then offers the stop in the place of the send.
  final VoidCallback? onStop;

  /// What the field opens with, and each change to it.
  final String? draft;
  final void Function(String words)? onDraft;

  @override
  State<Composer> createState() => _ComposerState();
}

class _ComposerState extends State<Composer> {
  late final _draft = TextEditingController(text: widget.draft);

  @override
  void initState() {
    super.initState();
    _draft.addListener(() => widget.onDraft?.call(_draft.text));
  }

  @override
  void dispose() {
    _draft.dispose();
    super.dispose();
  }

  /// Words the phone could not take stay in the field.
  Future<void> _send() async {
    final text = _draft.text.trim();
    if (text.isEmpty) return;
    _draft.clear();
    try {
      await widget.onSend(text);
    } catch (error, stack) {
      if (mounted && _draft.text.isEmpty) _draft.text = text;
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final large =
        MediaQuery.textScalerOf(context).scale(1) >=
        ComposerMeasures.largeTextScale;
    final muted = ComposerMeasures.text.style(palette.mutedForeground);
    return Container(
      margin: const EdgeInsets.fromLTRB(
        ComposerMeasures.side,
        0,
        ComposerMeasures.side,
        ComposerMeasures.bottom,
      ),
      padding: const EdgeInsets.fromLTRB(
        ComposerMeasures.start,
        ComposerMeasures.top,
        ComposerMeasures.end,
        ComposerMeasures.inner,
      ),
      decoration: BoxDecoration(
        border: Border.all(color: palette.input),
        borderRadius: BorderRadius.circular(ComposerMeasures.radius),
      ),
      child: Column(
        children: [
          Container(
            constraints: const BoxConstraints(
              minHeight: ComposerMeasures.lineMin,
            ),
            padding: const EdgeInsets.fromLTRB(
              ComposerMeasures.lineStart,
              ComposerMeasures.lineTop,
              ComposerMeasures.lineEnd,
              0,
            ),
            child: TextField(
              controller: _draft,
              minLines: 1,
              maxLines: large
                  ? ComposerMeasures.linesAtLargeText
                  : ComposerMeasures.lines,
              textInputAction: TextInputAction.newline,
              // A keyboard keeps nothing of what is said to a bot.
              enableIMEPersonalizedLearning: false,
              style: ComposerMeasures.text.style(palette.foreground),
              cursorColor: palette.brand,
              cursorWidth: ComposerMeasures.cursor,
              decoration: InputDecoration.collapsed(
                hintText: words.messageTo(widget.botName),
                hintStyle: muted,
              ),
            ),
          ),
          Align(
            alignment: Alignment.centerRight,
            child: ValueListenableBuilder(
              valueListenable: _draft,
              builder: (context, draft, _) {
                final ready = draft.text.trim().isNotEmpty;
                if (!ready && widget.onStop != null) return _stop(context);
                return _button(
                  context,
                  label: words.sendMessage,
                  onTap: ready ? _send : null,
                  fill: ready ? palette.primary : palette.muted,
                  mark: Line(
                    LineIcon.arrowUp,
                    size: ComposerMeasures.sendIcon,
                    color: ready
                        ? palette.primaryForeground
                        : palette.mutedForeground,
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }

  Widget _stop(BuildContext context) {
    final palette = paletteOf(context);
    return _button(
      context,
      label: Words.of(context).stopBot,
      onTap: widget.onStop,
      fill: palette.primary,
      mark: Container(
        width: ComposerMeasures.stopSquare,
        height: ComposerMeasures.stopSquare,
        decoration: BoxDecoration(
          color: palette.primaryForeground,
          borderRadius: BorderRadius.circular(ComposerMeasures.stopRadius),
        ),
      ),
    );
  }

  /// Send or stop: it shows that it is pressed, and takes a finger over
  /// the platform's least target, which on Android is wider than it
  /// looks.
  Widget _button(
    BuildContext context, {
    required String label,
    required VoidCallback? onTap,
    required Color fill,
    required Widget mark,
  }) {
    final target = Theme.of(context).platform == TargetPlatform.android
        ? kMinInteractiveDimension
        : ComposerMeasures.send;
    final round = BorderRadius.circular(ComposerMeasures.sendRadius);
    return Semantics(
      container: true,
      button: true,
      enabled: onTap != null,
      label: label,
      onTap: onTap,
      excludeSemantics: true,
      child: Material(
        type: MaterialType.transparency,
        child: InkWell(
          onTap: onTap,
          borderRadius: round,
          child: SizedBox.square(
            dimension: target,
            child: Center(
              child: Ink(
                width: ComposerMeasures.send,
                height: ComposerMeasures.send,
                decoration: BoxDecoration(color: fill, borderRadius: round),
                child: Center(child: mark),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
