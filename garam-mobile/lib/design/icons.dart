import 'package:flutter/widgets.dart';

import 'lucide.g.dart';
import 'svg_shapes.dart';

export 'lucide.g.dart';

/// A Lucide icon as Lucide draws it: its 24px grid scaled to [size], a
/// stroke of 2 on that grid, round caps and joins.
class Line extends StatelessWidget {
  const Line(this.icon, {super.key, required this.size, required this.color});

  final LineIcon icon;
  final double size;
  final Color color;

  @override
  Widget build(BuildContext context) =>
      CustomPaint(size: Size.square(size), painter: _LinePainter(icon, color));
}

class _LinePainter extends CustomPainter {
  const _LinePainter(this.icon, this.color);

  final LineIcon icon;
  final Color color;

  static final _outlines = <LineIcon, Path>{};
  static final _fills = <LineIcon, Path>{};

  static Path _pathOf(Iterable<SvgShape> shapes) {
    final path = Path();
    for (final shape in shapes) {
      shape.addTo(path);
    }
    return path;
  }

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 24);
    canvas.drawPath(
      _fills[icon] ??= _pathOf(icon.shapes.where((shape) => shape.filled)),
      Paint()..color = color,
    );
    canvas.drawPath(
      _outlines[icon] ??= _pathOf(icon.shapes),
      Paint()
        ..color = color
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2
        ..strokeCap = StrokeCap.round
        ..strokeJoin = StrokeJoin.round,
    );
  }

  @override
  bool shouldRepaint(_LinePainter old) =>
      old.icon != icon || old.color != color;
}
