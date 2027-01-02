import 'package:garam_mobile/cowork/cowork_port.dart';

import 'fake_host.dart';

/// The Cowork of the approved drawings. Every page is made up.
class FakeCowork implements CoworkPort {
  @override
  Future<CoworkOrg> org() async =>
      const CoworkOrg(slug: demoMarker, name: '가게');

  @override
  Future<CoworkRecent> recent(CoworkOrg org) async => CoworkRecent(_recent);

  @override
  Future<CoworkShelf> shelf(CoworkOrg org) async =>
      CoworkShelf(pinned: [_tree[0], _tree[3]], tree: _tree);

  @override
  Future<CoworkFiles> files(CoworkOrg org, {String? after}) async =>
      CoworkFiles(_files);

  @override
  Future<CoworkPage> page(CoworkOrg org, String id) async => CoworkPage(
    entry: _entry(
      id,
      _titles[id] ?? '신제품 출시',
      const Duration(minutes: 5),
      editor: '박서연',
    ),
    body: _bodies[id] ?? _body,
    version: _versions[id] ?? 1,
    canEdit: true,
  );

  @override
  Future<CoworkPage> change(
    CoworkOrg org,
    String id, {
    required int version,
    String? title,
    String? body,
  }) async {
    if (version != (_versions[id] ?? 1)) {
      throw const CoworkRefused(CoworkWhy.changed);
    }
    _versions[id] = version + 1;
    if (title != null) _titles[id] = title;
    if (body != null) _bodies[id] = body;
    return page(org, id);
  }

  final _bodies = <String, String>{};
  final _titles = <String, String>{};
  final _versions = <String, int>{};
}

CoworkEntry _entry(
  String id,
  String title,
  Duration ago, {
  CoworkKind kind = CoworkKind.page,
  String? parent,
  String? parentTitle,
  String? editor,
  CoworkFile? file,
}) => CoworkEntry(
  id: id,
  title: title,
  kind: kind,
  changedAt: demoNow.subtract(ago),
  parent: parent,
  parentTitle: parentTitle,
  editor: editor,
  file: file,
);

CoworkEntry _file(
  String name,
  String mediaType,
  int bytes,
  String under,
  Duration ago,
) => _entry(
  '$demoMarker $name',
  name,
  ago,
  kind: CoworkKind.file,
  parentTitle: under,
  file: CoworkFile(name: name, mediaType: mediaType, bytes: bytes),
);

final _files = [
  _file(
    '공급 계약서.pdf',
    'application/pdf',
    1887437,
    '신제품 출시',
    const Duration(hours: 2),
  ),
  _file('매장 앞.jpg', 'image/jpeg', 3355443, '신제품 출시', const Duration(hours: 3)),
  _file(
    '단가표 2027.xlsx',
    'application/vnd.ms-excel',
    49152,
    '4분기 예산',
    const Duration(days: 1),
  ),
  _file('임대 조건 비교.csv', 'text/csv', 12288, '계약서', const Duration(days: 1)),
  _file('송년회 자리표.png', 'image/png', 655360, '회의', const Duration(days: 2)),
  _file('면접 질문.md', 'text/markdown', 6144, '채용', const Duration(days: 4)),
];

CoworkEntry _changed(
  String title,
  Duration ago,
  String editor, {
  String? under,
}) => _entry(
  '$demoMarker $title',
  title,
  ago,
  parentTitle: under,
  editor: editor,
);

final _recent = [
  _changed('신제품 출시', const Duration(minutes: 5), '박서연'),
  _changed('12월 28일 주간 회의', const Duration(minutes: 20), '샘', under: '회의'),
  _changed('개발팀 예산 집행 현황', const Duration(hours: 1), '진', under: '4분기 예산'),
  _changed('단가표 2027.xlsx', const Duration(days: 1), '이지민', under: '4분기 예산'),
  _changed('임대 계약서 초안', const Duration(days: 1), '박서연', under: '계약서'),
  _changed('송년회 준비', const Duration(days: 2), '샘', under: '회의'),
];

CoworkEntry _page(String title, {String? parent, CoworkKind? kind}) => _entry(
  '$demoMarker $title',
  title,
  const Duration(days: 2),
  kind: kind ?? CoworkKind.page,
  parent: parent == null ? null : '$demoMarker $parent',
);

final _tree = [
  _page('신제품 출시'),
  _page('시작하기'),
  _page('12월 28일 주간 회의', parent: '회의'),
  _page('4분기 예산'),
  _page('부서별 예산', parent: '4분기 예산'),
  _page('개발팀 예산 집행 현황', parent: '4분기 예산'),
  _page('계약서', kind: CoworkKind.folder),
  _page('회의', kind: CoworkKind.folder),
  _page('디자인', kind: CoworkKind.folder),
];

const _body = '''
> [!note] 1월 둘째 주에 내는 것이 목표입니다. 바뀐 점은 여기에 바로 적어 주세요.

## 할 일

- [x] 포장 시안 고르기
- [ ] 단가표 확인하기
- [ ] 보도 자료 초안 다듬기
- [ ] 사진 두 장 더 고르기

## 계약서

[공급 계약서.pdf](file:demo)
[단가표 2027.xlsx](file:demo)
''';
