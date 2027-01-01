/// The box the person's own words answer a question in.
library;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../l10n/app_localizations.dart';
import 'measures.dart';
import 'theme.dart';

/// The longest words an answer takes, as garam bounds it.
const answerLimit = 2000;

class AnswerBox extends StatelessWidget {
  const AnswerBox({
    super.key,
    required this.controller,
    required this.enabled,
    required this.onSend,
    this.onChanged,
  });

  final TextEditingController controller;
  final bool enabled;

  /// Takes the words, trimmed and not empty.
  final void Function(String) onSend;
  final VoidCallback? onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final border = OutlineInputBorder(
      borderRadius: BorderRadius.circular(QuestionMeasures.boxRadius),
      borderSide: BorderSide(color: palette.input),
    );
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: QuestionMeasures.boxMin),
      child: TextField(
        controller: controller,
        enabled: enabled,
        onChanged: (_) => onChanged?.call(),
        minLines: 1,
        maxLines: 6,
        textInputAction: TextInputAction.send,
        inputFormatters: [LengthLimitingTextInputFormatter(answerLimit)],
        // Not onSubmitted alone, which would close the keyboard on an
        // empty box.
        onEditingComplete: () {
          final said = controller.text.trim();
          if (said.isNotEmpty) onSend(said);
        },
        style: QuestionMeasures.box.style(palette.foreground),
        decoration: InputDecoration(
          hintText: Words.of(context).answerDifferently,
          hintStyle: QuestionMeasures.box.style(palette.mutedForeground),
          isDense: true,
          contentPadding: const EdgeInsets.symmetric(
            horizontal: QuestionMeasures.boxSide,
            vertical: QuestionMeasures.boxPadding,
          ),
          enabledBorder: border,
          disabledBorder: border,
          focusedBorder: border.copyWith(
            borderSide: BorderSide(color: palette.ring, width: 2),
          ),
        ),
      ),
    );
  }
}
