import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';

/// What stands over the rows of one day or one part.
class CoworkHead extends StatelessWidget {
  const CoworkHead(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(
      CoworkMeasures.side,
      CoworkMeasures.headTop,
      CoworkMeasures.side,
      CoworkMeasures.headBottom,
    ),
    child: Semantics(
      header: true,
      child: Text(
        text,
        style: CoworkMeasures.head.style(paletteOf(context).mutedForeground),
      ),
    ),
  );
}

/// A line under a list, saying what it lacks.
class CoworkFootnote extends StatelessWidget {
  const CoworkFootnote(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(CoworkMeasures.side),
    child: Text(
      text,
      textAlign: TextAlign.center,
      style: CoworkMeasures.head.style(paletteOf(context).mutedForeground),
    ),
  );
}

/// A list with nothing in it, which can still be pulled to read again.
class CoworkEmpty extends StatelessWidget {
  const CoworkEmpty(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(NoticeMeasures.padding),
    child: Text(
      text,
      textAlign: TextAlign.center,
      style: NoticeMeasures.text.style(paletteOf(context).mutedForeground),
    ),
  );
}

/// A page or a file in a list: its name and when it changed, and under
/// them where it is and who changed it or how big it is.
class CoworkRow extends StatelessWidget {
  const CoworkRow({
    super.key,
    required this.icon,
    required this.title,
    required this.time,
    required this.under,
    required this.aside,
    required this.onTap,
  });

  final LineIcon icon;
  final String title, time, under;
  final String? aside;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    // With large text the two do not fit beside each other, and a name
    // cut to a letter or two says nothing.
    final stacked =
        MediaQuery.textScalerOf(context).scale(1) > CoworkMeasures.stackedScale;
    Widget line(String first, TextStyle style, String? second) {
      final name = Text(
        first,
        maxLines: stacked ? 2 : 1,
        overflow: TextOverflow.ellipsis,
        style: style,
      );
      final other = second == null
          ? null
          : Text(second, style: CoworkMeasures.aside.style(muted));
      return stacked
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [name, ?other],
            )
          : Row(
              spacing: CoworkMeasures.asideGap,
              children: [
                Expanded(child: name),
                ?other,
              ],
            );
    }

    return MergeSemantics(
      child: Semantics(
        button: true,
        child: InkWell(
          onTap: onTap,
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: CoworkMeasures.row),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: CoworkMeasures.side,
                vertical: CoworkMeasures.rowTop,
              ),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Padding(
                    padding: const EdgeInsets.only(
                      top: CoworkMeasures.iconTop - CoworkMeasures.rowTop,
                    ),
                    child: Line(icon, size: CoworkMeasures.icon, color: muted),
                  ),
                  const SizedBox(width: CoworkMeasures.iconGap),
                  Expanded(
                    child: Column(
                      children: [
                        line(
                          title,
                          CoworkMeasures.title.style(palette.foreground),
                          time,
                        ),
                        line(under, CoworkMeasures.under.style(muted), aside),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// A page or folder in the tree, [depth] levels in.
class CoworkTreeRow extends StatelessWidget {
  const CoworkTreeRow({
    super.key,
    required this.icon,
    required this.title,
    required this.depth,
    required this.open,
    required this.onTap,
    required this.onToggle,
  });

  final LineIcon icon;
  final String title;
  final int depth;

  /// Null where it holds nothing.
  final bool? open;
  final VoidCallback onTap, onToggle;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final open = this.open;
    return CustomPaint(
      painter: _Guides(depth, palette.border),
      child: Row(
        children: [
          Expanded(
            child: MergeSemantics(
              child: Semantics(
                button: true,
                expanded: open,
                child: InkWell(
                  onTap: onTap,
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(
                      minHeight: CoworkMeasures.treeRow,
                    ),
                    child: Padding(
                      padding: EdgeInsets.only(
                        left:
                            CoworkMeasures.side + CoworkMeasures.indent * depth,
                        right: open == null ? CoworkMeasures.side : 0,
                      ),
                      child: Row(
                        spacing: CoworkMeasures.treeGap,
                        children: [
                          Line(
                            icon,
                            size: CoworkMeasures.treeIcon,
                            color: palette.mutedForeground,
                          ),
                          Expanded(
                            child: Text(
                              title,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: CoworkMeasures.name.style(
                                palette.foreground,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
          if (open != null)
            Padding(
              padding: const EdgeInsets.only(
                right:
                    CoworkMeasures.side -
                    (CoworkMeasures.chevronReach - CoworkMeasures.chevron) / 2,
              ),
              child: Semantics(
                container: true,
                button: true,
                label: open ? words.coworkHideInside : words.coworkShowInside,
                child: InkResponse(
                  onTap: onToggle,
                  child: SizedBox.square(
                    dimension: CoworkMeasures.chevronReach,
                    child: Center(
                      child: Line(
                        open ? LineIcon.chevronDown : LineIcon.chevronForward,
                        size: CoworkMeasures.chevron,
                        color: palette.mutedForeground,
                      ),
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// The lines beside the rows of an open folder.
class _Guides extends CustomPainter {
  const _Guides(this.depth, this.color);

  final int depth;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()..color = color;
    for (var level = 0; level < depth; level++) {
      final x =
          CoworkMeasures.side +
          CoworkMeasures.treeIcon / 2 +
          CoworkMeasures.indent * level;
      canvas.drawRect(Rect.fromLTWH(x - 0.5, 0, 1, size.height), paint);
    }
  }

  @override
  bool shouldRepaint(_Guides old) => old.depth != depth || old.color != color;
}
