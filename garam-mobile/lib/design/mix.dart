import 'dart:math';
import 'dart:ui';

/// [amount] of [tint] over [base], mixed in oklab as the drawings'
/// `color-mix` does.
Color mixOklab(Color tint, Color base, double amount) {
  final a = _oklab(tint), b = _oklab(base);
  final (l, m, s) = _cubed([
    for (var i = 0; i < 3; i++) a[i] * amount + b[i] * (1 - amount),
  ]);
  return Color.from(
    alpha: 1,
    red: _encode(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s),
    green: _encode(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s),
    blue: _encode(-0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s),
  );
}

List<double> _oklab(Color colour) {
  final r = _decode(colour.r), g = _decode(colour.g), b = _decode(colour.b);
  final l = _root(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  final m = _root(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  final s = _root(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.7936177850 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.4285922050 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.8086757660 * s,
  ];
}

(double, double, double) _cubed(List<double> lab) {
  final [l, a, b] = lab;
  final x = l + 0.3963377774 * a + 0.2158037573 * b;
  final y = l - 0.1055613458 * a - 0.0638541728 * b;
  final z = l - 0.0894841775 * a - 1.2914855480 * b;
  return (x * x * x, y * y * y, z * z * z);
}

double _root(double value) => pow(value, 1 / 3).toDouble();

double _decode(double channel) => channel <= 0.04045
    ? channel / 12.92
    : pow((channel + 0.055) / 1.055, 2.4).toDouble();

double _encode(double light) {
  final value = light <= 0.0031308
      ? light * 12.92
      : 1.055 * pow(light, 1 / 2.4) - 0.055;
  return value.clamp(0, 1).toDouble();
}
