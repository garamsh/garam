import 'package:flutter/widgets.dart';

import 'measures.dart';

/// The line icons of the approved drawings, on their 24px grid.
enum LineIcon {
  home,
  chat,
  cowork,
  question,
  chevronBack,
  arrowBack,
  arrowUp,
  copy,
  clock,
  computer,
  check,
  lock,
  settings,
  eye,
  eyeOff,
  close,
  phone,
  plus,
  chevronForward,
  globe,
  bell,
  mail,
  key,
  person,
  document,
  folder,
  paperclip,
  tasks,
  image,
  chevronDown,
  bulb,
  calendar,
  search,
  more,
  reopen,
  trash,
  archive,
  pencil,
  sunrise,
  undo,
  list,
  write,
}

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
    const edge = Radius.circular(2);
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
      case LineIcon.lock:
        path
          ..addRRect(RRect.fromRectXY(const Rect.fromLTRB(5, 11, 19, 21), 2, 2))
          ..moveTo(8, 11)
          ..lineTo(8, 7.5)
          ..arcToPoint(const Offset(16, 7.5), radius: const Radius.circular(4))
          ..lineTo(16, 11);
      case LineIcon.settings:
        for (final (y, knob) in const [(7.0, 15.0), (17.0, 9.0)]) {
          path
            ..moveTo(4, y)
            ..lineTo(knob - 2.5, y)
            ..addOval(Rect.fromCircle(center: Offset(knob, y), radius: 2.5))
            ..moveTo(knob + 2.5, y)
            ..lineTo(20, y);
        }
      case LineIcon.eye || LineIcon.eyeOff:
        path
          ..moveTo(2.5, 12)
          ..quadraticBezierTo(12, -0.5, 21.5, 12)
          ..quadraticBezierTo(12, 24.5, 2.5, 12)
          ..addOval(Rect.fromCircle(center: const Offset(12, 12), radius: 3));
        if (icon == LineIcon.eyeOff) {
          path
            ..moveTo(4, 4)
            ..lineTo(20, 20);
        }
      case LineIcon.calendar:
        path
          ..addRRect(RRect.fromLTRBR(3, 4, 21, 22, edge))
          ..moveTo(8, 2)
          ..lineTo(8, 6)
          ..moveTo(16, 2)
          ..lineTo(16, 6)
          ..moveTo(3, 10)
          ..lineTo(21, 10);
      case LineIcon.search:
        path
          ..addOval(const Rect.fromLTRB(4, 4, 18, 18))
          ..moveTo(20, 20)
          ..lineTo(16, 16);
      case LineIcon.close:
        path
          ..moveTo(5, 5)
          ..lineTo(19, 19)
          ..moveTo(19, 5)
          ..lineTo(5, 19);
      case LineIcon.chevronBack:
        path
          ..moveTo(15, 18)
          ..lineTo(9, 12)
          ..lineTo(15, 6);
      case LineIcon.arrowBack:
        path
          ..moveTo(19, 12)
          ..lineTo(5, 12)
          ..moveTo(11, 6)
          ..lineTo(5, 12)
          ..lineTo(11, 18);
      case LineIcon.arrowUp:
        path
          ..moveTo(12, 19)
          ..lineTo(12, 6)
          ..moveTo(6, 12)
          ..lineTo(12, 6)
          ..lineTo(18, 12);
      case LineIcon.copy:
        path
          ..addRRect(RRect.fromLTRBR(8, 8, 21, 21, const Radius.circular(2.2)))
          ..moveTo(5, 16)
          ..arcToPoint(const Offset(3, 14), radius: edge)
          ..lineTo(3, 5)
          ..arcToPoint(const Offset(5, 3), radius: edge)
          ..lineTo(14, 3)
          ..arcToPoint(const Offset(16, 5), radius: edge);
      case LineIcon.clock:
        path
          ..addOval(Rect.fromCircle(center: const Offset(12, 12), radius: 8.5))
          ..moveTo(12, 7.5)
          ..lineTo(12, 12)
          ..lineTo(15, 14);
      case LineIcon.computer:
        path
          ..addRRect(RRect.fromLTRBR(2, 3, 22, 17, const Radius.circular(2)))
          ..moveTo(8, 21)
          ..lineTo(16, 21)
          ..moveTo(12, 17)
          ..lineTo(12, 21);
      case LineIcon.person:
        path
          ..addOval(Rect.fromCircle(center: const Offset(12, 8), radius: 3.7))
          ..moveTo(4.5, 20)
          ..cubicTo(5.1, 16, 8.1, 14, 12, 14)
          ..cubicTo(15.9, 14, 18.9, 16, 19.5, 20);
      case LineIcon.phone:
        path
          ..addRRect(RRect.fromLTRBR(6, 2, 18, 22, const Radius.circular(3)))
          ..moveTo(11, 18.5)
          ..lineTo(13, 18.5);
      case LineIcon.plus:
        path
          ..moveTo(12, 5)
          ..lineTo(12, 19)
          ..moveTo(5, 12)
          ..lineTo(19, 12);
      case LineIcon.chevronForward:
        path
          ..moveTo(10, 7)
          ..lineTo(15, 12)
          ..lineTo(10, 17);
      case LineIcon.key:
        path
          ..addOval(Rect.fromCircle(center: const Offset(8, 15), radius: 4.5))
          ..moveTo(11.3, 11.7)
          ..lineTo(20, 3)
          ..moveTo(16, 7)
          ..lineTo(19, 10);
      case LineIcon.mail:
        path
          ..addRRect(RRect.fromLTRBR(3, 5, 21, 19, const Radius.circular(2.5)))
          ..moveTo(4, 7.5)
          ..lineTo(12, 13.5)
          ..lineTo(20, 7.5);
      case LineIcon.globe:
        path
          ..addOval(Rect.fromCircle(center: const Offset(12, 12), radius: 9))
          ..moveTo(3, 12)
          ..lineTo(21, 12)
          ..moveTo(12, 3)
          ..cubicTo(15, 6, 15, 18, 12, 21)
          ..moveTo(12, 3)
          ..cubicTo(9, 6, 9, 18, 12, 21);
      case LineIcon.bell:
        path
          ..moveTo(6, 16.5)
          ..lineTo(6, 11)
          ..arcToPoint(const Offset(18, 11), radius: const Radius.circular(6))
          ..lineTo(18, 16.5)
          ..lineTo(19.5, 18.5)
          ..lineTo(4.5, 18.5)
          ..close()
          ..moveTo(10, 21)
          ..lineTo(14, 21);
      case LineIcon.check:
        path
          ..moveTo(5, 12.5)
          ..lineTo(9.5, 17)
          ..lineTo(19, 7.5);
      case LineIcon.document:
        path
          ..moveTo(15, 2)
          ..lineTo(6, 2)
          ..arcToPoint(const Offset(4, 4), radius: edge, clockwise: false)
          ..lineTo(4, 20)
          ..arcToPoint(const Offset(6, 22), radius: edge, clockwise: false)
          ..lineTo(18, 22)
          ..arcToPoint(const Offset(20, 20), radius: edge, clockwise: false)
          ..lineTo(20, 7)
          ..close()
          ..moveTo(14, 2)
          ..lineTo(14, 6)
          ..arcToPoint(const Offset(16, 8), radius: edge, clockwise: false)
          ..lineTo(20, 8)
          ..moveTo(10, 9)
          ..lineTo(8, 9)
          ..moveTo(16, 13)
          ..lineTo(8, 13)
          ..moveTo(16, 17)
          ..lineTo(8, 17);
      case LineIcon.tasks:
        path
          ..addRRect(RRect.fromLTRBR(4, 4, 20, 20, const Radius.circular(3.5)))
          ..moveTo(8.3, 12.3)
          ..lineTo(10.8, 14.8)
          ..lineTo(15.8, 9.5);
      case LineIcon.folder:
        path
          ..moveTo(3.5, 7)
          ..arcToPoint(const Offset(5.5, 5), radius: edge)
          ..lineTo(9.5, 5)
          ..lineTo(11.5, 7.5)
          ..lineTo(18.5, 7.5)
          ..arcToPoint(const Offset(20.5, 9.5), radius: edge)
          ..lineTo(20.5, 17)
          ..arcToPoint(const Offset(18.5, 19), radius: edge)
          ..lineTo(5.5, 19)
          ..arcToPoint(const Offset(3.5, 17), radius: edge)
          ..close();
      case LineIcon.paperclip:
        path
          ..moveTo(20, 11.5)
          ..lineTo(11.7, 19.8)
          ..arcToPoint(
            const Offset(4.6, 12.7),
            radius: const Radius.circular(5),
          )
          ..lineTo(13.2, 4.1)
          ..arcToPoint(
            const Offset(17.9, 8.8),
            radius: const Radius.circular(3.3),
          )
          ..lineTo(9.4, 17.3)
          ..arcToPoint(
            const Offset(7.1, 15),
            radius: const Radius.circular(1.6),
          )
          ..lineTo(14.8, 7.3);
      case LineIcon.image:
        path
          ..addRRect(RRect.fromLTRBR(3, 5, 21, 19, const Radius.circular(2.5)))
          ..addOval(Rect.fromCircle(center: const Offset(8.5, 10), radius: 1.5))
          ..moveTo(4, 18)
          ..lineTo(10, 13)
          ..lineTo(13.5, 16)
          ..lineTo(16.5, 13.5)
          ..lineTo(20.5, 17);
      case LineIcon.chevronDown:
        path
          ..moveTo(7, 10)
          ..lineTo(12, 15)
          ..lineTo(17, 10);
      case LineIcon.more:
        for (final x in const [5.5, 12.0, 18.5]) {
          canvas.drawCircle(Offset(x, 12), 1.5, Paint()..color = color);
        }
      case LineIcon.reopen:
        path
          ..moveTo(3, 12)
          ..arcToPoint(
            const Offset(12, 3),
            radius: const Radius.circular(9),
            largeArc: true,
            clockwise: false,
          )
          ..arcToPoint(
            const Offset(5.26, 5.74),
            radius: const Radius.circular(9.75),
          )
          ..lineTo(3, 8)
          ..moveTo(3, 3)
          ..lineTo(3, 8)
          ..lineTo(8, 8);
      case LineIcon.sunrise:
        path
          ..moveTo(12, 3)
          ..lineTo(12, 8)
          ..moveTo(9, 5.5)
          ..lineTo(12, 3)
          ..lineTo(15, 5.5)
          ..moveTo(5.2, 10.2)
          ..lineTo(6.6, 11.6)
          ..moveTo(17.4, 11.6)
          ..lineTo(18.8, 10.2)
          ..moveTo(2, 18)
          ..lineTo(4, 18)
          ..moveTo(20, 18)
          ..lineTo(22, 18)
          ..moveTo(2, 22)
          ..lineTo(22, 22)
          ..moveTo(16, 18)
          ..arcToPoint(
            const Offset(8, 18),
            radius: const Radius.circular(4),
            clockwise: false,
          );
      case LineIcon.undo:
        path
          ..moveTo(9, 14)
          ..lineTo(4, 9)
          ..lineTo(9, 4)
          ..moveTo(4, 9)
          ..lineTo(14.5, 9)
          ..arcToPoint(
            const Offset(14.5, 20),
            radius: const Radius.circular(5.5),
          )
          ..lineTo(11, 20);
      case LineIcon.list:
        path
          ..moveTo(4, 7)
          ..lineTo(20, 7)
          ..moveTo(4, 12)
          ..lineTo(20, 12)
          ..moveTo(4, 17)
          ..lineTo(20, 17);
      case LineIcon.write:
        path
          ..moveTo(12, 4)
          ..lineTo(6.5, 4)
          ..arcToPoint(
            const Offset(4, 6.5),
            radius: const Radius.circular(2.5),
            clockwise: false,
          )
          ..lineTo(4, 17.5)
          ..arcToPoint(
            const Offset(6.5, 20),
            radius: const Radius.circular(2.5),
            clockwise: false,
          )
          ..lineTo(17.5, 20)
          ..arcToPoint(
            const Offset(20, 17.5),
            radius: const Radius.circular(2.5),
            clockwise: false,
          )
          ..lineTo(20, 12)
          ..moveTo(17.6, 3.6)
          ..arcToPoint(
            const Offset(20.4, 6.4),
            radius: const Radius.circular(1.95),
          )
          ..lineTo(12.5, 14.3)
          ..lineTo(9, 15)
          ..lineTo(9.7, 11.5)
          ..close();
      case LineIcon.pencil:
        path
          ..moveTo(4, 20)
          ..lineTo(8, 20)
          ..lineTo(19, 9)
          ..lineTo(15, 5)
          ..lineTo(4, 16)
          ..close()
          ..moveTo(13.5, 6.5)
          ..lineTo(17.5, 10.5);
      case LineIcon.trash:
        path
          ..moveTo(4, 7)
          ..lineTo(20, 7)
          ..moveTo(9, 7)
          ..lineTo(9, 4)
          ..lineTo(15, 4)
          ..lineTo(15, 7)
          ..moveTo(6, 7)
          ..lineTo(7, 20)
          ..lineTo(17, 20)
          ..lineTo(18, 7);
      case LineIcon.archive:
        path
          ..addRect(const Rect.fromLTRB(4, 8, 20, 19))
          ..addRect(const Rect.fromLTRB(3, 4.5, 21, 8))
          ..moveTo(10, 12)
          ..lineTo(14, 12);
      case LineIcon.bulb:
        path
          ..moveTo(9, 18)
          ..lineTo(15, 18)
          ..moveTo(10, 21)
          ..lineTo(14, 21)
          ..moveTo(8.5, 14.5)
          ..arcToPoint(
            const Offset(15.5, 14.5),
            radius: const Radius.circular(5.5),
            largeArc: true,
          )
          ..cubicTo(14.9, 15, 14.6, 15.5, 14.5, 16)
          ..lineTo(9.5, 16)
          ..cubicTo(9.4, 15.5, 9.1, 15, 8.5, 14.5)
          ..close();
    }
    canvas.drawPath(path, line);
  }

  @override
  bool shouldRepaint(_LinePainter old) =>
      old.icon != icon || old.color != color || old.stroke != stroke;
}
