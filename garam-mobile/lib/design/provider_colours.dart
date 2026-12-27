import 'dart:ui';

/// The colours Google and Apple set for their sign-in buttons, by theme.
/// They are the providers', not the app's tokens.
class ProviderColours {
  const ProviderColours({
    required this.fill,
    required this.label,
    required this.edge,
  });

  final Color fill;
  final Color label;
  final Color edge;

  static ProviderColours google(Brightness brightness) =>
      brightness == Brightness.dark
      ? const ProviderColours(
          fill: Color(0xFF131314),
          label: Color(0xFFE3E3E3),
          edge: Color(0xFF8E918F),
        )
      : const ProviderColours(
          fill: Color(0xFFFFFFFF),
          label: Color(0xFF1F1F1F),
          edge: Color(0xFF747775),
        );

  /// The edge of the white Apple button, which only the light theme shows,
  /// and of the other buttons beside the providers' own.
  static Color edgeBeside(Brightness brightness) => google(brightness).edge;
}
