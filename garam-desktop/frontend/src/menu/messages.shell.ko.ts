import type { shellEn } from "./messages.shell.en";

// 화면을 둘러싼 창의 말입니다. messages.ko.ts에서 `ko`에 합칩니다.
export const shellKo: Record<keyof typeof shellEn, string> = {
  "shell.readSignInFailed":
    "이 PC의 로그인 상태를 읽지 못하고 있습니다. 계속 다시 시도하며, 그대로면 앱을 닫았다 다시 여세요.",
  "shell.readPersonFailed":
    "garam.sh에서 계정을 읽지 못하고 있습니다. 계속 다시 시도하며, 이 PC의 인터넷 연결을 확인해 주세요.",
  "shell.switchOrgFailed": "조직을 바꾸지 못했습니다. 다시 눌러 주세요.",
  "shell.leaveAsk": "쓰던 내용을 버리고 이동할까요?",
  "shell.leaveLoses": "저장하지 않은 내용은 사라집니다.",
  "shell.leave": "버리고 이동",
  "shell.screenFailed": "이 화면을 표시할 수 없습니다.",
  "shell.screenAgain": "다시 열기",
  "shell.signOutFailed": "아직 로그인되어 있습니다. 다시 로그아웃해 주세요.",
  "notice.details": "자세히",
  "shell.accessNotice":
    "내 봇이 {organization}에 등록된 봇의 받은 편지함을 열었습니다. 해당 조직에서 이 기록을 볼 수 있습니다.",
  "shell.registrationEnded":
    "{name}과(와) {organization}의 연결이 끝났습니다. 봇은 일시정지되었고, 기억과 파일, 내 대화는 이 PC에 남아 있습니다. 계속 쓰거나 지울 수 있습니다.",
  "shell.accessNoticeUnnamed":
    "내 봇이 어느 조직에 등록된 봇의 받은 편지함을 열었습니다. 그 조직에서 이 기록을 볼 수 있습니다.",
  "shell.registrationEndedUnnamed":
    "{name}과(와) 어느 조직의 연결이 끝났습니다. 봇은 일시정지되었고, 기억과 파일, 내 대화는 이 PC에 남아 있습니다. 계속 쓰거나 지울 수 있습니다.",
  "shell.accessTrouble":
    "{organization}에서 {name}을(를) 누가 열었는지 아직 볼 수 없습니다. 계속 다시 보내며 잃는 기록은 없습니다. 그대로면 인터넷 연결을 확인해 주세요.",
  "shell.accessTroubleFull":
    "{organization}에서 {name}을(를) 누가 열었는지 아직 볼 수 없고 대기 목록이 가득 찼습니다. 반복된 열람은 하나로 세며 잃는 기록은 없습니다. 인터넷 연결을 확인해 주세요.",
  "shell.accessTroubleUnnamed":
    "어느 조직에서 {name}을(를) 누가 열었는지 아직 볼 수 없습니다. 계속 다시 보내며 잃는 기록은 없습니다. 그대로면 인터넷 연결을 확인해 주세요.",
  "shell.accessTroubleFullUnnamed":
    "어느 조직에서 {name}을(를) 누가 열었는지 아직 볼 수 없고 대기 목록이 가득 찼습니다. 반복된 열람은 하나로 세며 잃는 기록은 없습니다. 인터넷 연결을 확인해 주세요.",
  "shell.accessFailures": "연속 {count}번 보내지 못함",
  "shell.unsaved.title": "저장하지 못한 글이 있습니다",
  "shell.unsaved.about":
    "지금 garam을 닫으면 Cowork에 쓴 글 가운데 저장하지 못한 것이 사라집니다.",
  "shell.unsaved.stay": "머무르기",
  "shell.unsaved.close": "그래도 닫기",
  "shell.unsaved.copy": "복사",
  "shell.unsaved.discard": "이 글 버리기",
  "shell.unsaved.signOut": "그래도 로그아웃",
  "shell.unsaved.signOutAbout":
    "로그아웃하면 조직 Cowork에 쓴 글 가운데 저장하지 못한 것이 사라집니다.",
  "shell.undoFailed":
    "{name}이(가) 아직 멈춰 있습니다. 봇 화면에서 직접 시작해 주세요.",
  "shell.checkFailedTitle": "이 PC의 봇을 확인하지 못했습니다",
  "shell.checkFailedNow": "지금은 확인하지 못했습니다: {reason}",
  "shell.checking": "확인하는 중…",
  "shell.tryAgain": "다시 시도",
  "shell.checkingBots": "이 PC의 봇을 확인하는 중입니다",
  "shell.noBots.notYetMac": "이 Mac에서는 아직 봇을 켤 수 없습니다.",
  "shell.noBots.notYetPc": "이 PC에서는 아직 봇을 켤 수 없습니다.",
  "shell.noBots.notSetUp": "봇을 쓸 준비를 해 주세요",
  "shell.noBots.chip":
    "봇은 Apple 칩이 있는 Mac에서만 켤 수 있습니다. 앱의 다른 기능은 그대로 쓸 수 있습니다.",
  "shell.noBots.memory":
    "이 Mac은 메모리가 8 GB보다 작아서 봇을 켤 수 없습니다. 앱의 다른 기능은 그대로 쓸 수 있습니다.",
  "shell.noBots.oldSystem":
    "봇을 켜려면 macOS 14 이상이 필요합니다. 지금은 macOS {version}입니다.",
  "shell.reading": "읽는 중",

  "toast.undo": "되돌리기",
  "toast.close": "닫기",
  "toast.region": "알림",

  "update.available": "새 버전 {latest}",
  "update.system": "시스템 업데이트로 받으세요.",
  "update.verify":
    "설치하기 전에 내려받기 페이지에 표시된 키 지문과 패키지를 대조해 주세요. signing-key.asc에 gpg --show-keys를 실행해 지문을 비교한 다음, 패키지의 서명에 gpg --verify를 실행합니다.",
  "update.download": "내려받기",
  "update.install": "패키지를 내려받아 설치하세요.",
  "update.turnOn": "업데이트",
  "update.changes": "바뀐 점",
  "update.goesOn": "봇이 하던 일은 그대로 이어집니다.",
  "update.cuts": "설치하면 봇이 하던 일이 끊깁니다.",
  "update.wentBack":
    "새 버전 {version}이(가) 켜지지 않아 앞 버전으로 실행 중입니다.",
  "update.daemonWentBack":
    "봇을 돌리는 서비스가 새 버전 {version}에서 켜지지 않아 앞 버전으로 돌고 있습니다.",
  "update.daemonAgain": "서비스를 새 버전으로 다시 켜고 있습니다.",
  "update.missed": "새 버전 {version}(으)로 바꾸지 못했습니다.",
  "update.tryAgain": "다시 시도",
  "update.later": "나중에",
  "update.asksPassword":
    "garam이 PC에 설치한 시스템 파일도 바뀌어, 설치할 때 관리자 비밀번호를 한 번 묻습니다.",
  "update.installing":
    "관리자 비밀번호를 입력하면 설치합니다. 봇이 하던 일은 이어집니다.",
  "update.finishing":
    "봇이 앱에 맡긴 일을 마치는 중입니다. 계속 쓰셔도 됩니다.",
  "update.waiting":
    "열어 둔 창이나 보내고 있는 것이 끝나면 새 버전으로 바뀝니다.",
  "update.copying": "데이터를 복사하는 중입니다…",
  "update.changing": "garam {version}(으)로 바꾸고 있습니다…",
  "update.unsaved.about":
    "지금 업데이트하면 Cowork에 쓴 글 가운데 저장하지 못한 것이 사라집니다.",
  "update.unsaved.go": "그래도 업데이트",
  "update.managed": "이 PC의 관리자가 업데이트를 관리합니다.",
  "update.signed": "{date}에 서명된 버전입니다.",
  "update.urgent": "미루지 않는 것이 좋습니다: {why}",
  "update.turnedOn": "다음에 앱을 열면 이 버전으로 열립니다.",
  "update.preparing": "내려받아 확인하는 중…",
  "update.ready": "garam {version}을(를) 이 PC에 받아 두었습니다.",
  "update.currentSigned": "지금은 {date}에 서명된 {version}입니다.",
  "update.undone":
    "지금 이 PC에서 쓸 수 있는 새 버전이 없습니다. 여기서 시작하지 못한 버전은 다시 권하지 않습니다.",
  "update.failed": "업데이트하지 못했습니다: {reason}",
  "update.packageNone": "이 버전은 앱 안에서 업데이트할 수 없습니다.",
  "update.packageSystem":
    "이 버전은 garam의 시스템 파일도 바꾸므로 앱이 직접 업데이트할 수 없습니다.",
  "update.packageKey":
    "이 PC에 있는 garam 서명 키가 오래되어 이 버전을 확인할 수 없습니다.",
  "update.packageRuns":
    "이 PC는 홈 폴더의 프로그램을 실행하지 못하게 되어 있어 앱이 직접 업데이트할 수 없습니다.",
  "update.packageStart":
    "이 버전을 이 PC에서 시험 삼아 켜 보았지만 시작되지 않았습니다.",

  "signIn.continueTitle": "브라우저에서 계속해 주세요",
  "signIn.inBrowser":
    "브라우저에 garam 로그인 페이지를 열었습니다. 그곳에서 로그인하면 이 창이 이어서 진행합니다.",
  "signIn.waiting": "브라우저를 기다리는 중…",
  "signIn.openAgain": "페이지 다시 열기",
  "signIn.copyAddress": "주소 복사",
  "signIn.addressCopied": "주소를 복사했습니다",
  "signIn.cancel": "취소",
  "signIn.title": "garam에 로그인",
  "signIn.ended": "로그인이 끝났습니다. 다시 로그인해 주세요.",
  "signIn.why":
    "로그인하면 속한 조직이 보이고 봇을 조직에 등록할 수 있습니다. 봇은 이 PC에서 실행되며, PC가 켜져 있는 동안 CPU와 메모리를 사용합니다.",
  "signIn.whyNoBots": "로그인하면 속한 조직이 보입니다.",
  "signIn.failed": "로그인하지 못했습니다: {reason}",
  "signIn.starting": "시작하는 중…",
  "signIn.signIn": "로그인",
  "signIn.notNow": "나중에",

  "error.worker.files_changed":
    "그사이 남은 작업이 바뀌었습니다. 다시 확인해 주세요.",
  "error.sign_in.not_started": "시작된 로그인이 없습니다. 다시 시작해 주세요.",
  "error.organization.signed_out": "조직을 읽으려면 로그인해 주세요.",
  "error.secret.name_required": "비밀 값에는 200자 이하의 이름이 필요합니다.",
  "error.secret.value_required": "비밀 값에는 16 KiB 이하의 값이 필요합니다.",
  "error.secret.oauth_token":
    "모델 키에는 OAuth 토큰이 아닌 API 키를 넣습니다.",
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

  "conversation.profile": "프로필",
  "conversation.sendFailed": "보내지 못했습니다: {reason}",
  "conversation.readFailed": "대화를 읽지 못했습니다: {reason}",
  "conversation.newBelow": "새 답이 있습니다",
  "chat.startRefused": "{name} 봇을 시작하지 못했습니다.",
  "conversation.empty": "아직 나눈 말이 없습니다.",
  "conversation.waiting": "{name}의 답을 기다리는 중…",
  "conversation.attach": "파일 붙이기",
  "conversation.files": "보낼 파일",
  "conversation.detach": "{name} 빼기",
  "conversation.you": "나",
  "conversation.messageTo": "{name}에게 메시지",
  "conversation.takeSuggestion": "Tab을 누르면 입력칸에 들어갑니다.",
  "conversation.send": "보내기",
  "star.favorites": "즐겨찾기",
  "star.starred": "별표 표시됨",
  "star.others": "그 밖",
  "star.star": "별표",
  "star.unstar": "별표 빼기",
  "markdown.copyCode": "코드 복사",

  "error.message.body_invalid":
    "메시지에는 데몬이 받을 수 있는 길이의 내용이 있어야 합니다.",
  "error.message.denied":
    "보내지 못했습니다. 메시지 한도나 깨우기 연쇄 한도를 넘었거나, 봇이 다른 봇과 채팅하려 했습니다. 봇끼리는 메시지를 보냅니다.",
  "error.message.daemon_unreachable":
    "지금은 이 PC의 데몬에 물어볼 수 없습니다. garam 봇 서비스가 실행 중인지 확인한 뒤 다시 시도해 주세요.",
  "error.message.stop_unsupported":
    "이 PC의 garam 봇 서비스가 오래되어 작업을 멈출 수 없습니다. 업데이트해 주세요.",
  "error.message.stop_refused":
    "이 계정으로는 이 봇의 작업을 멈출 수 없습니다. 이 PC에서 봇의 주인에게 요청하세요.",
  "error.message.work_ended": "작업이 이미 끝났습니다.",
  "error.worker.files_changed":
    "그사이 남은 작업이 바뀌었습니다. 다시 확인해 주세요.",
  "error.message.gone": "데몬에 그런 봇이나 메시지가 없습니다.",
  "error.message.refused": "데몬이 메시지를 거부했습니다.",
  "error.place.unreachable": "이 PC의 garam 봇 서비스가 꺼져 있습니다.",
  "error.place.not_admitted": "이 계정으로는 garam 봇 서비스를 쓸 수 없습니다.",
  "error.place.folders_kept":
    "봇의 폴더를 지우지 못했습니다. 다시 시도해 주세요.",
  "error.workspace.kind_unknown": "작업 공간의 종류가 아닙니다.",
  "error.workspace.kind_not_ready":
    "이 PC에서는 그 종류의 작업 공간을 실행할 수 없습니다.",
  "error.engine.unknown": "garam이 지원하지 않는 엔진입니다.",
  "error.engine.unknown_model": "이 엔진은 그 모델을 제공하지 않습니다.",
  "error.permission.action": "그런 동작이 없습니다.",
  "error.permission.limit": "한도는 0보다 작을 수 없습니다.",
  "error.server.unsupported":
    "서버에 아직 이 기능이 없습니다. 서버 업데이트가 필요할 수 있습니다.",
  "error.update.refused":
    "내려받은 것이 garam이 배포한 것과 달라서 버렸습니다.",
  "error.update.space":
    "디스크에 빈 자리가 모자랍니다. 자리를 만든 뒤 다시 시도해 주세요.",
  "error.update.download":
    "내려받기가 끝나지 않았습니다. 다음에 멈춘 곳부터 이어 받습니다.",
  "error.update.launcher":
    "이 PC에서 버전을 바꿀 준비를 하지 못했습니다. 잠시 뒤 다시 시도해 주세요.",
  "error.update.password":
    "관리자 비밀번호가 입력되지 않아 설치하지 않았습니다.",
  "error.update.install":
    "패키지를 설치하지 못했습니다. 다른 설치가 진행 중이면 끝난 뒤 다시 시도해 주세요.",
  "error.update.reopen":
    "버전을 바꾸다가 garam을 다시 띄우지 못했습니다. 이 창을 닫고 garam을 다시 열어 주세요.",
  "error.update.clock":
    "이 PC의 날짜가 새 버전이 서명된 날짜보다 이릅니다. PC의 시계를 확인해 주세요.",
  "error.update.unreadable":
    "garam.sh에서 릴리스 목록을 읽지 못했습니다. 잠시 뒤 다시 시도해 주세요.",
  "error.secret.no_keyring":
    "이 PC에는 Secret Service 키링이 없습니다. 비밀 값은 키링이 있어야 보관됩니다.",
  "error.secret.keyring_locked": "Secret Service 키링이 잠겨 있습니다.",
  "error.secret.keyring_refused": "Secret Service 키링이 거부했습니다.",
  "error.secret.unreadable":
    "저장해 둔 값을 읽을 수 없습니다. 다시 로그인하세요.",
  "error.secret.site":
    "사이트는 호스트 이름이나 주소, 또는 *.와 도메인이며 443이 아니면 :포트를 붙입니다. 최대 64개입니다.",
  "error.connector.no_keyring":
    "이 PC에는 Secret Service 키링이 없습니다. 커넥터는 키링이 있어야 보관됩니다.",
  "error.connector.keyring_locked": "Secret Service 키링이 잠겨 있습니다.",
  "error.connector.keyring_refused": "Secret Service 키링이 거부했습니다.",
  "error.connector.credential_in_url":
    "서버 주소에 사용자, 비밀번호, 쿼리 또는 프래그먼트가 들어 있습니다. 비밀 값은 토큰으로 주세요.",
  "error.automation.schedule":
    "일정은 N분 또는 N시간마다, 매일 정해진 시각에, 또는 매주 정해진 요일과 시각에 실행하도록 정해야 합니다.",
  "error.automation.github_done":
    "이미 닫혔거나 합쳐졌거나 끝나서 기다릴 것이 없습니다.",
  "error.automation.text": "자동화에는 지시가 필요합니다.",
  "error.automation.long": "지시가 봇에게 보낼 수 있는 메시지보다 깁니다.",
  "error.automation.bot": "자동화는 봇 하나에 대한 것입니다. 봇을 고르세요.",
  "error.automation.unknown": "그런 자동화가 없습니다.",
  "error.automation.when":
    "조건의 범위는 조직 안이거나, 메시지 서버가 알아보는 상대 누구나입니다.",
  "error.automation.allow":
    "허락 목록에는 도구와 결과(채팅, 메일, 문서, 할 일)를 적습니다. 모든 도구를 허락하는 것은 예전에 만든 자동화뿐입니다.",
  "error.automation.webhook_id":
    "앱에서 만든 자동화만 외부 요청으로 시작할 수 있습니다. 새로 만들어 주세요.",
  "error.automation.webhook_bot":
    "조직에 있는 봇은 쓸 수 없습니다. 다른 봇을 고르세요.",
  "error.automation.webhook_developer_mode":
    "격리를 끈 봇은 외부 요청을 받지 않습니다.",
  "error.automation.webhook_unisolated":
    "격리를 끈 봇은 쓸 수 없습니다. 다른 봇을 고르세요.",
  "error.automation.not_webhook": "외부 요청으로 시작하는 자동화가 아닙니다.",
  "error.automation.unserved": "지금은 쓸 수 없습니다. 나중에 다시 해 보세요.",
  "error.automation.file":
    "이 파일에는 자동화가 없습니다. 파일은 --- 줄 사이에 봇을 적은 머리로 시작해야 합니다.",
  "error.document.canvas": "이 캔버스를 요소가 있는 페이지로 읽을 수 없습니다.",
  "error.document.unknown_page": "캔버스에 그런 페이지가 없습니다.",
  "error.document.title": "문서에는 {max}자 이하의 제목이 필요합니다.",
  "error.document.description": "문서 설명은 {max}자 이하여야 합니다.",
  "error.document.format": "문서 형식은 md, html, txt 또는 canvas입니다.",
  "error.document.too_large": "문서 내용은 {kib} KiB 이하여야 합니다.",
  "error.document.encoding":
    "문서는 UTF-8 텍스트여야 하며, 탭과 줄바꿈 외의 제어 문자는 넣을 수 없습니다.",
  "error.cowork.locked": "Cowork를 쓰려면 이 PC의 키링 잠금을 풀어야 합니다.",
  "error.cowork.key_lost":
    "키링에 열쇠가 없어 Cowork가 봉인된 채로 남아 있습니다.",
  "error.cowork.key_unreadable":
    "저장해 둔 열쇠를 읽을 수 없어 Cowork가 봉인된 채로 남아 있습니다. 이 PC에 다시 로그인한 뒤 garam을 다시 여세요.",
  "error.cowork.name":
    "이름은 한 줄에 1~{max}자이며 빗금을 담지 않고 점으로 시작하지 않습니다.",
  "error.cowork.type":
    "폴더, 페이지, 채팅방, 일정, 할 일, 파일, 캔버스 중에서 고르세요.",
  "error.cowork.body": "이 종류의 항목은 본문을 두지 않습니다.",
  "error.cowork.path": "Cowork 안의 자리가 아닙니다.",
  "error.cowork.not_drawer": "폴더만 다른 항목을 담습니다.",
  "error.cowork.depth": "폴더는 {max}단계까지만 겹칩니다.",
  "error.cowork.into_itself":
    "폴더는 자기 자신이나 자기가 담은 곳으로 옮길 수 없습니다.",
  "error.cowork.field":
    "폴더의 필드는 30개까지이며, 저마다 이름과 종류가 있고, 선택 필드에는 선택지가 있어야 합니다.",
  "error.cowork.stale": "읽은 뒤에 페이지가 바뀌었습니다.",
  "error.cowork.schedule":
    "일정에는 시작, 그보다 이르지 않은 끝, 많아야 {max}명의 참석자가 한 번씩 있어야 합니다.",
  "error.cowork.room":
    "일정의 회의실은 휴지통 밖에 있는 이 Cowork의 채팅방이어야 합니다.",
  "error.cowork.todo":
    "할 일은 예정, 진행 중, 기다리는 중, 사람 확인 필요, 완료 중 하나이고, 마감은 날짜이며, 이 공간의 누군가가 맡습니다.",
  "error.cowork.accountable": "할 일은 사람 또는 봇이 책임집니다.",
  "error.cowork.server_property":
    "태스크가 누구를 기다리는지, 누가 맡겼는지, 무엇에서 만들었는지는 태스크의 단계로만 바뀝니다.",
  "error.cowork.task_moved": "읽은 뒤에 태스크가 바뀌었습니다.",
  "error.held_comment.not_allowed":
    "댓글은 달았지만 항상 허용은 저장하지 못했습니다.",
  "error.held_comment.unknown": "이 댓글은 더 이상 보류되어 있지 않습니다.",
  "error.held_comment.moved":
    "대화가 바뀌었거나 댓글을 달 글이나 그 앞뒤가 바뀌어 달지 않았습니다.",
  "error.held_comment.nobody": "봇이나 멘션한 상대가 없어져 달지 않았습니다.",
  "error.held_comment.no_page":
    "페이지가 없어졌거나 휴지통에 있어 댓글을 달지 않았습니다.",
  "error.held_comment.unsure":
    "댓글이 달렸는지 알 수 없습니다. Cowork에서 확인한 뒤 지우고, 달리지 않았으면 봇에게 다시 맡기세요.",
  "error.held_comment.refused": "Cowork가 받지 않는 내용이라 달지 않았습니다.",
  "error.held_task.not_allowed":
    "태스크는 보냈지만 항상 허용은 저장하지 못했습니다.",
  "error.held_task.unknown": "이 태스크는 더 이상 보류되어 있지 않습니다.",
  "error.held_task.moved":
    "봇이 쓴 뒤에 태스크나 페이지가 바뀌어 보내지 않았습니다.",
  "error.held_task.nobody": "봇이나 받을 상대가 없어져 보내지 않았습니다.",
  "error.held_task.no_page":
    "태스크의 페이지가 없어졌거나 휴지통에 있어 보내지 않았습니다.",
  "error.held_task.unsure":
    "보내졌는지 알 수 없습니다. Cowork에서 확인한 뒤 지우고, 보내지지 않았으면 봇에게 다시 맡기세요.",
  "error.held_task.over_limit":
    "본문이나 링크가 이제 태스크에 담을 수 있는 것보다 많아 보내지 않았습니다. 아직 여기에 남아 있습니다.",
  "error.held_task.refused": "Cowork가 받지 않는 내용이라 보내지 않았습니다.",
  "error.cowork.answered": "이 질문에는 이미 답이 있습니다.",
  "error.cowork.question_withdrawn": "거둬들인 질문입니다.",
  "error.cowork.not_assignee": "할 일을 맡은 봇만 그 실행 기록을 남깁니다.",
  "error.cowork.run": "실행은 마침이나 실패이고, 짧은 메모를 남길 수 있습니다.",
  "error.cowork.view": "표, 보드, 캘린더, 목록 중에서 고르세요.",
  "error.cowork.property":
    "값은 폴더의 필드 하나에 속하고 그 필드가 받는 값이어야 합니다.",
  "error.cowork.query": "1~200자로 검색하세요.",
  "error.cowork.trashed":
    "휴지통에 있는 페이지는 복원한 뒤에 바꿀 수 있습니다.",
  "error.cowork.reserved":
    "휴지통과 봇 메모리는 garam이 관리합니다. 휴지통의 항목은 복원한 뒤에 바꾸세요.",
  "error.cowork.unknown": "그런 항목이 없습니다.",
  "error.cowork.unknown_parent": "그 자리에 폴더가 없습니다.",
  "error.cowork.taken":
    "이 폴더에 같은 이름의 항목이 이미 있습니다. 다른 이름을 고르세요.",
  "error.cowork.not_trashed":
    "휴지통에 있는 항목만 복원하거나 영구히 지웁니다.",
  "error.cowork.export_format": "페이지는 Markdown, PDF, HTML로 내보냅니다.",
  "error.documentask.empty_question": "봇에게 할 질문을 쓰세요.",
  "error.documentask.not_a_page":
    "휴지통과 봇 메모리 밖의 페이지만 봇에게 보냅니다.",
  "error.documentask.registered_bot":
    "개인 페이지는 조직에 등록된 봇에게 보내지 않습니다.",
  "error.documentask.other_organization":
    "이 봇은 다른 조직에 등록되어 있어 이 페이지를 보내지 않습니다.",
  "error.documentask.registration_not_active":
    "이 봇의 조직 등록이 활성 상태가 아닙니다.",
  "error.documentask.refused":
    "조직이 이 봇에게 이 문서를 주는 것을 허용하지 않습니다.",
  "error.documentask.unreachable":
    "조직 서버에 닿지 않아 아무것도 보내지 않았습니다.",
  "error.cowork.not_shareable":
    "휴지통과 봇 메모리 밖의 페이지, 일정, 할 일만 공유합니다.",
  "error.cowork.copy_version":
    "그사이 누군가 이 페이지의 공유 사본을 바꿨습니다. 곧 다시 맞춥니다.",
  "error.cowork.not_file": "파일 항목만 파일을 둡니다.",
  "error.cowork.file_size": "파일은 {mib} MiB까지입니다.",
  "error.cowork.no_file": "이 파일 항목에는 아직 파일이 없습니다.",
  "error.cowork.files_full": "남은 공간이 모자라 파일을 둘 수 없습니다.",
  "error.cowork.upload_unknown":
    "보내던 파일이 없어졌습니다. 다시 보내 주세요.",
  "error.cowork.upload_incomplete": "파일을 다 보내지 못했습니다.",
  "error.cowork.upload_part": "보낸 조각이 파일과 맞지 않습니다.",
  "error.cowork.not_room": "채팅방에서만 이야기하고 회의할 수 있습니다.",
  "error.cowork.room_message":
    "메시지는 비어 있지 않고 32 KiB 이하여야 합니다.",
  "error.cowork.room_member": "이 공간의 사람과 봇만 방에 들어올 수 있습니다.",
  "error.cowork.room_members": "한 방에는 사람과 봇이 {max}명까지 있습니다.",
  "error.cowork.not_in_room": "그 봇은 이 방에 없습니다.",
  "error.cowork.room_cursor": "방의 메시지가 바뀌었습니다. 다시 읽어 주세요.",
  "error.cowork.meeting_live":
    "이 방에서 이미 회의 중입니다. 그 회의를 끝낸 뒤 시작하세요.",
  "error.cowork.meeting_ended": "이미 끝난 회의입니다.",
  "error.cowork.unknown_meeting": "이 방에 그런 회의가 없습니다.",
  "error.cowork.comment":
    "댓글에는 내용이 있어야 하며 8 KiB를 넘을 수 없습니다.",
  "error.cowork.unknown_comment": "이 페이지에 그런 댓글이 없습니다.",
  "error.cowork.comment_author": "댓글은 쓴 사람만 고칠 수 있습니다.",
  "error.cowork.thread_resolved": "해결된 대화입니다. 먼저 다시 여세요.",
  "error.cowork.thread": "대화는 첫 댓글에서만 해결할 수 있습니다.",
  "error.cowork.threads": "이 페이지에는 댓글을 더 달 수 없습니다.",
  "error.cowork.place": "댓글의 위치는 페이지의 글 일부여야 합니다.",
  "error.cowork.place_gone":
    "그 위치에 해당 글이 없습니다. 페이지를 다시 읽으세요.",
  "error.cowork.place_repeated":
    "같은 글이 여러 곳에 있습니다. 어느 곳인지 지정하세요.",
  "error.cowork.copy_comments":
    "공유된 페이지에 새 댓글이 달렸습니다. 다시 시도하세요.",
  "error.cowork.comments_not_home":
    "다른 사람은 이제 이 페이지를 볼 수 없지만, 댓글을 이 PC에 모두 저장하지 못했습니다. 다시 시도하세요.",
  "error.cowork.comments_damaged": "이 페이지의 댓글 파일이 열리지 않습니다.",
  "error.cowork.comments_readable": "댓글 파일이 정상이라 그대로 둡니다.",
  "error.cowork.share_kept":
    "공유한 페이지가 서버에 있습니다. 공유를 끝내세요.",
  "error.cowork.copy_missing":
    "이 계정에는 공유한 페이지가 없습니다. 공유한 계정으로 로그인하세요.",
  "error.cowork.other_account":
    "다른 계정이 공유한 페이지입니다. {account} 계정으로 로그인하세요.",
  "error.document.author":
    "이 PC의 참여자만 문서를 쓸 수 있습니다. 참여자로 로그인한 뒤 다시 시도하세요.",
  "error.document.unknown": "그런 문서가 없습니다.",
  "error.document.suggest_only":
    "이 문서에는 변경을 제안만 할 수 있습니다. 변경을 제안하거나 초안 사본을 쓰세요.",
  "error.document.conflict":
    "시작한 버전 이후 쓰려던 자리의 문서가 바뀌었습니다. 최신 버전을 읽고 그 위에 다시 쓰세요.",
  "error.document.no_change": "바뀌는 내용이 없습니다.",
  "error.document.owner_only": "소유자만 할 수 있습니다.",
  "error.document.unknown_folder": "그런 폴더가 없습니다.",
  "error.document.folder_name": "폴더에는 {max}자 이하의 이름이 필요합니다.",
  "error.document.folder_not_empty":
    "폴더는 문서와 폴더가 모두 비어 있어야 지울 수 있습니다.",
  "error.document.folder_loop": "폴더를 자기 안으로 옮길 수 없습니다.",
  "error.document.level": "권한 수준으로 편집 또는 제안을 고르세요.",
  "error.document.unknown_version": "문서에 그런 버전이 없습니다.",
  "error.document.first_version":
    "첫 버전은 문서를 만든 버전입니다. 대신 문서를 지우세요.",
  "error.document.unknown_suggestion": "그런 제안이 없습니다.",
  "error.document.unknown_copy": "그런 초안 사본이 없습니다.",
  "error.document.decided":
    "이 제안이나 초안 사본은 더 이상 열려 있지 않습니다. 문서를 다시 불러와 어떻게 되었는지 확인하세요.",
  "error.document.not_author": "이 초안 사본은 작성자만 바꿀 수 있습니다.",
  "error.document.old": "바꿀 텍스트는 문서에 정확히 한 번 나와야 합니다.",
  "error.document.note": "메모는 {max}자 이하의 텍스트여야 합니다.",
  "error.document.unknown_session":
    "편집 세션이 끝났습니다. 계속 편집하려면 문서를 다시 여세요.",
  "error.document.resync":
    "마지막 편집이 받아들여지지 않았습니다. 문서가 다시 열리니 변경한 내용을 확인하세요.",
  "error.document.image":
    "캔버스의 이미지는 {mib} MiB 이하의 png, jpeg, gif 또는 webp여야 합니다.",
  "error.document.stale":
    "다른 프로세스에서 문서가 바뀌었습니다. 다시 읽으세요.",
  "error.organization.rights_left":
    "팀은 바꿨지만, 자리에서 빠진 팀의 권한이 아직 남아 있습니다. 다시 눌러 주세요.",
  "error.organization.registration_none": "조직에 그 등록이 없습니다.",
  "error.organization.skill_changed":
    "읽은 뒤에 스킬이 바뀌었습니다. 다시 확인해 주세요.",
  "error.organization.skill_too_many":
    "더 켤 수 없습니다. 다른 스킬을 먼저 꺼 주세요.",
  "error.organization.skill_exists": "조직에 이미 있는 스킬입니다.",
  "error.organization.skill_page_exists":
    "페이지가 남아 있어 스킬을 지우지 않았습니다.",
  "error.organization.skill_text":
    "이 페이지는 적용할 수 없습니다. 비었거나 너무 길거나, 제목이 없거나 너무 깁니다.",
  "error.organization.skill_line":
    "{line}번째 줄에 보이지 않거나 글의 방향을 바꾸는 글자가 있습니다.",
  "error.organization.unanswered":
    "garam이 답하지 않아, 이미 처리됐을 수 있습니다. 확인한 뒤 다시 시도해 주세요.",
  "error.organization.other_account":
    "지금은 다른 계정으로 로그인해 있습니다. 이 화면을 다시 열어 주세요.",
  "error.organization.unknown": "이 PC의 목록에 없는 조직입니다.",
  "error.organization.bot": "이 PC의 봇만 조직에 등록할 수 있습니다.",
  "error.product.name":
    "제품이나 프로세스에는 {max}자 이하의 이름이 필요합니다.",
  "error.product.title": "항목에는 {max}자 이하의 제목이 필요합니다.",
  "error.product.too_large": "항목 내용은 {kib} KiB 이하여야 합니다.",
  "error.product.encoding":
    "제품은 UTF-8 텍스트여야 하며, 탭과 줄바꿈 외의 제어 문자는 넣을 수 없습니다.",
  "error.product.manager": "제품에는 담당자(참여자 또는 그룹)가 필요합니다.",
  "error.product.owner": "프로세스에는 소유자(참여자 또는 그룹)가 필요합니다.",
  "error.product.actor":
    "제품은 그룹이 아닌 참여자만 바꿀 수 있습니다. 참여자로 로그인한 뒤 다시 시도하세요.",
  "error.product.not_allowed":
    "소유자, 제품 담당자 또는 프로세스 소유자만 바꿀 수 있습니다.",
  "error.product.next":
    "프로세스의 다음 프로세스는 같은 제품의 다른 프로세스여야 합니다.",
  "error.product.not_next":
    "항목은 해당 프로세스의 다음 프로세스 중 하나 이상으로 넘길 수 있습니다.",
  "error.product.not_final":
    "항목은 마지막 프로세스에서만 끝낼 수 있습니다. 대신 다음으로 넘기세요.",
  "error.product.done": "항목이 완료되어 더 이상 바꿀 수 없습니다.",
  "error.product.waiting": "하위 항목이 끝날 때까지 이 항목은 기다립니다.",
  "error.product.moved": "그동안 항목이 이동했습니다. 다시 읽으세요.",
  "error.product.in_use":
    "프로세스는 항목이 없고 다른 프로세스가 다음으로 지정하지 않을 때만 지울 수 있습니다.",
  "error.product.state": "항목의 상태는 열림, 대기 또는 완료입니다.",
  "error.product.promotion":
    "홍보에는 {title}자 이하의 제목, {intro}자 이하의 짧은 소개, {kib} KiB 이하의 소개글이 있어야 합니다.",
  "error.product.image":
    "표지 이미지는 {kib} KiB 이하의 PNG, JPEG, WebP 또는 GIF data: URL이어야 합니다.",
  "error.product.not_publishable":
    "제품을 게시하려면 홍보 제목, 짧은 소개, 프로세스가 하나 이상 필요합니다.",
  "error.product.published":
    "마지막 프로세스를 지우기 전에 제품 게시를 취소하세요.",
  "error.product.no_organization": "제품을 만들 조직을 고르세요.",
  "error.product.unknown_product": "그런 제품이 없습니다.",
  "error.product.unknown_process": "그런 프로세스가 없습니다.",
  "error.product.unknown_item": "그런 항목이 없습니다.",
  "error.document.canvas_line":
    "이 캔버스의 {line}번째 줄은 보관할 수 있는 페이지나 요소가 아닙니다.",
  "error.session.try_later":
    "요청이 너무 많습니다. {minutes}분 뒤에 다시 해 보세요.",
  "error.session.proof_refused":
    "garam.sh가 이 PC의 로그인을 거절했습니다. PC 시계가 맞는지, 앱이 최신 버전인지 확인한 뒤 다시 해 보세요.",
  "error.document.image_id":
    "이미지 id는 영문자, 숫자, -, _로 1~64자여야 합니다.",
  "error.document.image_mime": "이미지는 png, jpeg, gif 또는 webp여야 합니다.",
  "error.document.image_size":
    "이미지는 비어 있지 않아야 하고 {mib} MiB 이하여야 합니다.",
  "error.document.image_mismatch":
    "이미지 내용이 표시된 형식과 다릅니다. 파일을 다시 고르세요.",
  "error.document.image_not_canvas": "이미지는 캔버스에만 넣을 수 있습니다.",
  "error.card.answered": "이미 답한 것입니다.",
  "error.card.withdrawn": "봇이 거둔 것입니다.",
  "error.card.changed": "묻는 내용이 바뀌었습니다. 다시 확인해 주세요.",
  "error.card.unknown": "이 질문은 더는 없습니다.",
  "error.card.answer": "여기서 할 수 없는 답입니다.",
};
