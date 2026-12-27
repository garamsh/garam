import 'package:flutter/material.dart';

import '../design/back_arrow.dart';
import '../design/measures.dart';
import '../design/theme.dart';

/// A screen about deleting the account: a title, what it says, and what
/// can be done at its foot. It scrolls where large text outgrows it.
class DeletionPage extends StatelessWidget {
  const DeletionPage({
    super.key,
    required this.title,
    required this.children,
    this.actions = const [],
    this.back = true,
    this.gap = DeletionMeasures.buttonGap,
  });

  final String title;
  final List<Widget> children;
  final List<Widget> actions;
  final bool back;

  /// Between the [actions].
  final double gap;

  @override
  Widget build(BuildContext context) => Scaffold(
    body: SafeArea(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (back)
            const SizedBox(
              height: ChatHeaderMeasures.minHeight,
              child: Padding(
                padding: EdgeInsets.only(left: ChatHeaderMeasures.start),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: BackArrow(),
                ),
              ),
            )
          else
            const SizedBox(height: DeletionMeasures.noHeader),
          Expanded(
            child: CustomScrollView(
              slivers: [
                SliverFillRemaining(
                  hasScrollBody: false,
                  child: Padding(
                    padding: const EdgeInsets.only(
                      top: DeletionMeasures.top,
                      bottom: DeletionMeasures.bottom,
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Padding(
                          padding: const EdgeInsets.symmetric(
                            horizontal: DeletionMeasures.side,
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              // Said again where it changes on a screen.
                              Semantics(
                                header: true,
                                liveRegion: true,
                                child: Text(
                                  title,
                                  style: FormMeasures.title.style(
                                    paletteOf(context).foreground,
                                  ),
                                ),
                              ),
                              ...children,
                            ],
                          ),
                        ),
                        const Spacer(),
                        Padding(
                          padding: const EdgeInsets.symmetric(
                            horizontal: DeletionMeasures.footSide,
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            spacing: gap,
                            children: actions,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    ),
  );
}

/// One paragraph under the title.
class DeletionLine extends StatelessWidget {
  const DeletionLine(
    this.words, {
    super.key,
    this.top = DeletionMeasures.lineGap,
  });

  final String words;
  final double top;

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.only(top: top),
    child: Text(
      words,
      style: DeletionMeasures.line.style(paletteOf(context).foreground),
    ),
  );
}
