import 'package:flutter/material.dart';

import '../tasks/tasks_port.dart' show TaskStage;
import 'theme.dart';

/// The mark of where a task stands: a ring with its sign inside.
class StageGlyph extends StatelessWidget {
  const StageGlyph(this.stage, {super.key, required this.size});

  final TaskStage stage;
  final double size;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return CustomPaint(
      size: Size.square(size),
      painter: _StagePainter(
        stage,
        stage == TaskStage.yours ? palette.warn : palette.mutedForeground,
      ),
    );
  }
}

class _StagePainter extends CustomPainter {
  const _StagePainter(this.stage, this.color);

  final TaskStage stage;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 16);
    final line = Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.5
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round;
    final fill = Paint()..color = color;
    canvas.drawCircle(const Offset(8, 8), 6.2, line);
    switch (stage) {
      case TaskStage.yours:
        canvas.drawCircle(const Offset(8, 8), 2.4, fill);
      case TaskStage.doing:
        canvas.drawPath(
          Path()
            ..moveTo(8, 4.4)
            ..arcToPoint(
              const Offset(8, 11.6),
              radius: const Radius.circular(3.6),
            )
            ..close(),
          fill,
        );
      case TaskStage.waiting:
        canvas.drawPath(
          Path()
            ..moveTo(8, 4.6)
            ..lineTo(8, 8)
            ..lineTo(10.2, 9.6),
          line,
        );
      case TaskStage.delivered:
        canvas.drawPath(
          Path()
            ..moveTo(5, 8)
            ..lineTo(11, 8)
            ..moveTo(8.6, 5.6)
            ..lineTo(11, 8)
            ..lineTo(8.6, 10.4),
          line,
        );
      case TaskStage.done:
        canvas.drawPath(
          Path()
            ..moveTo(5.2, 8.2)
            ..lineTo(7.2, 10.2)
            ..lineTo(10.8, 6.2),
          line,
        );
    }
  }

  @override
  bool shouldRepaint(_StagePainter old) =>
      old.stage != stage || old.color != color;
}
