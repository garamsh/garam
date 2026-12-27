import 'package:flutter/material.dart';

import '../chat/space_mark.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import 'deletion_port.dart';

/// An organization that stands in the way, by its mark and name.
class OrganizationRow extends StatelessWidget {
  const OrganizationRow(this.organization, {super.key});

  final OwnedOrganization organization;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: const BoxConstraints(minHeight: DeletionMeasures.orgRow),
    child: Row(
      spacing: DeletionMeasures.orgGap,
      children: [
        ExcludeSemantics(child: SpaceMark(Organization(organization.name))),
        Expanded(
          child: Text(
            organization.name,
            style: DeletionMeasures.org.style(paletteOf(context).foreground),
          ),
        ),
      ],
    ),
  );
}
