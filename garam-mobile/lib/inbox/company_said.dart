/// What is said of a thing done with an organization's data.
library;

import '../l10n/app_localizations.dart';
import 'inbox_port.dart';

extension CompanySaid on CompanyChange {
  String said(Words words) => switch (this) {
    CompanyChange.exportAsked => words.companyExportAsked,
    CompanyChange.exportDownloaded => words.companyExportDownloaded,
    CompanyChange.exportFailed => words.companyExportFailed,
    CompanyChange.other => words.companyChanged,
  };
}
