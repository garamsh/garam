import 'dart:math';

import 'package:flutter/material.dart';

import '../host/bot_look.dart';
import '../host/host_port.dart';
import 'measures.dart';
import 'theme.dart';

// The head is a square of the kit's canvas.
const _kitCanvas = 1024.0;
const _headSide = 720.0;
const _headLeft = 152.0;
const _headTop = 40.0;

/// The character kit's layers for [look], from the back.
List<String> botLayers(BotLook look) {
  const kit = 'assets/bot-characters';
  return [
    '$kit/body/body-${look.color.name}.webp',
    if (look.face case final face?) '$kit/parts/face-${face.name}.webp',
    if (look.head case final head?) '$kit/parts/head-${head.name}.webp',
    if (look.tool case final tool?) '$kit/parts/hand-${tool.name}.webp',
  ];
}

/// A bot drawn from the character kit with its state at the corner. The
/// row around it says both, so it has no label of its own.
class BotAvatar extends StatelessWidget {
  const BotAvatar({
    super.key,
    required this.look,
    required this.state,
    required this.size,
    this.headOnly = false,
  });

  final BotLook look;

  /// Draws the head alone, filling the face.
  final bool headOnly;

  /// Null where the screen does not say how the bot is.
  final BotState? state;
  final double size;

  @override
  Widget build(BuildContext context) {
    final pixels = (size * MediaQuery.devicePixelRatioOf(context)).round();
    return SizedBox.square(
      dimension: size,
      child: Stack(
        clipBehavior: Clip.none,
        children: [
          if (headOnly)
            _head(pixels)
          else
            for (final layer in botLayers(look))
              Image.asset(layer, width: size, height: size, cacheWidth: pixels),
          if (state case final state?)
            Positioned(
              right: -StateDotMeasures.outset,
              bottom: -StateDotMeasures.outset,
              child: _StateDot(state),
            ),
        ],
      ),
    );
  }

  /// The kit's canvas scaled so that the head's square fills the face.
  Widget _head(int pixels) {
    final canvas = size * _kitCanvas / _headSide;
    final scale = size / _headSide;
    return ClipRect(
      child: Stack(
        children: [
          for (final layer in botLayers(look))
            Positioned(
              left: -_headLeft * scale,
              top: -_headTop * scale,
              width: canvas,
              height: canvas,
              child: Image.asset(
                layer,
                cacheWidth: (pixels * _kitCanvas / _headSide).round(),
              ),
            ),
        ],
      ),
    );
  }
}

class _StateDot extends StatelessWidget {
  const _StateDot(this.state);

  final BotState state;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    Widget dot(Color color) => Container(
      width: StateDotMeasures.dot,
      height: StateDotMeasures.dot,
      decoration: BoxDecoration(color: color, shape: BoxShape.circle),
    );
    return Container(
      width: StateDotMeasures.side,
      height: StateDotMeasures.side,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: palette.background,
        shape: BoxShape.circle,
      ),
      child: switch (state) {
        BotState.idle => dot(palette.ok),
        BotState.off => dot(palette.input),
        BotState.working => WorkingRing(palette.info),
      },
    );
  }
}

/// A turning half ring, still where the phone asks for less motion.
class WorkingRing extends StatefulWidget {
  const WorkingRing(this.color, {super.key});

  final Color color;

  @override
  State<WorkingRing> createState() => _WorkingRingState();
}

class _WorkingRingState extends State<WorkingRing>
    with SingleTickerProviderStateMixin {
  late final _turn = AnimationController(
    vsync: this,
    duration: StateDotMeasures.turn,
  );

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    MediaQuery.disableAnimationsOf(context) ? _turn.stop() : _turn.repeat();
  }

  @override
  void dispose() {
    _turn.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => RotationTransition(
    turns: _turn,
    child: CustomPaint(
      size: const Size.square(StateDotMeasures.ring),
      painter: _RingPainter(widget.color),
    ),
  );
}

class _RingPainter extends CustomPainter {
  const _RingPainter(this.color);

  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final ring = (Offset.zero & size).deflate(StateDotMeasures.ringWidth / 2);
    final stroke = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = StateDotMeasures.ringWidth
      ..color = color.withValues(alpha: StateDotMeasures.ringTrack);
    canvas.drawArc(ring, 0, 2 * pi, false, stroke);
    canvas.drawArc(ring, -3 * pi / 4, pi, false, stroke..color = color);
  }

  @override
  bool shouldRepaint(_RingPainter old) => old.color != color;
}
