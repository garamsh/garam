import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_list_screen.dart';
import 'company_said.dart';
import 'inbox_port.dart';
import 'inbox_sections.dart';
import 'org_heading.dart';
import 'sender_name.dart';

/// What was done with an organization's data: each time, who and when.
/// An owner is led on to the data, which the web alone holds.
class CompanyScreen extends StatefulWidget {
  const CompanyScreen({
    super.key,
    required this.line,
    required this.inbox,
    required this.onOpenData,
    required this.now,
  });

  final InboxLine line;
  final InboxPort inbox;
  final void Function(String org) onOpenData;
  final DateTime Function() now;

  @override
  State<CompanyScreen> createState() => _CompanyScreenState();
}

class _CompanyScreenState extends State<CompanyScreen> {
  late final Future<bool> _owned = switch (widget.line.head.org) {
    final org? => widget.inbox.owns(org),
    null => Future.value(false),
  };

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final InboxLine(:head, :rows) = widget.line;
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            OrgHeading(
              orgName: head.orgName ?? '',
              at: head.at,
              now: widget.now,
              second: words.whyCompany,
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
                  for (final row in rows.reversed)
                    Padding(
                      padding: const EdgeInsets.only(
                        bottom: CompanyMeasures.between,
                      ),
                      child: MergeSemantics(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              row.company.said(words),
                              style: CompanyMeasures.said.style(
                                palette.foreground,
                              ),
                            ),
                            Text(
                              [
                                ?row.from?.called(words),
                                taskTime(row.at, widget.now(), words),
                              ].join(' · '),
                              style: CompanyMeasures.who.style(
                                palette.mutedForeground,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ),
                  FutureBuilder<bool>(
                    future: _owned,
                    builder: (context, owned) => owned.data ?? false
                        ? WideButton(
                            label: words.companyData,
                            onPressed: () => widget.onOpenData(head.org!),
                          )
                        : const SizedBox.shrink(),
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
