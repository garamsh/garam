import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';

/// garam's mark beside its name.
class Wordmark extends StatelessWidget {
  const Wordmark({super.key});

  @override
  Widget build(BuildContext context) {
    final color = paletteOf(context).foreground;
    return Semantics(
      container: true,
      header: true,
      label: 'garam',
      child: ExcludeSemantics(
        child: Row(
          mainAxisSize: MainAxisSize.min,
          spacing: StartMeasures.markGap,
          children: [
            CustomPaint(
              size: const Size.square(StartMeasures.mark),
              painter: _MarkPainter(color),
            ),
            Text('GARAM', style: StartMeasures.word.style(color)),
          ],
        ),
      ),
    );
  }
}

class _MarkPainter extends CustomPainter {
  const _MarkPainter(this.color);

  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 100);
    final path = Path()
      ..fillType = PathFillType.evenOdd
      ..addRRect(RRect.fromLTRBR(0, 0, 100, 100, const Radius.circular(4)))
      ..addRect(const Rect.fromLTRB(17, 15, 45, 29))
      ..addRect(const Rect.fromLTRB(45, 15, 59, 85))
      ..addRect(const Rect.fromLTRB(17, 71, 45, 85))
      ..addRect(const Rect.fromLTRB(59, 43, 87, 57));
    canvas.drawPath(path, Paint()..color = color);
  }

  @override
  bool shouldRepaint(_MarkPainter old) => old.color != color;
}
