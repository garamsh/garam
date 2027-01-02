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

/// The drawings' text sizes, by what the words are.
abstract final class TypeScale {
  static const screenTitle = TextSpec(
    size: 26,
    weight: 700,
    height: 1,
    letterSpacing: -0.02,
  );
  static const pageTitle = TextSpec(size: 20, weight: 700);
  static const rowName = TextSpec(size: 16, weight: 600);
  static const body = TextSpec(size: 16);
  static const second = TextSpec(size: 15);
  static const meta = TextSpec(size: 14);
  static const menu = TextSpec(size: 12, height: 1.2);
}
