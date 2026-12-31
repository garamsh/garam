import 'host_port.dart';

/// The port of a phone that no PC has approved, which is every phone
/// until linking is built.
class UnlinkedHost implements HostPort {
  const UnlinkedHost();

  @override
  Stream<ChatList> watchChats() => Stream.value(const NoHost());

  @override
  Stream<Chat> watchChat(String chatId) => const Stream.empty();

  @override
  Stream<List<WorkStep>> watchSteps(String chatId, String workId) =>
      const Stream.empty();

  @override
  Future<void> send(String chatId, String text) => _noPc();

  @override
  Future<void> takeBack(String chatId, String wordsId) => _noPc();

  @override
  Future<void> sendAgain(String chatId, String wordsId) => _noPc();

  @override
  Stream<Home> watchHome() => Stream.value(const NoHomeHost());

  @override
  Future<void> answer(String cardId, String digest, String pick) => _noPc();

  @override
  Future<void> takeBackAnswer(String cardId) => _noPc();

  @override
  Future<void> loadOlder(String chatId) => _noPc();

  @override
  Future<void> loadRest(String chatId, String entryId) => _noPc();

  @override
  Future<SendValue> openSend(String cardId) =>
      Future.error(StateError('no PC is linked'));

  @override
  Future<void> answerSend(
    SendValue value,
    SendButton button, {
    required bool Function() stands,
  }) => _noPc();

  Future<void> _noPc() => Future.error(StateError('no PC is linked'));
}
