import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/sub_header.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';

/// The licences of what the app holds, by name.
class LicencesScreen extends StatefulWidget {
  const LicencesScreen({super.key});

  @override
  State<LicencesScreen> createState() => _LicencesScreenState();
}

class _LicencesScreenState extends State<LicencesScreen> {
  /// Each name's licences, in the order of the names. Null while read.
  List<MapEntry<String, List<LicenseEntry>>>? _licences;

  @override
  void initState() {
    super.initState();
    _read();
  }

  Future<void> _read() async {
    final named = <String, List<LicenseEntry>>{};
    await for (final entry in LicenseRegistry.licenses) {
      for (final name in entry.packages) {
        (named[name] ??= []).add(entry);
      }
    }
    final sorted = named.entries.toList()
      ..sort((a, b) => a.key.toLowerCase().compareTo(b.key.toLowerCase()));
    if (mounted) setState(() => _licences = sorted);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final licences = _licences;
    return Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SubHeader(words.licences),
            Expanded(
              child: licences == null
                  ? const Center(child: CircularProgressIndicator.adaptive())
                  : ListView.builder(
                      padding: const EdgeInsets.only(
                        top: LicenceMeasures.listTop,
                      ),
                      itemCount: licences.length,
                      itemBuilder: (context, index) {
                        final MapEntry(key: name, value: entries) =
                            licences[index];
                        return _Name(
                          name,
                          onTap: () => Navigator.of(context).push(
                            MaterialPageRoute<void>(
                              builder: (_) => _LicenceScreen(name, entries),
                            ),
                          ),
                        );
                      },
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Name extends StatelessWidget {
  const _Name(this.name, {required this.onTap});

  final String name;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Semantics(
      container: true,
      button: true,
      child: InkWell(
        onTap: onTap,
        child: Container(
          constraints: const BoxConstraints(
            minHeight: SettingsMeasures.actionRow,
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: SettingsMeasures.side,
            vertical: SettingsMeasures.rowPad,
          ),
          child: Row(
            spacing: SettingsMeasures.gap,
            children: [
              Expanded(
                child: Text(
                  name,
                  style: SettingsMeasures.action.style(palette.foreground),
                ),
              ),
              Line(
                LineIcon.chevronForward,
                size: SettingsMeasures.chevron,
                color: palette.mutedForeground,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// One name's licences in words, one after another.
class _LicenceScreen extends StatelessWidget {
  _LicenceScreen(this.name, List<LicenseEntry> entries)
    : paragraphs = [for (final entry in entries) ...entry.paragraphs];

  final String name;
  final List<LicenseParagraph> paragraphs;

  @override
  Widget build(BuildContext context) {
    final style = LicenceMeasures.text.style(paletteOf(context).foreground);
    return Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SubHeader(name),
            Expanded(
              child: ListView.builder(
                padding: const EdgeInsets.fromLTRB(
                  LicenceMeasures.side,
                  LicenceMeasures.top,
                  LicenceMeasures.side,
                  LicenceMeasures.bottom,
                ),
                itemCount: paragraphs.length,
                itemBuilder: (context, index) {
                  final paragraph = paragraphs[index];
                  final centred =
                      paragraph.indent == LicenseParagraph.centeredIndent;
                  return Padding(
                    padding: EdgeInsets.only(
                      left: centred
                          ? 0
                          : paragraph.indent * LicenceMeasures.indent,
                      bottom: LicenceMeasures.paragraph,
                    ),
                    child: Text(
                      paragraph.text,
                      textAlign: centred ? TextAlign.center : TextAlign.start,
                      style: style,
                    ),
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}
