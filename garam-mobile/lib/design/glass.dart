import 'dart:ui';

import 'package:flutter/material.dart';

import 'drawn.dart';
import 'theme.dart';
import 'tokens.g.dart';
import 'translucency.dart';

/// The one see-through surface: the menu, the composer and what else floats
/// over a list, never a list, a bubble or a button. A screen with several
/// puts them in one [BackdropGroup], which reads what is behind them once.
class Glass extends StatefulWidget {
  /// A floating surface with an edge and a shadow.
  const Glass({super.key, required this.radius, required this.child})
    : top = false;

  /// The head of a chat: no edge, and gone gradually at its foot.
  const Glass.top({super.key, required this.child}) : radius = 0, top = true;

  static const double blur = 18;
  static const double topBlur = 14;
  static const double saturation = 1.8;

  /// How much of [Glass.top]'s foot has no blur behind its fading colour.
  static const double topFade = 12;

  final double radius;
  final bool top;
  final Widget child;

  @override
  State<Glass> createState() => _GlassState();
}

/// Colours further from grey by [by], as CSS's `saturate` does.
ColorFilter _saturate(double by) {
  const r = 0.2126, g = 0.7152, b = 0.0722;
  final rest = 1 - by;
  return ColorFilter.matrix([
    rest * r + by, rest * g, rest * b, 0, 0, //
    rest * r, rest * g + by, rest * b, 0, 0, //
    rest * r, rest * g, rest * b + by, 0, 0, //
    0, 0, 0, 1, 0,
  ]);
}

class _GlassState extends State<Glass> {
  @override
  void initState() {
    super.initState();
    translucency.surfaces++;
  }

  @override
  void dispose() {
    translucency.surfaces--;
    super.dispose();
  }

  Widget _blurred(double sigma) => BackdropFilter.grouped(
    filter: ImageFilter.compose(
      outer: _saturate(Glass.saturation),
      inner: ImageFilter.blur(sigmaX: sigma, sigmaY: sigma),
    ),
    child: const SizedBox.expand(),
  );

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: translucency,
    builder: (context, _) {
      final palette = paletteOf(context);
      final solid = translucency.solid || MediaQuery.highContrastOf(context);
      return widget.top ? _top(palette, solid) : _floating(palette, solid);
    },
  );

  Widget _floating(Palette palette, bool solid) {
    final shape = BorderRadius.circular(widget.radius);
    return CustomPaint(
      painter: _Shadow(palette.glassShadow, widget.radius),
      child: ClipRRect(
        borderRadius: shape,
        child: Stack(
          children: [
            if (!solid) Positioned.fill(child: _blurred(Glass.blur)),
            DecoratedBox(
              position: DecorationPosition.foreground,
              decoration: BoxDecoration(
                borderRadius: shape,
                border: Border.all(color: palette.glassEdge, width: 0.5),
              ),
              child: ColoredBox(
                color: solid ? palette.glassSolid : palette.glass,
                child: widget.child,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _top(Palette palette, bool solid) {
    if (solid) {
      return ColoredBox(color: palette.glassSolid, child: widget.child);
    }
    final fill = palette.background.withValues(alpha: 0.78);
    return Stack(
      children: [
        Positioned.fill(
          bottom: Glass.topFade,
          child: ClipRect(child: _blurred(Glass.topBlur)),
        ),
        Positioned.fill(
          child: LayoutBuilder(
            builder: (context, box) => DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [fill, fill, fill.withValues(alpha: 0)],
                  stops: [
                    0,
                    (1 - Glass.topFade / box.maxHeight).clamp(0, 1),
                    1,
                  ],
                ),
              ),
            ),
          ),
        ),
        widget.child,
      ],
    );
  }
}

/// A shadow outside the shape alone: one under it would show through.
class _Shadow extends CustomPainter {
  const _Shadow(this.color, this.radius);

  final Color color;
  final double radius;

  static const double _down = 8;
  static const double _spread = 28;

  @override
  void paint(Canvas canvas, Size size) {
    final shape = RRect.fromRectAndRadius(
      Offset.zero & size,
      Radius.circular(radius),
    );
    canvas
      ..save()
      ..clipPath(
        Path.combine(
          PathOperation.difference,
          Path()..addRect((Offset.zero & size).inflate(_spread * 2)),
          Path()..addRRect(shape),
        ),
      )
      ..drawRRect(
        shape.shift(const Offset(0, _down)),
        Paint()
          ..color = color
          ..maskFilter = const MaskFilter.blur(BlurStyle.normal, _spread / 2),
      )
      ..restore();
  }

  @override
  bool shouldRepaint(_Shadow old) => old.color != color || old.radius != radius;
}

/// The foot of a screen faded into its background, so no words show beside
/// the home bar under a floating surface.
class BottomFade extends StatelessWidget {
  const BottomFade({super.key});

  @override
  Widget build(BuildContext context) {
    final background = paletteOf(context).background;
    return IgnorePointer(
      child: Container(
        height: Places.bottomFade,
        decoration: BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [background.withValues(alpha: 0), background],
          ),
        ),
      ),
    );
  }
}
