import 'package:flutter/material.dart';

import 'measures.dart';
import 'tokens.g.dart';
import 'type.dart';

/// The palette of the theme [context] is drawn in.
Palette paletteOf(BuildContext context) =>
    Theme.of(context).brightness == Brightness.dark
    ? Palette.dark
    : Palette.light;

/// The app's theme for one brightness, built from lib/design's colours.
ThemeData garamTheme(Brightness brightness) {
  final palette = brightness == Brightness.dark ? Palette.dark : Palette.light;
  return ThemeData(
    brightness: brightness,
    fontFamily: fontFamily,
    scaffoldBackgroundColor: palette.background,
    splashFactory: NoSplash.splashFactory,
    highlightColor: palette.accent,
    textSelectionTheme: TextSelectionThemeData(
      cursorColor: palette.brand,
      selectionHandleColor: palette.brand,
      selectionColor: palette.brand.withValues(alpha: 0.28),
    ),
    colorScheme: ColorScheme(
      brightness: brightness,
      primary: palette.primary,
      onPrimary: palette.primaryForeground,
      secondary: palette.secondary,
      onSecondary: palette.secondaryForeground,
      error: palette.danger,
      onError: palette.background,
      surface: palette.background,
      onSurface: palette.foreground,
    ),
    textTheme: TextTheme(
      bodyMedium: BodyMeasures.text.style(palette.foreground),
    ),
  );
}
