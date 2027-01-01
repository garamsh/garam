import 'package:flutter/material.dart';

import '../cowork/page_blocks.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'inbox_port.dart';
import 'org_heading.dart';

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
            OrgHeading(
              orgName: orgName,
              at: at,
              now: now,
              second: Words.of(context).mailEveryone,
            ),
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
}
