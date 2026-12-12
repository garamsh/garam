import type { shellEn } from "./messages.shell.en";

// 화면을 둘러싼 창의 말입니다. messages.ko.ts에서 `ko`에 합칩니다.
export const shellKo: Record<keyof typeof shellEn, string> = {
  "shell.readSignInFailed": "로그인 상태를 읽지 못했습니다: {reason}",
  "shell.readPersonFailed": "로그인한 사용자를 읽지 못했습니다: {reason}",
  "shell.signOutFailed": "로그아웃하지 못했습니다: {reason}",
  "shell.undoFailed": "되돌리지 못했습니다: {reason}",
  "shell.checkFailedTitle": "이 PC의 봇을 확인하지 못했습니다",
  "shell.checkFailedNow": "지금은 확인하지 못했습니다: {reason}",
  "shell.checking": "확인하는 중…",
  "shell.tryAgain": "다시 시도",
  "shell.checkingBots": "이 PC의 봇을 확인하는 중입니다",
  "shell.emptyConnected":
    "이 PC가 연결되어 있습니다. garam에서 이 PC에 봇을 올려 주세요.",
  "shell.emptyNotConnected":
    "이 PC를 garam에 연결한 뒤 garam에서 이 PC에 봇을 올려 주세요",
  "shell.connectPc": "이 PC 연결",
  "shell.alreadyConnected":
    "이미 이 PC를 연결하셨나요? 다시 연결하지 마시고 garam에서 이 PC에 봇을 올려 주세요.",

  "toast.undo": "되돌리기",

  "update.available": "garam {latest} 버전이 나왔습니다.",
  "update.verify":
    "설치하기 전에 내려받기 페이지에 표시된 키 지문과 패키지를 대조해 주세요. signing-key.asc에 gpg --show-keys를 실행해 지문을 비교한 다음, 패키지의 서명에 gpg --verify를 실행합니다.",
  "update.download": "내려받기",
  "update.later": "나중에",

  "signIn.approveTitle": "브라우저에서 로그인을 승인해 주세요",
  "signIn.checkCode": "페이지에 이 코드가 표시되는지 확인하세요.",
  "signIn.waiting": "승인을 기다리는 중…",
  "signIn.openAgain": "페이지 다시 열기",
  "signIn.cancel": "취소",
  "signIn.title": "garam에 로그인",
  "signIn.why":
    "로그인하면 이 PC를 연결하고 봇을 올릴 수 있습니다. 봇은 이 PC에서 실행되며, PC가 켜져 있는 동안 CPU와 메모리를 사용합니다.",
  "signIn.failed": "로그인하지 못했습니다: {reason}",
  "signIn.starting": "시작하는 중…",
  "signIn.signIn": "로그인",
  "signIn.notNow": "나중에",

  "connect.settingUp": "이 PC에 준비하는 중: {place}",
  "connect.creating": "garam에 만드는 중: {name}",
  "connect.thisPc": "이 PC",
  "connect.noOrgTitle": "아직 조직에 속해 있지 않습니다",
  "connect.noOrgBody":
    "PC는 조직에 연결되는데, 아직 속한 조직이 없습니다. garam에서 조직을 만들거나 초대를 요청한 뒤 다시 시도해 주세요.",
  "connect.notAllowedTitle": "PC를 연결할 수 없습니다",
  "connect.notAllowedBody":
    "속한 조직 중 내 PC에서 봇을 실행하도록 허용한 곳이 없습니다. 조직의 소유자에게 허용을 요청한 뒤 다시 시도해 주세요.",
  "connect.title": "이 PC 연결",
  "connect.about":
    "여기에 올린 봇은 이 PC에서 실행되며, PC가 켜져 있는 동안 CPU와 메모리를 사용합니다.",
  "connect.orgsFailed": "조직을 읽지 못했습니다: {reason}",
  "connect.organization": "조직",
  "connect.loading": "불러오는 중…",
  "connect.name": "이 PC의 이름",
  "connect.namePlaceholder": "이 PC의 호스트 이름",
  "connect.failed": "이 PC를 연결하지 못했습니다. 다시 시도해 주세요.",
  "connect.details": "자세히",
  "connect.cancel": "취소",
  "connect.close": "닫기",
  "connect.tryAgain": "다시 시도",
  "connect.connect": "연결",
  "connect.connecting": "이 PC를 연결하는 중",
  "connect.checkFailed": "지금은 확인하지 못했습니다: {reason}",
  "connect.connectedTitle": "이 PC가 연결되었습니다",
  "connect.connectedBody": "garam에서 {place}에 봇을 올려 주세요.",
  "connect.failedTitle": "이 PC를 연결하지 못했습니다",
  "connect.failedBody":
    "이 PC의 garam 봇 서비스를 확인한 뒤 다시 시도해 주세요.",
  "connect.expiredTitle": "요청 시간이 지났습니다",
  "connect.expiredBody":
    "이 PC에서 요청을 받은 곳이 없습니다. garam 봇 서비스가 실행 중인지 확인한 뒤 다시 시도해 주세요.",
  "connect.unknownTitle": "아직 연결하는 중입니다",
  "connect.unknownBody":
    "garam 봇 서비스가 이 앱이 알지 못하는 단계를 알려 왔습니다. garam을 업데이트하면 확인할 수 있습니다.",
  "connect.openGaram": "garam 열기",

  "error.sign_in.not_started": "시작된 로그인이 없습니다. 다시 시작해 주세요.",
  "error.organization.signed_out": "조직을 읽으려면 로그인해 주세요.",
  "error.secret.name_required": "비밀 값에는 200자 이하의 이름이 필요합니다.",
  "error.secret.value_required": "비밀 값에는 16 KiB 이하의 값이 필요합니다.",
  "error.secret.not_found": "그런 비밀 값이 없습니다.",
  "error.secret.taken": "이미 다른 비밀 값이 이 식별자를 쓰고 있습니다.",
  "error.connector.name_required": "커넥터에는 이름이 필요합니다.",
  "error.connector.server_url":
    "서버 주소는 호스트가 있는 http 또는 https 주소여야 합니다.",
  "error.connector.insecure": "토큰은 https 서버로만 보낼 수 있습니다.",
  "error.connector.not_found": "그런 커넥터가 없습니다.",
  "error.connector.taken": "이미 다른 커넥터가 이 식별자를 쓰고 있습니다.",
  "error.connector.sign_in_again":
    "이 커넥터는 다시 로그인해야 합니다. 서버가 토큰을 거부했거나 이 PC에 토큰이 없습니다.",

  "conversation.topicTitle": "주제 제목",
  "conversation.idle": "대기 중",
  "conversation.botSettings": "봇 설정",
  "conversation.more": "더 보기",
  "conversation.withBots": "봇과 함께",
  "conversation.inbox": "받은 편지함",
  "conversation.renameTopic": "주제 이름 바꾸기",
  "conversation.closeTopic": "주제 닫기",
  "conversation.you": "나",
  "conversation.mailSent": "메일을 보냈습니다",
  "conversation.mailTo": "{name}에게 메일",
  "conversation.messageTo": "{name}에게 메시지",
  "conversation.sendAs": "보내는 방식",
  "conversation.asChat": "채팅",
  "conversation.asMail": "메일",
  "conversation.send": "보내기",
  "star.star": "별표",
  "markdown.copyCode": "코드 복사",

  "error.message.body_invalid":
    "메시지에는 데몬이 받을 수 있는 길이의 내용이 있어야 합니다.",
  "error.message.thread_not_found": "이 봇과의 그런 대화가 없습니다.",
  "error.message.thread_closed": "이 대화는 닫혀 있습니다.",
  "error.message.thread_title": "대화 제목은 1자에서 80자 사이여야 합니다.",
  "error.message.thread_default":
    "기본 대화는 이름을 바꾸거나 닫을 수 없습니다.",
  "error.message.denied":
    "보내지 못했습니다. 메일 한도나 깨우기 연쇄 한도를 넘었거나, 봇끼리는 메시지를 보낼 수 없습니다.",
  "error.message.daemon_unreachable":
    "지금은 이 PC의 데몬에 물어볼 수 없습니다. garam 봇 서비스가 실행 중인지 확인한 뒤 다시 시도해 주세요.",
  "error.message.gone": "데몬에 그런 봇이나 메시지가 없습니다.",
  "error.message.refused": "데몬이 메시지를 거부했습니다.",
  "error.workspace.kind_unknown": "작업 공간의 종류가 아닙니다.",
  "error.workspace.kind_not_ready":
    "이 PC에서는 그 종류의 작업 공간을 실행할 수 없습니다.",
  "error.engine.unknown": "garam이 지원하지 않는 엔진입니다.",
  "error.engine.unknown_model": "이 엔진은 그 모델을 제공하지 않습니다.",
  "error.permission.action": "그런 동작이 없습니다.",
  "error.permission.limit": "한도는 0보다 작을 수 없습니다.",
  "error.update.unreadable":
    "garam.sh에서 릴리스 목록을 읽지 못했습니다. 잠시 뒤 다시 시도해 주세요.",
  "error.secret.no_keyring":
    "이 PC에는 Secret Service 키링이 없습니다. 비밀 값은 키링이 있어야 보관됩니다.",
  "error.secret.keyring_locked": "Secret Service 키링이 잠겨 있습니다.",
  "error.secret.keyring_refused": "Secret Service 키링이 거부했습니다.",
  "error.secret.site":
    "사이트는 호스트 이름이나 주소, 또는 *.와 도메인이며 443이 아니면 :포트를 붙입니다. 최대 64개입니다.",
  "error.connector.no_keyring":
    "이 PC에는 Secret Service 키링이 없습니다. 커넥터는 키링이 있어야 보관됩니다.",
  "error.connector.keyring_locked": "Secret Service 키링이 잠겨 있습니다.",
  "error.connector.keyring_refused": "Secret Service 키링이 거부했습니다.",
  "error.connector.credential_in_url":
    "서버 주소에 사용자, 비밀번호, 쿼리 또는 프래그먼트가 들어 있습니다. 비밀 값은 토큰으로 주세요.",
};
