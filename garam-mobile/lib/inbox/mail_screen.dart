import 'package:flutter/material.dart';

import '../cowork/page_blocks.dart';
import '../design/back_arrow.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_list_screen.dart';
import 'inbox_port.dart';

/// A mail an organization sent to every member: read, with no reply. Its
/// words are its sender's, and a link in them opens only when pressed.
class MailScreen extends StatelessWidget {
  const MailScreen({
    super.key,
    required this.mail,
    required this.orgName,
    required this.at,
    required this.now,
    required this.onLink,
  });

  final OrgMail mail;
  final String orgName;
  final DateTime at;
  final DateTime Function() now;
  final void Function(BuildContext, String address) onLink;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _heading(context),
            Expanded(
              child: ListView(
                padding: EdgeInsets.fromLTRB(
                  OrgMailMeasures.side,
                  OrgMailMeasures.top,
                  OrgMailMeasures.side,
                  OrgMailMeasures.bottom + MediaQuery.paddingOf(context).bottom,
                ),
                children: [
                  if (mail.subject.isNotEmpty) ...[
                    Semantics(
                      header: true,
                      child: Text(
                        mail.subject,
                        style: OrgMailMeasures.subject.style(
                          palette.foreground,
                        ),
                      ),
                    ),
                    const SizedBox(height: OrgMailMeasures.bodyTop),
                  ],
                  Builder(
                    builder: (context) => MarkedWords(
                      mail.body,
                      style: OrgMailMeasures.body.style(palette.foreground),
                      onLink: (address) => onLink(context, address),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _heading(BuildContext context) {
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
                    words.mailEveryone,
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
