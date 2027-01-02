/// Cowork read and changed through garam's API as the person signed in.
/// No PC takes part.
library;

import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';

import 'cowork_port.dart';

/// One call of the API as the person signed in, as `Account.callApi`
/// answers it.
typedef CoworkCall = Future<(int, Map<String, Object?>)> Function(
  String method,
  String path, [
  Object? body,
]);

/// The most pages garam answers as one tree. A tree this long may not be
/// all of them.
const coworkTreeBound = 2000;

/// The `reason` of garam-server's 409 for a change that met another's at
/// one place, or wrote a title over an older version.
const _conflict = 'document.conflict';

/// The `reason` of its 400 for a change that would change nothing, as
/// one sent again whose answer was lost.
const _noChange = 'document.no_change';

/// How many files or recent pages are asked for at once.
const coworkPageSize = 50;

class GaramCowork implements CoworkPort {
  const GaramCowork(this._call);

  final CoworkCall _call;

  @override
  Future<CoworkOrg> org() async {
    final orgs = <CoworkOrg>[];
    String? token;
    do {
      final body = await _get(
        Uri(
          path: '/v1/orgs',
          queryParameters: token == null ? null : {'pageToken': token},
        ),
      );
      for (final each in _list(body, 'organizations')) {
        if (each case {'grn': final String grn, 'name': final String name}) {
          orgs.add(CoworkOrg(slug: grn.split('/').last, name: name));
        }
      }
      token = _token(body);
    } while (token != null);
    if (orgs.isEmpty) throw const CoworkRefused(CoworkWhy.noOrg);
    orgs.sort((a, b) {
      final byName = a.name.compareTo(b.name);
      return byName != 0 ? byName : a.slug.compareTo(b.slug);
    });
    return orgs.first;
  }

  @override
  Future<CoworkRecent> recent(CoworkOrg org) async {
    final names = _names(org);
    final body = await _get(
      _of(org, ['pages'], {'recent': 'true', 'pageSize': '$coworkPageSize'}),
    );
    final who = await names;
    return CoworkRecent(_entries(body, who), partial: body['partial'] == true);
  }

  @override
  Future<CoworkShelf> shelf(CoworkOrg org) async {
    final pinned = _get(_of(org, ['pinned-pages']));
    final tree = _get(
      _of(org, ['page-tree'], {'withoutTasks': 'true', 'withoutFiles': 'true'}),
    );
    // Both are waited for, so neither fails unheard.
    final [first, second] = await Future.wait([pinned, tree]);
    return CoworkShelf(
      pinned: _entries(first, const {}),
      tree: _entries(second, const {}),
      partial: _list(second, 'pages').length >= coworkTreeBound,
    );
  }

  @override
  Future<CoworkFiles> files(CoworkOrg org, {String? after}) async {
    final body = await _get(
      _of(
        org,
        ['pages'],
        {'files': 'true', 'pageSize': '$coworkPageSize', 'pageToken': ?after},
      ),
    );
    return CoworkFiles(_entries(body, const {}), next: _token(body));
  }

  @override
  Future<CoworkPage> page(CoworkOrg org, String id) async {
    final names = _names(org);
    final body = await _get(_of(org, ['pages', id]));
    return _page(body, await names);
  }

  @override
  Future<CoworkPage> change(
    CoworkOrg org,
    String id, {
    required int version,
    String? title,
    String? body,
  }) async {
    final (status, answer) = await _send('PATCH', _of(org, ['pages', id]), {
      'version': version,
      'title': ?title,
      'body': ?body,
    });
    if (status == HttpStatus.ok) return _page(answer, await _names(org));
    throw CoworkRefused(switch (status) {
      // Both are answered by reading the page again. Another 409 says the
      // page cannot take this.
      HttpStatus.conflict when answer['reason'] == _conflict =>
        CoworkWhy.changed,
      HttpStatus.badRequest when answer['reason'] == _noChange =>
        CoworkWhy.changed,
      HttpStatus.conflict ||
      HttpStatus.badRequest ||
      HttpStatus.requestEntityTooLarge => CoworkWhy.refused,
      HttpStatus.forbidden when answer['reason'] == 'service.off' =>
        CoworkWhy.off,
      HttpStatus.forbidden => CoworkWhy.denied,
      HttpStatus.notFound => CoworkWhy.gone,
      _ => CoworkWhy.failed,
    });
  }

