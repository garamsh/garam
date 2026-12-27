import 'package:flutter/material.dart';
import 'package:qr/qr.dart';

import '../design/measures.dart';
import '../design/theme.dart';

/// [code] as a QR code, black on white in either theme so that a camera
/// reads it.
class QrCard extends StatefulWidget {
  const QrCard({super.key, required this.code, required this.label});

  final String code;

  /// What a screen reader says in its place.
  final String label;

  @override
  State<QrCard> createState() => _QrCardState();
}

class _QrCardState extends State<QrCard> {
  late final _modules = QrImage(
    QrCode(payload: QrPayload.fromString(widget.code)),
  );

  @override
  Widget build(BuildContext context) => Semantics(
    image: true,
    label: widget.label,
    child: Container(
      width: QrMeasures.card,
      height: QrMeasures.card,
      padding: const EdgeInsets.all(QrMeasures.pad),
      decoration: BoxDecoration(
        color: QrMeasures.paper,
        border: Border.all(color: paletteOf(context).border),
        borderRadius: BorderRadius.circular(QrMeasures.radius),
      ),
      child: CustomPaint(painter: _Modules(_modules)),
    ),
  );
}

class _Modules extends CustomPainter {
  const _Modules(this.image);

  final QrImage image;

  @override
  void paint(Canvas canvas, Size size) {
    final side = size.shortestSide / image.moduleCount;
    final ink = Paint()
      ..color = QrMeasures.ink
      // Neighbours meet without a seam of the paper between them.
      ..isAntiAlias = false;
    for (var row = 0; row < image.moduleCount; row++) {
      for (var column = 0; column < image.moduleCount; column++) {
        if (image.isDark(row, column)) {
          canvas.drawRect(
            Rect.fromLTWH(column * side, row * side, side, side),
            ink,
          );
        }
      }
    }
  }

  @override
  bool shouldRepaint(_Modules old) => old.image != image;
}
