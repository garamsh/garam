import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../l10n/app_localizations.dart';

/// The PC showing its code, as the drawing has it. The pattern is a
/// picture of a code and no code.
class PcDrawing extends StatelessWidget {
  const PcDrawing({super.key});

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    return ExcludeSemantics(
      child: Padding(
        padding: const EdgeInsets.only(bottom: PcDrawingMeasures.bottom),
        child: SizedBox(
          width: PcDrawingMeasures.width,
          child: Column(
            children: [
              Container(
                height: PcDrawingMeasures.screen,
                width: PcDrawingMeasures.width,
                decoration: BoxDecoration(
                  color: PcDrawingColours.screen,
                  borderRadius: BorderRadius.circular(PcDrawingMeasures.radius),
                  border: Border.all(
                    width: PcDrawingMeasures.edge,
                    color: dark
                        ? PcDrawingColours.edgeDark
                        : PcDrawingColours.edge,
                  ),
                ),
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  spacing: PcDrawingMeasures.gap,
                  children: [
                    Text(
                      Words.of(context).linkPcSays,
                      textScaler: TextScaler.noScaling,
                      style: PcDrawingMeasures.says.style(PcDrawingColours.ink),
                    ),
                    const CustomPaint(
                      size: Size.square(PcDrawingMeasures.code),
                      painter: _Pattern(),
                    ),
                  ],
                ),
              ),
              ClipPath(
                clipper: const _Stand(),
                child: Container(
                  width: PcDrawingMeasures.standWidth,
                  height: PcDrawingMeasures.standHeight,
                  color: PcDrawingColours.stand,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Pattern extends CustomPainter {
  const _Pattern();

  static const _cells = 29;

  @override
  void paint(Canvas canvas, Size size) {
    final cell = size.width / _cells;
    final paint = Paint()..color = PcDrawingColours.code;
    void fill(int x, int y, [int w = 1, int h = 1]) => canvas.drawRect(
      Rect.fromLTWH(x * cell, y * cell, w * cell, h * cell),
      paint,
    );
    bool finder(int x, int y) =>
        (x < 8 || x >= _cells - 8) && y < 8 || x < 8 && y >= _cells - 8;
    for (var y = 0; y < _cells; y++) {
      for (var x = 0; x < _cells; x++) {
        if (!finder(x, y) && (x * x * 3 + y * 7 + x * y) % 5 < 2) fill(x, y);
      }
    }
    for (final (x, y) in const [(0, 0), (_cells - 7, 0), (0, _cells - 7)]) {
      fill(x, y, 7);
      fill(x, y + 6, 7);
      fill(x, y, 1, 7);
      fill(x + 6, y, 1, 7);
      fill(x + 2, y + 2, 3, 3);
    }
  }

  @override
  bool shouldRepaint(_Pattern old) => false;
}

class _Stand extends CustomClipper<Path> {
  const _Stand();

  @override
  Path getClip(Size size) {
    final w = size.width, h = size.height;
    return Path()..addPolygon([
      Offset(w * 0.22, 0),
      Offset(w * 0.78, 0),
      Offset(w * 0.84, h * 0.78),
      Offset(w, h * 0.78),
      Offset(w, h),
      Offset(0, h),
      Offset(0, h * 0.78),
      Offset(w * 0.16, h * 0.78),
    ], true);
  }

  @override
  bool shouldReclip(_Stand old) => false;
}
