/// The one card a question is drawn as, wherever it is asked. Its words
/// are the asker's: material to read, drawn as plain words.
library;

import 'package:flutter/material.dart';

import 'drawn.dart';
import 'icons.dart';
import 'measures.dart';
import 'theme.dart';
import 'tokens.g.dart';

/// One way to answer. [warns] is one that takes something away.
typedef CardOption = ({String title, String? result, bool warns});

class QuestionCard extends StatelessWidget {
  const QuestionCard(
    this.question, {
    super.key,
    this.under = const [],
    this.documents = const [],
    this.options = const [],
    this.onPick,
    this.sending,
    this.said,
    this.saidBy,
    this.note,
    this.closed = false,
  });

  final String question;

  /// What is read under the question before its documents.
  final List<Widget> under;

  /// The titles of the documents it is about.
  final List<String> documents;
  final List<CardOption> options;

  /// Answers with an option's place; null while none may be pressed.
  final void Function(int)? onPick;

  /// The option whose answer is on its way.
  final int? sending;

  /// The answer it got, which makes the card the small one.
  final String? said;

  /// Who answered and when, where that is another person's to know.
  final String? saidBy;

  /// What is said in place of the options: taken back, or answered
  /// elsewhere.
  final String? note;

  /// Whether nobody answers it any more, which makes it the small card
  /// with [note].
  final bool closed;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final large =
        MediaQuery.textScalerOf(context).scale(1) >= ButtonMeasures.stackFrom;
    final done = said != null || closed;
    return Container(
      padding: large
          ? CardMeasures.largePadding
          : done
          ? CardMeasures.donePadding
          : CardMeasures.padding,
      decoration: BoxDecoration(
        color: palette.cardFill,
        borderRadius: BorderRadius.circular(CardMeasures.radius),
        border: Border.all(color: palette.cardEdge),
        boxShadow: palette.cardShadow,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: done
            ? _done(palette)
            : [
                Semantics(
                  header: true,
                  child: Text(
                    question,
                    style: CardMeasures.question.style(palette.foreground),
                  ),
                ),
                for (final part in under) ...[
                  const SizedBox(height: CardMeasures.underTop),
                  part,
                ],
                if (documents.isNotEmpty) ...[
                  const SizedBox(height: CardMeasures.documentsTop),
                  for (final title in documents) _document(palette, title),
                ],
                if (options.isNotEmpty)
                  const SizedBox(height: CardMeasures.optionsTop),
                for (final (index, option) in options.indexed) ...[
                  if (index > 0)
                    const SizedBox(height: CardMeasures.optionsGap),
                  _option(palette, index, option, chevron: !large),
                ],
                if (note case final note?) ...[
                  const SizedBox(height: CardMeasures.optionsTop),
                  _noted(palette, note),
                ],
              ],
      ),
    );
  }

  Widget _noted(Palette palette, String note) => Semantics(
    liveRegion: true,
    child: Text(note, style: CardMeasures.under.style(palette.cardSecond)),
  );

  List<Widget> _done(Palette palette) => [
    Text(question, style: CardMeasures.doneQuestion.style(palette.cardSecond)),
    for (final part in under) ...[
      const SizedBox(height: CardMeasures.underTop),
      part,
    ],
    const SizedBox(height: CardMeasures.saidTop),
    if (said case final said?)
      Semantics(
        container: true,
        liveRegion: true,
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.only(top: 3),
              child: Line(
                LineIcon.check,
                size: CardMeasures.check,
                color: palette.chosenMark,
              ),
            ),
            const SizedBox(width: CardMeasures.checkGap),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    said,
                    style: CardMeasures.said.style(palette.foreground),
                  ),
                  if (saidBy case final by?)
                    Text(
                      by,
                      style: CardMeasures.result.style(palette.optionSecond),
                    ),
                ],
              ),
            ),
          ],
        ),
      )
    else if (note case final note?)
      _noted(palette, note),
  ];

  Widget _document(Palette palette, String title) => ConstrainedBox(
    constraints: const BoxConstraints(minHeight: CardMeasures.document),
    child: Row(
      children: [
        Line(
          LineIcon.document,
          size: CardMeasures.documentIcon,
          color: palette.cardMark,
        ),
        const SizedBox(width: CardMeasures.documentGap),
        Expanded(
          child: Text(
            title,
            style: CardMeasures.documentTitle.style(palette.cardSecond),
          ),
        ),
      ],
    ),
  );

  Widget _option(
    Palette palette,
    int index,
    CardOption option, {
    required bool chevron,
  }) {
    final press = onPick == null || sending != null
        ? null
        : () => onPick!(index);
    final radius = BorderRadius.circular(CardMeasures.optionRadius);
    final name = option.warns ? palette.danger : palette.foreground;
    return Semantics(
      container: true,
      button: true,
      enabled: press != null,
      // Its own material, so the fill is drawn over the card's.
      child: Material(
        type: MaterialType.transparency,
        child: Ink(
          decoration: BoxDecoration(
            color: palette.option,
            borderRadius: radius,
          ),
          child: InkWell(
            onTap: press,
            borderRadius: radius,
            highlightColor: palette.optionPressed,
            child: Padding(
              padding: CardMeasures.optionPadding,
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          option.title,
                          style: CardMeasures.option.style(name),
                        ),
                        if (option.result case final result?) ...[
                          const SizedBox(height: CardMeasures.resultTop),
                          Text(
                            result,
                            style: CardMeasures.result.style(
                              palette.optionSecond,
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                  if (chevron || sending == index) ...[
                    const SizedBox(width: CardMeasures.chevronGap),
                    SizedBox.square(
                      dimension: CardMeasures.chevron,
                      child: sending == index
                          ? CircularProgressIndicator(
                              strokeWidth: MenuMeasures.stroke,
                              color: palette.cardMark,
                            )
                          : Line(
                              LineIcon.chevronForward,
                              size: CardMeasures.chevron,
                              color: palette.cardMark,
                            ),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
