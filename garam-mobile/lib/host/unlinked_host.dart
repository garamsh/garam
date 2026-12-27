import 'host_port.dart';

/// The port of a phone that no PC has approved, which is every phone
/// until linking is built.
class UnlinkedHost implements HostPort {
  const UnlinkedHost();

  @override
  Stream<ChatList> watchChats() => Stream.value(const NoHost());
}
