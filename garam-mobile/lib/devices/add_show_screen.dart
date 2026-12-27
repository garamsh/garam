import 'dart:async';

import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'devices_port.dart';
import 'link_page.dart';
import 'qr_card.dart';

/// The code a new phone scans, and how long it still holds. It answers the
/// [AddAsk] of the phone that scanned it, the exception that ended the
/// approval, or null where the person turned back.
class AddShowScreen extends StatefulWidget {
  const AddShowScreen({super.key, required this.show});

  final AddShow show;

  @override
  State<AddShowScreen> createState() => _AddShowScreenState();
}

class _AddShowScreenState extends State<AddShowScreen> {
  Timer? _tick;
  Duration? _left;

  @override
  void initState() {
    super.initState();
    unawaited(_wait());
    unawaited(_count());
    _tick = Timer.periodic(const Duration(seconds: 1), (_) => _count());
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  Future<void> _count() async {
    final left = await widget.show.left();
    if (mounted) setState(() => _left = left);
  }

  Future<void> _wait() async {
    Object answer;
    try {
      answer = await widget.show.scanned();
    } on Exception catch (error) {
      answer = error;
    }
    if (!mounted || !(ModalRoute.of(context)?.isCurrent ?? false)) return;
    Navigator.of(context).pop(answer);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final muted = paletteOf(context).mutedForeground;
    return LinkPage(
      middle: const SizedBox.shrink(),
      title: words.showTitle,
      lines: [words.showHow],
      below: [
        Padding(
          padding: const EdgeInsets.only(
            top: QrMeasures.top,
            // The card keeps its own room over the line under it.
            bottom: QrMeasures.bottom + LinkMeasures.lineTop,
          ),
          child: QrCard(code: widget.show.code, label: words.showCode),
        ),
        if (_left case final left?)
          Text(
            left.inMinutes > 0
                ? words.leftMinutes(left.inMinutes, left.inSeconds % 60)
                : words.leftSeconds(left.inSeconds),
            textAlign: TextAlign.center,
            style: LinkMeasures.line.style(muted),
          ),
      ],
      foot: [
        WideButton(
          label: words.cancel,
          onPressed: () => Navigator.of(context).pop(),
        ),
      ],
    );
  }
}
