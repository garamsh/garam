import 'package:flutter/widgets.dart';

import 'measures.dart';

/// The line icons of the approved drawings, on their 24px grid.
enum LineIcon { home, chat, cowork, question }

class Line extends StatelessWidget {
  const Line(
    this.icon, {
    super.key,
    required this.size,
    required this.color,
    this.stroke = MenuMeasures.stroke,
  });

  final LineIcon icon;
  final double size;
  final Color color;
  final double stroke;

  @override
  Widget build(BuildContext context) => CustomPaint(
    size: Size.square(size),
    painter: _LinePainter(icon, color, stroke),
  );
}

class _LinePainter extends CustomPainter {
  const _LinePainter(this.icon, this.color, this.stroke);

  final LineIcon icon;
  final Color color;
  final double stroke;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 24);
    final line = Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = stroke
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round;
    const corner = Radius.circular(1.5);
    const bubble = Radius.circular(8);
    final path = Path();
    switch (icon) {
      case LineIcon.home:
        path
          ..moveTo(4, 11)
          ..lineTo(12, 4)
          ..lineTo(20, 11)
          ..lineTo(20, 19)
          ..arcToPoint(const Offset(18.5, 20.5), radius: corner)
          ..lineTo(5.5, 20.5)
          ..arcToPoint(const Offset(4, 19), radius: corner)
          ..close()
          ..moveTo(9.5, 20.5)
          ..lineTo(9.5, 14.5)
          ..lineTo(14.5, 14.5)
          ..lineTo(14.5, 20.5);
      case LineIcon.chat:
        path
          ..moveTo(21, 12)
          ..arcToPoint(const Offset(9.4, 19.1), radius: bubble)
          ..lineTo(4, 20)
          ..lineTo(5, 15.4)
          ..arcToPoint(const Offset(21, 12), radius: bubble, largeArc: true)
          ..close();
      case LineIcon.cowork:
        path.addRect(const Rect.fromLTRB(6, 3, 18, 21));
        for (final y in const [8.0, 12.0, 16.0]) {
          path
            ..moveTo(3, y)
            ..lineTo(6, y);
        }
        for (final y in const [8.0, 12.0]) {
          path
            ..moveTo(10, y)
            ..lineTo(15, y);
        }
      case LineIcon.question:
        path.addOval(
          Rect.fromCircle(center: const Offset(12, 12), radius: 8.5),
        );
        canvas.drawCircle(const Offset(12, 12), 2.6, Paint()..color = color);
    }
    canvas.drawPath(path, line);
  }

  @override
  bool shouldRepaint(_LinePainter old) =>
      old.icon != icon || old.color != color || old.stroke != stroke;
}
