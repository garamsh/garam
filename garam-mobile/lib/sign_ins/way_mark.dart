import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';

/// The mark a way to sign in is listed under, in the drawing's box.
class WayMark extends StatelessWidget {
  const WayMark(this.kind, {super.key, required this.color});

  final String kind;
  final Color color;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
    child: SizedBox.square(
      dimension: WaysMeasures.markBox,
      child: Center(
        child: switch (kind) {
          'google' => Image.asset(
            'assets/sign-in/google-g.png',
            width: WaysMeasures.mark,
            height: WaysMeasures.mark,
          ),
          'apple' => CustomPaint(
            size: const Size(WaysMeasures.appleWidth, WaysMeasures.appleHeight),
            painter: _Apple(color),
          ),
          _ => Line(
            switch (kind) {
              'email' => LineIcon.mail,
              'username' => LineIcon.username,
              _ => LineIcon.key,
            },
            size: WaysMeasures.mark,
            color: color,
          ),
        },
      ),
    ),
  );
}

/// Apple's mark as the drawing has it, on a 17 by 20 box from (7, 10).
class _Apple extends CustomPainter {
  const _Apple(this.color);

  final Color color;

  static final _path = Path()
    ..moveTo(15.71, 14.88)
    ..cubicTo(16.57, 14.88, 17.64, 14.3, 18.28, 13.53)
    ..cubicTo(18.86, 12.83, 19.29, 11.85, 19.29, 10.87)
    ..cubicTo(19.29, 10.74, 19.27, 10.61, 19.25, 10.5)
    ..cubicTo(18.29, 10.54, 17.15, 11.14, 16.46, 11.95)
    ..cubicTo(15.92, 12.57, 15.42, 13.53, 15.42, 14.52)
    ..cubicTo(15.42, 14.67, 15.44, 14.81, 15.46, 14.86)
    ..cubicTo(15.52, 14.87, 15.61, 14.88, 15.71, 14.88)
    ..close()
    ..moveTo(12.69, 29.5)
    ..cubicTo(13.86, 29.5, 14.38, 28.71, 15.84, 28.71)
    ..cubicTo(17.33, 28.71, 17.65, 29.48, 18.96, 29.48)
    ..cubicTo(20.24, 29.48, 21.1, 28.29, 21.91, 27.13)
    ..cubicTo(22.81, 25.8, 23.19, 24.5, 23.21, 24.44)
    ..cubicTo(23.13, 24.41, 20.67, 23.41, 20.67, 20.6)
    ..cubicTo(20.67, 18.16, 22.61, 17.06, 22.72, 16.97)
    ..cubicTo(21.44, 15.14, 19.49, 15.09, 18.96, 15.09)
    ..cubicTo(17.52, 15.09, 16.35, 15.96, 15.61, 15.96)
    ..cubicTo(14.82, 15.96, 13.77, 15.14, 12.52, 15.14)
    ..cubicTo(10.15, 15.14, 7.75, 17.1, 7.75, 20.79)
    ..cubicTo(7.75, 23.09, 8.64, 25.51, 9.74, 27.08)
    ..cubicTo(10.69, 28.41, 11.51, 29.5, 12.69, 29.5)
    ..close();

  @override
  void paint(Canvas canvas, Size size) {
    final box = _path.getBounds();
    canvas
      ..scale(size.width / box.width, size.height / box.height)
      ..translate(-box.left, -box.top)
      ..drawPath(_path, Paint()..color = color);
  }

  @override
  bool shouldRepaint(_Apple old) => old.color != color;
}
