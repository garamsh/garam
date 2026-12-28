import 'package:flutter/foundation.dart';
import 'package:garam_mobile/notices/notices_port.dart';

/// Notifications as a test or a screenshot sets them.
class FakeNotices extends ChangeNotifier implements NoticesPort {
  FakeNotices({
    this.state = Notices.off,
    this.due = false,
    this.prompts = false,
  });

  @override
  Notices? state;
  @override
  bool due;
  @override
  bool prompts;

  /// What was asked of it, in order.
  final did = <String>[];

  void change({Notices? state, bool? due}) {
    this.state = state ?? this.state;
    this.due = due ?? this.due;
    notifyListeners();
  }

  @override
  Future<void> turn(bool on) async {
    did.add(on ? 'on' : 'off');
    change(state: on ? Notices.on : Notices.off, due: false);
  }

  @override
  Future<void> openSettings() async => did.add('settings');

  @override
  Future<void> refresh() async => did.add('refresh');
}
