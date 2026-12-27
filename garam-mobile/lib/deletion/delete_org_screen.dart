import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'deletion_page.dart';
import 'deletion_port.dart';
import 'organization_row.dart';

/// The organizations to hand over or delete first. The web does both.
class DeleteOrgScreen extends StatelessWidget {
  const DeleteOrgScreen({
    super.key,
    required this.port,
    required this.nickname,
    required this.organizations,
  });

  final DeletionPort port;
  final String nickname;
  final List<OwnedOrganization> organizations;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    Widget button(
      String label,
      String named,
      String slug,
      OrganizationPage page,
    ) => Expanded(
      child: Semantics(
        container: true,
        button: true,
        label: named,
        onTap: () => port.openOrganization(slug, page),
        excludeSemantics: true,
        child: WideButton(
          label: label,
          onPressed: () => port.openOrganization(slug, page),
        ),
      ),
    );
    return DeletionPage(
      title: words.deleteAccount,
      actions: [
        WideButton(
          label: words.cancel,
          onPressed: () => Navigator.of(context).maybePop(),
        ),
      ],
      children: [
        Padding(
          padding: const EdgeInsets.only(top: DeletionMeasures.lineGap),
          child: Text(
            words.deletionAccount(nickname),
            style: DeletionMeasures.account.style(
              paletteOf(context).foreground,
            ),
          ),
        ),
        DeletionLine(words.deletionFirst),
        for (final each in organizations) ...[
          const SizedBox(height: DeletionMeasures.orgTop),
          OrganizationRow(each),
          const SizedBox(height: DeletionMeasures.orgButtonsTop),
          Row(
            spacing: DeletionMeasures.buttonGap,
            children: [
              button(
                words.handOver,
                words.handOverOrg(each.name),
                each.slug,
                OrganizationPage.members,
              ),
              button(
                words.deleteOrg,
                words.deleteOrgNamed(each.name),
                each.slug,
                OrganizationPage.settings,
              ),
            ],
          ),
        ],
      ],
    );
  }
}
