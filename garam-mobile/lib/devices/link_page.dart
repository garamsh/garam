import 'package:flutter/material.dart';

import '../auth/lock_gate.dart';
import '../design/back_arrow.dart';
import '../design/measures.dart';
import '../design/theme.dart';

/// A screen of linking: something in the middle, a title under it, and
/// what can be done at the foot. At large text the middle scrolls.
class LinkPage extends StatelessWidget {
  const LinkPage({
    super.key,
    required this.middle,
    required this.title,
    required this.foot,
    this.named,
    this.lines = const [],
    this.below = const [],
    this.back = true,
  });

  final Widget middle;
  final String title;

  /// Said strongly under the title: the name of what it is about.
  final String? named;
  final List<String> lines;

  /// What stands under the lines.
  final List<Widget> below;
  final List<Widget> foot;
  final bool back;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final said = Column(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        middle,
        Semantics(
          header: true,
          child: Text(
            title,
            textAlign: TextAlign.center,
            style: LinkMeasures.title.style(palette.foreground),
          ),
        ),
        if (named case final named?)
          Padding(
            padding: const EdgeInsets.only(top: LinkMeasures.lineTop),
            child: Text(
              named,
              textAlign: TextAlign.center,
              style: LinkMeasures.named.style(palette.foreground),
            ),
          ),
        for (final line in lines)
          Padding(
            padding: const EdgeInsets.only(top: LinkMeasures.lineTop),
            child: Text(
              line,
              textAlign: TextAlign.center,
              style: LinkMeasures.line.style(palette.mutedForeground),
            ),
          ),
        ...below,
      ],
    );
    return Concealed(
      child: Scaffold(
        body: SafeArea(
          child: Padding(
            padding: const EdgeInsets.only(
              left: LinkMeasures.side,
              right: LinkMeasures.side,
              bottom: LinkMeasures.bottom,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (back)
                  SizedBox(
                    height: ChatHeaderMeasures.minHeight,
                    // The arrow stands further out than what is read.
                    child: Transform.translate(
                      offset: const Offset(
                        ChatHeaderMeasures.start - LinkMeasures.side,
                        0,
                      ),
                      child: const Align(
                        alignment: Alignment.centerLeft,
                        child: BackArrow(),
                      ),
                    ),
                  ),
                Expanded(
                  child: LayoutBuilder(
                    builder: (context, space) => SingleChildScrollView(
                      child: ConstrainedBox(
                        constraints: BoxConstraints(minHeight: space.maxHeight),
                        child: Padding(
                          padding: const EdgeInsets.only(
                            bottom: LinkMeasures.middleBottom,
                          ),
                          child: said,
                        ),
                      ),
                    ),
                  ),
                ),
                Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  spacing: LinkMeasures.footGap,
                  children: foot,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// What can be done besides the screen's button, as words alone.
class LinkWords extends StatelessWidget {
  const LinkWords(
    this.label, {
    super.key,
    required this.onPressed,
    required this.style,
  });

  final String label;
  final VoidCallback? onPressed;
  final TextStyle style;

  @override
  Widget build(BuildContext context) => TextButton(
    onPressed: onPressed,
    style: TextButton.styleFrom(
      minimumSize: const Size.fromHeight(FormMeasures.linkHeight),
      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
    ),
    child: Text(label, textAlign: TextAlign.center, style: style),
  );
}
