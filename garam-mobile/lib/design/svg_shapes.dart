/// The SVG elements Lucide draws its icons with, holding its own
/// numbers.
library;

import 'dart:ui';

import 'package:path_parsing/path_parsing.dart';

sealed class SvgShape {
  const SvgShape({this.filled = false});

  /// Filled with the stroke's colour as well as stroked.
  final bool filled;

  /// Adds the element's outline to [path].
  void addTo(Path path);
}

final class SvgPath extends SvgShape {
  const SvgPath(this.d);

  final String d;

  @override
  void addTo(Path path) => writeSvgPathDataToPath(d, _Onto(path));
}

final class SvgCircle extends SvgShape {
  const SvgCircle(this.cx, this.cy, this.r, {super.filled});

  final double cx;
  final double cy;
  final double r;

  @override
  void addTo(Path path) =>
      path.addOval(Rect.fromCircle(center: Offset(cx, cy), radius: r));
}

final class SvgLine extends SvgShape {
  const SvgLine(this.x1, this.y1, this.x2, this.y2);

  final double x1;
  final double y1;
  final double x2;
  final double y2;

  @override
  void addTo(Path path) => path
    ..moveTo(x1, y1)
    ..lineTo(x2, y2);
}

final class SvgRect extends SvgShape {
  const SvgRect(this.x, this.y, this.width, this.height, this.rx, this.ry);

  final double x;
  final double y;
  final double width;
  final double height;
  final double rx;
  final double ry;

  @override
  void addTo(Path path) => path.addRRect(
    RRect.fromRectXY(Rect.fromLTWH(x, y, width, height), rx, ry),
  );
}

class _Onto implements PathProxy {
  const _Onto(this.path);

  final Path path;

  @override
  void moveTo(double x, double y) => path.moveTo(x, y);

  @override
  void lineTo(double x, double y) => path.lineTo(x, y);

  @override
  void cubicTo(
    double x1,
    double y1,
    double x2,
    double y2,
    double x3,
    double y3,
  ) => path.cubicTo(x1, y1, x2, y2, x3, y3);

  @override
  void close() => path.close();
}
