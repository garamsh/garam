// Reads the oklch colours of a stylesheet's theme blocks as ARGB.
import 'dart:math';

/// The colours that [selector]'s blocks declare, a later stylesheet
/// replacing an earlier one's value. A block is one whose line is the
/// selector alone.
Map<String, int> themeColours(List<String> stylesheets, String selector) {
  final block = RegExp(
    '^${RegExp.escape(selector)} \\{\$(.*?)^\\}',
    multiLine: true,
    dotAll: true,
  );
  final declaration = RegExp(
    r'--([\w-]+):\s*oklch\(\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)'
    r'(?:\s*/\s*([\d.]+)%)?\s*\)',
  );
  return {
    for (final css in stylesheets)
      for (final found in block.allMatches(css))
        for (final colour in declaration.allMatches(found[1]!))
          colour[1]!: argb(
            double.parse(colour[2]!),
            double.parse(colour[3]!),
            double.parse(colour[4]!),
            double.parse(colour[5] ?? '100') / 100,
          ),
  };
}

/// An oklch colour in sRGB, each channel clipped to the gamut.
int argb(double lightness, double chroma, double hue, double alpha) {
  final a = chroma * cos(hue * pi / 180);
  final b = chroma * sin(hue * pi / 180);
  num cube(double value) => pow(value, 3);
  final l = cube(lightness + 0.3963377774 * a + 0.2158037573 * b);
  final m = cube(lightness - 0.1055613458 * a - 0.0638541728 * b);
  final s = cube(lightness - 0.0894841775 * a - 1.2914855480 * b);
  int channel(num linear) {
    final clipped = linear.clamp(0, 1).toDouble();
    final encoded = clipped <= 0.0031308
        ? 12.92 * clipped
        : 1.055 * pow(clipped, 1 / 2.4) - 0.055;
    return (encoded * 255).round();
  }

  return (alpha * 255).round() << 24 |
      channel(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s) << 16 |
      channel(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s) << 8 |
      channel(-0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s);
}
