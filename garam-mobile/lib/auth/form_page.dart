import 'package:flutter/material.dart';

import '../design/back_arrow.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import 'lock_gate.dart';

/// A screen of the way in that is opened from another: the way back, a
/// title and what follows it, scrolling under the keyboard.
class FormPage extends StatelessWidget {
  const FormPage({
    super.key,
    required this.title,
    required this.children,
    this.foot,
  });

  final String title;
  final List<Widget> children;

  /// What stands at the bottom and does not scroll.
  final Widget? foot;

  @override
  Widget build(BuildContext context) => Concealed(
    child: Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const SizedBox(
              height: ChatHeaderMeasures.minHeight,
              child: Padding(
                padding: EdgeInsets.only(left: ChatHeaderMeasures.start),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: BackArrow(),
                ),
              ),
            ),
            Expanded(
              // Not a lazy list: a field scrolled away keeps its autofill.
              child: SingleChildScrollView(
                padding: const EdgeInsets.fromLTRB(
                  FormMeasures.side,
                  FormMeasures.top,
                  FormMeasures.side,
                  FormMeasures.side,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Semantics(
                      header: true,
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
            ),
            if (foot case final foot?)
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  FormMeasures.footSide,
                  FormMeasures.footTop,
                  FormMeasures.footSide,
                  FormMeasures.footBottom,
                ),
                child: foot,
              ),
          ],
        ),
      ),
    ),
  );
}

/// What garam or the screen refused, said aloud as it appears.
class FormRefusal extends StatelessWidget {
  const FormRefusal(this.words, {super.key, this.top = 0, this.small = false});

  final String words;
  final double top;

  /// The size a field's own refusal is drawn in.
  final bool small;

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.only(top: top),
    child: Semantics(
      liveRegion: true,
      child: Text(
        words,
        style: (small ? FormMeasures.note : FormMeasures.refusal).style(
          paletteOf(context).danger,
        ),
      ),
    ),
  );
}

/// A question under a form and the link that answers it.
class FormAside extends StatelessWidget {
  const FormAside({
    super.key,
    required this.question,
    required this.answer,
    required this.onPressed,
  });

  final String question;
  final String answer;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Wrap(
      alignment: WrapAlignment.center,
      crossAxisAlignment: WrapCrossAlignment.center,
      spacing: AgeMeasures.againGap,
      children: [
        Text(question, style: AgeMeasures.again.style(palette.mutedForeground)),
        Semantics(
          container: true,
          link: true,
          child: InkWell(
            onTap: onPressed,
            child: ConstrainedBox(
              constraints: const BoxConstraints(
                minHeight: StartMeasures.legalHeight,
              ),
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: AgeMeasures.linkSide,
                ),
                child: Center(
                  widthFactor: 1,
                  heightFactor: 1,
                  child: Text(
                    answer,
                    style: AgeMeasures.againLink.style(palette.foreground),
                  ),
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

/// A way on from a form, as underlined words; null [onPressed] is one
/// that is not open now.
class FormLink extends StatelessWidget {
  const FormLink(this.words, {super.key, required this.onPressed});

  final String words;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    button: true,
    enabled: onPressed != null,
    child: InkWell(
      onTap: onPressed,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: FormMeasures.linkHeight),
        child: Center(
          widthFactor: 1,
          heightFactor: 1,
          child: Text(
            words,
            style: FormMeasures.link
                .style(paletteOf(context).foreground)
                .copyWith(decoration: TextDecoration.underline),
          ),
        ),
      ),
    ),
  );
}
