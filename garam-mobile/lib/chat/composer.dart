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
    this.draft,
    this.onDraft,
  });

  final String botName;
  final Future<void> Function(String text) onSend;

  /// What the field opens with, and each change to it.
  final String? draft;
  final void Function(String words)? onDraft;

  @override
  State<Composer> createState() => ComposerState();
}

class ComposerState extends State<Composer> {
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

  /// Puts [words] in the field, under what is written there.
  void put(String words) =>
      _draft.text = _draft.text.isEmpty ? words : '${_draft.text}\n$words';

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
    // The least target, on Android wider than the send looks. What it
    // reaches past the send is taken from the room around it, so that the
    // composer stands as drawn.
    final target = Theme.of(context).platform == TargetPlatform.android
        ? kMinInteractiveDimension
        : ComposerMeasures.send;
    final past = (target - ComposerMeasures.send) / 2;
    return Container(
      margin: const EdgeInsets.fromLTRB(
        ComposerMeasures.side,
        0,
        ComposerMeasures.side,
        ComposerMeasures.bottom,
      ),
      padding: EdgeInsets.fromLTRB(
        ComposerMeasures.start,
        ComposerMeasures.top,
        ComposerMeasures.end - past,
        ComposerMeasures.inner - past,
      ),
      decoration: BoxDecoration(
        border: Border.all(color: palette.input),
        borderRadius: BorderRadius.circular(ComposerMeasures.radius),
      ),
      child: Column(
        children: [
          Container(
            constraints: BoxConstraints(
              minHeight: ComposerMeasures.lineMin - past,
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
                return _button(
                  context,
                  target: target,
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

  /// The send shows that it is pressed, and takes a finger over
  /// [target].
  Widget _button(
    BuildContext context, {
    required double target,
    required String label,
    required VoidCallback? onTap,
    required Color fill,
    required Widget mark,
  }) {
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
