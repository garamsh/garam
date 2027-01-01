import 'package:flutter/material.dart';

import '../design/back_arrow.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_list_screen.dart';

/// The head of a screen of what an organization itself sent or says:
/// its mark, its name, when, and [second] under them.
class OrgHeading extends StatelessWidget {
  const OrgHeading({
    super.key,
    required this.orgName,
    required this.at,
    required this.now,
    required this.second,
  });

  final String orgName;
  final DateTime at;
  final DateTime Function() now;
  final String second;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final scaler = MediaQuery.textScalerOf(context)
        .clamp(maxScaleFactor: ChatHeaderMeasures.maxTextScale);
    return Container(
      constraints: const BoxConstraints(
        minHeight: ChatHeaderMeasures.minHeight,
      ),
      padding: const EdgeInsets.only(
        left: ChatHeaderMeasures.start,
        right: ChatHeaderMeasures.end,
      ),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: palette.border)),
      ),
      child: Row(
        children: [
          const BackArrow(),
          ExcludeSemantics(
            child: Container(
              width: OrgMailMeasures.mark,
              height: OrgMailMeasures.mark,
              alignment: Alignment.center,
              decoration: BoxDecoration(
                color: palette.brand,
                borderRadius: BorderRadius.circular(OrgMailMeasures.markRadius),
              ),
              child: Text(
                orgName.characters.take(1).toString(),
                textScaler: TextScaler.noScaling,
                style: OrgMailMeasures.markLetter.style(
                  palette.brandForeground,
                ),
              ),
            ),
          ),
          const SizedBox(width: ChatHeaderMeasures.faceGap),
          Expanded(
            child: MergeSemantics(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text.rich(
                    TextSpan(
                      text: orgName,
                      children: [
                        const WidgetSpan(
                          child: SizedBox(width: QuestionMeasures.timeGap),
                        ),
                        TextSpan(
                          text: taskTime(at, now(), words),
                          style: QuestionMeasures.time.style(muted),
                        ),
                      ],
                    ),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    textScaler: scaler,
                    style: ChatHeaderMeasures.name.style(palette.foreground),
                  ),
                  Text(
                    second,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    textScaler: scaler,
                    style: ChatHeaderMeasures.second.style(muted),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
