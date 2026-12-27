import 'package:flutter/painting.dart';

const fontFamily = 'Pretendard';

/// Text as the approved drawings set it: a size in logical pixels, a
/// weight on the variable font's axis and a line height as a multiple of
/// the size, its leading split evenly above and below.
TextStyle textStyle({
  required double size,
  required Color color,
  double weight = 400,
  double height = 1.5,
  double letterSpacing = 0,
}) => TextStyle(
  fontFamily: fontFamily,
  fontSize: size,
  color: color,
  height: height,
  letterSpacing: letterSpacing * size,
  leadingDistribution: TextLeadingDistribution.even,
  fontWeight: FontWeight.values[(weight / 100).round() - 1],
  fontVariations: [FontVariation('wght', weight)],
);
