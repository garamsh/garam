import 'package:flutter/painting.dart';

const fontFamily = 'Pretendard';

/// Text as the drawings set it: a size in logical pixels, a weight on the
/// variable font's axis, a line height and a letter spacing as multiples
/// of the size.
class TextSpec {
  const TextSpec({
    required this.size,
    this.weight = 400,
    this.height = 1.5,
    this.letterSpacing = 0,
    this.tabular = false,
  });

  final double size;
  final double weight;
  final double height;
  final double letterSpacing;

  /// Every figure as wide as the others, as the drawings set times.
  final bool tabular;

  /// The style in [color], the leading split evenly above and below.
  TextStyle style(Color color) => TextStyle(
    fontFamily: fontFamily,
    fontSize: size,
    color: color,
    height: height,
    letterSpacing: letterSpacing * size,
    leadingDistribution: TextLeadingDistribution.even,
    fontWeight: FontWeight.values[(weight / 100).round() - 1],
    fontVariations: [FontVariation('wght', weight)],
    fontFeatures: tabular ? const [FontFeature.tabularFigures()] : null,
  );
}
