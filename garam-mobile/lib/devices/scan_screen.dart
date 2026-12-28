import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../auth/lock_gate.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../l10n/app_localizations.dart';

/// What the camera's view has to say over itself.
sealed class ScanNotice {
  const ScanNotice();
}

/// It sees a code that is none of garam's.
final class OtherCode extends ScanNotice {
  const OtherCode();
}

/// The app may not use the camera.
final class CameraDenied extends ScanNotice {
  const CameraDenied(this.openSettings);

  final VoidCallback openSettings;
}

/// There is no camera, or it does not open.
final class CameraFailed extends ScanNotice {
  const CameraFailed();
}

/// Where the camera's view, below it, says its notice.
class ScanNotices extends InheritedWidget {
  const ScanNotices({super.key, required this.notice, required super.child});

  final ValueNotifier<ScanNotice?> notice;

  static ValueNotifier<ScanNotice?>? of(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<ScanNotices>()?.notice;

  @override
  bool updateShouldNotify(ScanNotices old) => notice != old.notice;
}

/// The person wants to connect by numbers, without the camera.
final class ScanByNumbers {
  const ScanByNumbers();
}

/// The camera, until it reads a code; it answers the first one, or
/// [ScanByNumbers] where [numbers] offers that and it is pressed.
class ScanScreen extends StatefulWidget {
  const ScanScreen({
    super.key,
    required this.scanner,
    required this.aim,
    this.numbers,
  });

  /// The camera's view, which hands on each code it reads.
  final Widget Function(ValueChanged<String> onCode) scanner;
  final String aim;

  /// The words of the way to connect by numbers, where there is one.
  final String? numbers;

  @override
  State<ScanScreen> createState() => _ScanScreenState();
}

class _ScanScreenState extends State<ScanScreen> {
  var _read = false;
  final _notice = ValueNotifier<ScanNotice?>(null);

  @override
  void dispose() {
    _notice.dispose();
    super.dispose();
  }

  // The camera goes on reading while the screen is going away.
  void _code(String code) {
    if (_read || !mounted) return;
    _read = true;
    HapticFeedback.mediumImpact();
    Navigator.of(context).pop(code);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    // Drawn from the screen's edge, over what the system keeps there.
    final under = math.max(
      0.0,
      ScanMeasures.numbersBottom - MediaQuery.paddingOf(context).bottom,
    );
    return Concealed(
      child: AnnotatedRegion<SystemUiOverlayStyle>(
        value: SystemUiOverlayStyle.light,
        child: Scaffold(
          backgroundColor: ScanColours.behind,
          body: ValueListenableBuilder(
            valueListenable: _notice,
            builder: (context, notice, _) => Stack(
              fit: StackFit.expand,
              children: [
                ScanNotices(notice: _notice, child: widget.scanner(_code)),
                if (notice is! CameraDenied && notice is! CameraFailed)
                  const Align(
                    alignment: Alignment.topCenter,
                    child: FractionallySizedBox(
                      // Twice as far down as the frame's middle.
                      heightFactor: 2 * ScanMeasures.frameMiddle,
                      child: Center(
                        child: CustomPaint(
                          size: Size.square(ScanMeasures.frame),
                          painter: _Frame(),
                        ),
                      ),
                    ),
                  ),
                SafeArea(
                  child: Column(
                    children: [
                      Align(
                        alignment: Alignment.centerLeft,
                        child: Padding(
                          padding: const EdgeInsets.only(
                            left: ChatHeaderMeasures.start,
                            top: ScanMeasures.closeTop,
                          ),
                          child: Semantics(
                            container: true,
                            button: true,
                            label: words.close,
                            child: InkResponse(
                              onTap: () => Navigator.of(context).pop(),
                              child: const SizedBox.square(
                                dimension: ChatHeaderMeasures.button,
                                child: Center(
                                  child: Line(
                                    LineIcon.close,
                                    size: ChatHeaderMeasures.icon,
                                    color: ScanColours.ink,
                                  ),
                                ),
                              ),
                            ),
                          ),
                        ),
                      ),
                      const Spacer(),
                      if (notice case CameraDenied(:final openSettings)) ...[
                        Padding(
                          padding: const EdgeInsets.symmetric(
                            horizontal: LinkMeasures.side,
                          ),
                          child: Text(
                            words.scanDenied,
                            textAlign: TextAlign.center,
                            style: ScanMeasures.aim.style(ScanColours.ink),
                          ),
                        ),
                        TextButton(
                          onPressed: openSettings,
                          child: Text(
                            words.scanSettings,
                            style: ScanMeasures.aim.style(ScanColours.ink),
                          ),
                        ),
                        const Spacer(),
                      ] else
                        Padding(
                          padding: EdgeInsets.fromLTRB(
                            LinkMeasures.side,
                            0,
                            LinkMeasures.side,
                            widget.numbers == null
                                ? ScanMeasures.aimBottom
                                : math.max(0, ScanMeasures.aimBottom - under),
                          ),
                          child: Text(
                            switch (notice) {
                              OtherCode() => words.scanOtherCode,
                              CameraFailed() => words.scanFailed,
                              _ => widget.aim,
                            },
                            textAlign: TextAlign.center,
                            style: ScanMeasures.aim.style(ScanColours.ink),
                          ),
                        ),
                      if (widget.numbers case final numbers?)
                        Padding(
                          padding: EdgeInsets.only(bottom: under),
                          child: TextButton(
                            onPressed: () =>
                                Navigator.of(context)
                                    .pop(const ScanByNumbers()),
                            style: TextButton.styleFrom(
                              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                              minimumSize: const Size(
                                0,
                                FormMeasures.linkHeight,
                              ),
                              padding: const EdgeInsets.symmetric(
                                horizontal: ScanMeasures.numbersSide,
                              ),
                            ),
                            // A line of its own: a text's underline would
                            // cross the letters.
                            child: DecoratedBox(
                              decoration: const BoxDecoration(
                                border: Border(
                                  bottom: BorderSide(color: ScanColours.ink),
                                ),
                              ),
                              child: Padding(
                                padding: const EdgeInsets.only(
                                  bottom: ScanMeasures.numbersUnder,
                                ),
                                child: Text(
                                  numbers,
                                  style: ScanMeasures.numbers.style(
                                    ScanColours.ink,
                                  ),
                                ),
                              ),
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// The four corners the code is brought between.
class _Frame extends CustomPainter {
  const _Frame();

  @override
  void paint(Canvas canvas, Size size) {
    const arm = ScanMeasures.corner, round = ScanMeasures.cornerRadius;
    const half = ScanMeasures.cornerWidth / 2;
    final paint = Paint()
      ..color = ScanColours.ink
      ..style = PaintingStyle.stroke
      ..strokeWidth = ScanMeasures.cornerWidth;
    final corner = Path()
      ..moveTo(half, arm)
      ..lineTo(half, round)
      ..arcToPoint(
        const Offset(round, half),
        radius: const Radius.circular(round - half),
      )
      ..lineTo(arm, half);
    for (var turn = 0; turn < 4; turn++) {
      canvas
        ..drawPath(corner, paint)
        ..translate(size.width, 0)
        ..rotate(1.5707963267948966);
    }
  }

  @override
  bool shouldRepaint(_Frame old) => false;
}
