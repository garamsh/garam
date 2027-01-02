import type { Word } from "../messages.en";

// The words that name what keeps a secret, on the systems whose keeper is
// not the Secret Service keyring the app's table speaks of: the keychain
// on a Mac, and Windows' own lock on the file, which is never locked
// against its owner.
export type OsWords = Partial<Record<Word, string>>;

export const OS_WORDS: Record<
  "darwin" | "windows",
  Record<"en" | "ko", OsWords>
> = {
  darwin: {
    en: {
      "secrets.noKeyring":
        "This Mac’s keychain can’t be reached, so a secret can’t be kept. Try again.",
      "secrets.locked":
        "The keychain is locked. Unlock it when your Mac asks, then try again.",
      "secrets.refused": "The keychain refused: {detail}",
      "secrets.gatewayRefused":
        "Kept in the keychain, but the egress gateway did not take the change: {detail}. garam tries again when it next starts.",
      "secrets.removeWarn":
        "Remove {name}? Every bot loses it, and its value leaves the keychain.",
      "secrets.kept": "Kept in this Mac’s keychain. Bots never see a value.",
      "connectors.noKeyring":
        "This Mac’s keychain can’t be reached, so a connector’s token can’t be kept. Try again.",
      "connectors.signInAgain":
        "Its server refused the token, or the keychain no longer holds it. Remove the connector and add it again with a token the server accepts.",
      "connectors.removeWarn":
        "Remove {name}? Every bot loses it, and its token leaves the keychain.",
      "connectors.refusedToken":
        "{name} refused its token, or the keychain no longer holds it. Sign in again: the bots given it keep it.",
      "connectors.tokenKept":
        "Kept in your Mac’s keychain, sent only to this server.",
      "error.remote_keyring_locked":
        "The keychain is locked. Unlock it and try again.",
      "error.remote_no_keyring": "There is no keychain to keep the keys in.",
      "error.remote_keyring_refused": "The keychain refused.",
      "remote.newListPassword":
        "Continuing asks for Touch ID or your Mac’s login password.",
      "error.remote_cannot_confirm":
        "This Mac can’t ask for your password. Set a login password first.",
      "error.remote_not_asked":
        "Touch ID or your password could not be asked for, or was not accepted.",
      "error.secret.no_keyring":
        "This Mac’s keychain can’t be reached, and a secret is kept only with it.",
      "error.secret.keyring_locked": "The keychain is locked.",
      "error.secret.keyring_refused": "The keychain refused.",
      "error.connector.no_keyring":
        "This Mac’s keychain can’t be reached, and a connector is kept only with it.",
      "error.connector.keyring_locked": "The keychain is locked.",
      "error.connector.keyring_refused": "The keychain refused.",
      "error.cowork.locked": "Unlock this Mac’s keychain to use your Cowork.",
      "error.cowork.key_lost":
        "The keychain no longer holds the key, so your Cowork stays sealed.",
      "cowork.unlock": "Unlock keychain",
      "cowork.stillLocked": "The keychain did not open. Try again.",
    },
    ko: {
      "secrets.noKeyring":
        "이 Mac의 키체인을 쓸 수 없어 비밀 값을 보관할 수 없습니다. 다시 시도해 주세요.",
      "secrets.locked":
        "키체인이 잠겨 있습니다. Mac이 요청하면 잠금을 해제한 뒤 다시 시도해 주세요.",
      "secrets.refused": "키체인이 거부했습니다: {detail}",
      "secrets.gatewayRefused":
        "키체인에는 보관했지만 출구 게이트웨이가 변경을 받지 않았습니다: {detail}. garam이 다음에 시작할 때 다시 시도합니다.",
      "secrets.removeWarn":
        "{name}을(를) 삭제할까요? 모든 봇이 이 값을 잃고, 값은 키체인에서 지워집니다.",
      "secrets.kept": "이 Mac의 키체인에 보관합니다. 봇은 값을 보지 못합니다.",
      "connectors.noKeyring":
        "이 Mac의 키체인을 쓸 수 없어 커넥터의 토큰을 보관할 수 없습니다. 다시 시도해 주세요.",
      "connectors.signInAgain":
        "서버가 토큰을 거부했거나 키체인에 더 이상 토큰이 없습니다. 커넥터를 삭제하고 서버가 받아들이는 토큰으로 다시 추가해 주세요.",
      "connectors.removeWarn":
        "{name}을(를) 삭제할까요? 모든 봇이 이 커넥터를 잃고, 토큰은 키체인에서 지워집니다.",
      "connectors.refusedToken":
        "{name}이(가) 토큰을 거부했거나 키체인에 더 이상 토큰이 없습니다. 다시 로그인해 주세요. 이 커넥터를 받은 봇은 계속 사용할 수 있습니다.",
      "connectors.tokenKept":
        "이 Mac의 키체인에 보관되며 이 서버로만 전송됩니다.",
      "error.remote_keyring_locked":
        "키체인이 잠겨 있습니다. 잠금을 풀고 다시 해 주세요.",
      "error.remote_no_keyring": "열쇠를 맡길 키체인이 없습니다.",
      "error.remote_keyring_refused": "키체인이 거절했습니다.",
      "remote.newListPassword":
        "계속하면 Touch ID나 Mac의 로그인 암호를 묻습니다.",
      "error.remote_cannot_confirm":
        "이 Mac에서는 암호를 물을 수 없습니다. 로그인 암호를 먼저 설정해 주세요.",
      "error.remote_not_asked":
        "Touch ID나 암호를 물을 수 없었거나 확인되지 않았습니다.",
      "error.secret.no_keyring":
        "이 Mac의 키체인을 쓸 수 없습니다. 비밀 값은 키체인이 있어야 보관됩니다.",
      "error.secret.keyring_locked": "키체인이 잠겨 있습니다.",
      "error.secret.keyring_refused": "키체인이 거부했습니다.",
      "error.connector.no_keyring":
        "이 Mac의 키체인을 쓸 수 없습니다. 커넥터는 키체인이 있어야 보관됩니다.",
      "error.connector.keyring_locked": "키체인이 잠겨 있습니다.",
      "error.connector.keyring_refused": "키체인이 거부했습니다.",
      "error.cowork.locked":
        "Cowork를 쓰려면 이 Mac의 키체인 잠금을 풀어야 합니다.",
      "error.cowork.key_lost":
        "키체인에 열쇠가 없어 Cowork가 봉인된 채로 남아 있습니다.",
      "cowork.unlock": "키체인 잠금 해제",
      "cowork.stillLocked": "키체인이 열리지 않았습니다. 다시 눌러 주세요.",
    },
  },
  windows: {
    en: {
      "secrets.noKeyring":
        "Windows can’t lock a secret here, so it can’t be kept. Try again.",
      "secrets.locked": "Windows didn’t open the secret. Try again.",
      "secrets.refused": "Windows refused: {detail}",
      "secrets.gatewayRefused":
        "Kept on this PC, but the egress gateway did not take the change: {detail}. garam tries again when it next starts.",
      "secrets.removeWarn":
        "Remove {name}? Every bot loses it, and its value is erased from this PC.",
      "secrets.kept":
        "Kept on this PC, locked by Windows. Bots never see a value.",
      "connectors.noKeyring":
        "Windows can’t lock a connector’s token here, so it can’t be kept. Try again.",
      "connectors.signInAgain":
        "Its server refused the token, or this PC no longer holds it. Remove the connector and add it again with a token the server accepts.",
      "connectors.removeWarn":
        "Remove {name}? Every bot loses it, and its token is erased from this PC.",
      "connectors.refusedToken":
        "{name} refused its token, or this PC no longer holds it. Sign in again: the bots given it keep it.",
      "connectors.tokenKept":
        "Kept on this PC, locked by Windows, and sent only to this server.",
      "error.remote_keyring_locked": "Windows didn’t open the keys. Try again.",
      "error.remote_no_keyring": "Windows can’t lock the keys here.",
      "error.remote_keyring_refused": "Windows refused to open the keys.",
      "error.secret.no_keyring":
        "Windows can’t lock a secret here, and a secret is kept only locked.",
      "error.secret.keyring_locked": "Windows didn’t open the secret.",
      "error.secret.keyring_refused": "Windows refused the secret.",
      "error.connector.no_keyring":
        "Windows can’t lock a token here, and a connector is kept only locked.",
      "error.connector.keyring_locked": "Windows didn’t open the token.",
      "error.connector.keyring_refused": "Windows refused the token.",
      "error.cowork.locked": "Windows didn’t open your Cowork’s key.",
      "error.cowork.key_lost":
        "This PC no longer holds the key, so your Cowork stays sealed.",
      "cowork.unlock": "Try again",
      "cowork.stillLocked": "The key did not open. Try again.",
    },
    ko: {
      "secrets.noKeyring":
        "Windows가 비밀 값을 잠글 수 없어 보관할 수 없습니다. 다시 시도해 주세요.",
      "secrets.locked":
        "Windows가 비밀 값을 열지 못했습니다. 다시 시도해 주세요.",
      "secrets.refused": "Windows가 거부했습니다: {detail}",
      "secrets.gatewayRefused":
        "이 PC에는 보관했지만 출구 게이트웨이가 변경을 받지 않았습니다: {detail}. garam이 다음에 시작할 때 다시 시도합니다.",
      "secrets.removeWarn":
        "{name}을(를) 삭제할까요? 모든 봇이 이 값을 잃고, 값은 이 PC에서 지워집니다.",
      "secrets.kept":
        "Windows가 잠가 이 PC에 보관합니다. 봇은 값을 보지 못합니다.",
      "connectors.noKeyring":
        "Windows가 커넥터의 토큰을 잠글 수 없어 보관할 수 없습니다. 다시 시도해 주세요.",
      "connectors.signInAgain":
        "서버가 토큰을 거부했거나 이 PC에 더 이상 토큰이 없습니다. 커넥터를 삭제하고 서버가 받아들이는 토큰으로 다시 추가해 주세요.",
      "connectors.removeWarn":
        "{name}을(를) 삭제할까요? 모든 봇이 이 커넥터를 잃고, 토큰은 이 PC에서 지워집니다.",
      "connectors.refusedToken":
        "{name}이(가) 토큰을 거부했거나 이 PC에 더 이상 토큰이 없습니다. 다시 로그인해 주세요. 이 커넥터를 받은 봇은 계속 사용할 수 있습니다.",
      "connectors.tokenKept":
        "Windows가 잠가 이 PC에 보관하며 이 서버로만 전송합니다.",
      "error.remote_keyring_locked":
        "Windows가 열쇠를 열지 못했습니다. 다시 해 주세요.",
      "error.remote_no_keyring": "Windows가 열쇠를 잠글 수 없습니다.",
      "error.remote_keyring_refused": "Windows가 열쇠 열기를 거절했습니다.",
      "error.secret.no_keyring":
        "Windows가 비밀 값을 잠글 수 없습니다. 비밀 값은 잠가야 보관됩니다.",
      "error.secret.keyring_locked": "Windows가 비밀 값을 열지 못했습니다.",
      "error.secret.keyring_refused": "Windows가 비밀 값을 거부했습니다.",
      "error.connector.no_keyring":
        "Windows가 토큰을 잠글 수 없습니다. 커넥터는 토큰을 잠가야 보관됩니다.",
      "error.connector.keyring_locked": "Windows가 토큰을 열지 못했습니다.",
      "error.connector.keyring_refused": "Windows가 토큰을 거부했습니다.",
      "error.cowork.locked": "Windows가 Cowork의 열쇠를 열지 못했습니다.",
      "error.cowork.key_lost":
        "이 PC에 열쇠가 없어 Cowork가 봉인된 채로 남아 있습니다.",
      "cowork.unlock": "다시 시도",
      "cowork.stillLocked": "열쇠가 열리지 않았습니다. 다시 눌러 주세요.",
    },
  },
};