  static CoworkPage _page(
    Map<String, Object?> body,
    Map<String, String> names,
  ) {
    if (body['trashedAt'] != null) throw const CoworkRefused(CoworkWhy.gone);
    final entry = _entry(body, names);
    if (entry == null) throw const CoworkRefused(CoworkWhy.failed);
    final version = switch (body['version']) {
      final int version => version,
      _ => 0,
    };
    final mayWrite = switch (body['access']) {
      {'role': 'edit' || 'manage'} => true,
      _ => false,
    };
    return CoworkPage(
      entry: entry,
      body: switch (body['body']) {
        final String text => text,
        _ => '',
      },
      version: version,
      canEdit:
          mayWrite &&
          version > 0 &&
          entry.kind == CoworkKind.page &&
          body['reserved'] == null,
    );
  }

  Uri _of(CoworkOrg org, List<String> rest, [Map<String, String>? query]) =>
      Uri(
        pathSegments: ['', 'v1', 'orgs', org.slug, 'cowork', ...rest],
        queryParameters: query,
      );

  Future<Map<String, Object?>> _get(Uri path) async {
    final (status, body) = await _send('GET', path);
    if (status == HttpStatus.ok) return body;
    throw CoworkRefused(switch (status) {
      HttpStatus.forbidden when body['reason'] == 'service.off' =>
        CoworkWhy.off,
      HttpStatus.forbidden || HttpStatus.notFound => CoworkWhy.gone,
      _ => CoworkWhy.failed,
    });
  }

  Future<(int, Map<String, Object?>)> _send(
    String method,
    Uri path, [
    Object? body,
  ]) async {
    try {
      return await _call(method, '$path', body);
    } on Exception catch (error) {
      // The type alone: an error's words may hold what was asked for.
      debugPrint('cowork unanswered: ${error.runtimeType}');
      throw CoworkRefused(
        error is IOException || error is TimeoutException
            ? CoworkWhy.offline
            : CoworkWhy.failed,
      );
    }
  }

  /// The names by GRN of the members and bots. A name that cannot be read
  /// is left out: the page is read without it.
  Future<Map<String, String>> _names(CoworkOrg org) async {
    Future<List<Object?>> read(String of, String key) async {
      try {
        final body = await _get(
          Uri(pathSegments: ['', 'v1', 'orgs', org.slug, of]),
        );
        return _list(body, key);
      } on CoworkRefused {
        return const [];
      }
    }

    final [members, bots] = await Future.wait([
      read('members', 'items'),
      read('registered-bots', 'bots'),
    ]);
    return {
      for (final each in members)
        if (each case {
          'userGrn': final String grn,
          'nickname': final String name,
        })
          grn: name,
      for (final each in bots)
        if (each case {'grn': final String grn, 'name': final String name})
          grn: name,
    };
  }

  static List<Object?> _list(Map<String, Object?> body, String key) =>
      switch (body[key]) {
        final List<Object?> list => list,
        _ => throw const CoworkRefused(CoworkWhy.failed),
      };

  static String? _token(Map<String, Object?> body) =>
      switch (body['nextPageToken']) {
        final String token when token.isNotEmpty => token,
        _ => null,
      };

  static String? _text(Object? value) => switch (value) {
    final String text => text,
    _ => null,
  };

  /// The pages of a list, without the bots' memory and what is under it.
  static List<CoworkEntry> _entries(
    Map<String, Object?> body,
    Map<String, String> names,
  ) {
    final hidden = <String>{};
    final entries = <CoworkEntry>[];
    for (final each in _list(body, 'pages')) {
      if (each is! Map<String, Object?>) continue;
      final entry = _entry(each, names);
      if (entry == null) continue;
      if (each['reserved'] == 'memory' || hidden.contains(entry.parent)) {
        hidden.add(entry.id);
        continue;
      }
      entries.add(entry);
    }
    return entries;
  }

  static CoworkEntry? _entry(
    Map<String, Object?> json,
    Map<String, String> names,
  ) {
    final id = json['id'];
    final title = json['title'];
    final changed = switch (json['changedAt']) {
      final String at => DateTime.tryParse(at)?.toLocal(),
      _ => null,
    };
    if (id is! String || title is! String || changed == null) return null;
    final sheet = json['sheet'];
    final folder =
        sheet is Map && (sheet['folder'] == true || sheet['drawer'] == true);
    final file = switch (json['file']) {
      {'mediaType': final String type, 'bytes': final int bytes} &&
          final file =>
        CoworkFile(
          name: switch (file['name']) {
            final String name when name.isNotEmpty => name,
            _ => title,
          },
          mediaType: type,
          bytes: bytes,
        ),
      _ => null,
    };
    return CoworkEntry(
      id: id,
      title: title,
      kind: switch (json['kind']) {
        'file' => CoworkKind.file,
        'canvas' => CoworkKind.canvas,
        'chat_room' => CoworkKind.room,
        _ => folder ? CoworkKind.folder : CoworkKind.page,
      },
      changedAt: changed,
      parent: _text(json['parent']),
      parentTitle: _text(json['parentTitle']),
      editor: names[json['editor']],
      file: file,
    );
  }
}
