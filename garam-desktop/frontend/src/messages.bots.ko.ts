import type { botsEn } from "./messages.bots.en";

// The words of the bots' list and the tabs of a bot that do not need
// its state, in Korean. Merged into `ko` in messages.ko.ts.
export const botsKo: Record<keyof typeof botsEn, string> = {
  "botList.none": "이 PC에는 아직 봇이 없습니다",
  "bot.back": "뒤로",

  "state.working": "작업 중",
  "state.ready": "준비됨",
  "state.starting": "시작하는 중",
  "state.notReady": "준비되지 않음",
  "state.pausing": "일시 중지하는 중",
  "state.paused": "일시 중지됨",
  "state.notRunning": "실행 중이 아님",
  "state.unreported": "알 수 없음",
  "state.unresponsive": "응답 없음",
  "state.failed": "시작하지 못함",

  "usage.title": "봇 사용량",
  "usage.used": "사용한 봇 시간",
  "usage.hours": "이번 달 {limit}시간 중 {used}시간",
  "usage.usedUp":
    "이번 달 실행 시간을 모두 사용해 다음 달까지 봇이 중지됩니다. 한도를 올리려면 운영자에게 요청하세요.",
  "usage.close": "한도에 가까워졌습니다.",
  "usage.notices": "알림",
  "usage.warning": "경고",
  "usage.limit": "한도에 도달함",
  "usage.stopped": "봇 중지됨: 이번 달 실행 시간을 모두 사용함",
  "usage.concurrentBotCap":
    "{bot} 실행 거부됨: 요금제의 동시 실행 봇 수를 넘음",
  "usage.egressLimit": "{bot} 작업 공간 중지됨: 허용된 네트워크 사용량을 넘음",
  "usage.diskFull": "{bot} 작업 공간 중지됨: 요금제가 주는 디스크를 가득 채움",
  "usage.readFailed": "봇 사용량을 읽지 못했습니다: {reason}",

  "botConnectors.title": "커넥터",
  "botConnectors.none": "아직 커넥터가 없습니다.",
  "botConnectors.give": "부여",
  "botConnectors.takeBack": "회수",
  "botConnectors.giveNamed": "{name} 부여",
  "botConnectors.takeBackNamed": "{name} 회수",
  "botConnectors.giveFailed": "부여하지 못했습니다: {reason}",
  "botConnectors.takeBackFailed": "회수하지 못했습니다: {reason}",
  "botConnectors.readFailed": "커넥터를 읽지 못했습니다: {reason}",

  "botPermissions.title": "권한",
  "botPermissions.senders": "{name}에게 닿을 수 있는 대상",
  "botPermissions.noSenders": "상시 허용한 대상이 아직 없습니다.",
  "botPermissions.covers": "채팅, 메시지, 깨우기",
  "botPermissions.takeBackNamed": "{name} 회수",
  "botPermissions.pick": "허용할 대상",
  "botPermissions.allow": "허용",
  "botPermissions.mailOnly":
    "메시지만: 봇은 다른 봇과 채팅하거나 깨우지 않습니다.",
  "botPermissions.limits":
    "이 한도는 허용 여부와 상관없이 모두에게 적용됩니다: 시간당 메시지 {mails}개, 깨우기 연쇄 깊이 {depth}, 연쇄당 깨우기 {wakes}회.",
  "botPermissions.hosts": "닿을 수 있는 사이트",
  "botPermissions.noHosts": "아직 사이트가 없습니다.",
  "botPermissions.host": "사이트",
  "botPermissions.addHost": "사이트 추가",
  "botPermissions.removeHost": "{host} 제거",
  "botPermissions.badHost": "example.com과 같은 사이트 이름을 입력하십시오.",
  "botPermissions.waits":
    "저장하면 실행 중인 봇은 작업이 끝난 뒤 다시 시작합니다.",
  "botPermissions.organization": "{name}의 결정",
  "botPermissions.organizationFetched": "{at}에 가져온 조직의 결정입니다.",
  "botPermissions.organizationOffline":
    "garam.sh에 닿을 수 없어 {at}에 마지막으로 가져온 결정이 적용됩니다.",
  "botPermissions.organizationNone":
    "유효한 결정이 없고 garam.sh에 닿을 수 없어, 조직이 정할 수 있는 것은 거부됩니다.",
  "botPermissions.organizationDoesNotKnow":
    "{name}이(가) 이 봇을 알지 못해, 조직이 정할 수 있는 것은 거부됩니다.",
  "botPermissions.organizationDeniesNothing":
    "조직이 이 봇의 도구, 사이트, 비밀을 막은 것은 없습니다.",
  "botPermissions.action.tool-call": "도구",
  "botPermissions.action.site-reach": "사이트",
  "botPermissions.action.secret-use": "비밀",
  "botPermissions.readFailed": "권한을 읽지 못했습니다: {reason}",
  "botPermissions.changeFailed": "변경하지 못했습니다: {reason}",

  "instructions.title": "지침",
  "instructions.onThisPc":
    "이 PC에 선언된 봇의 정체성과 일하는 방식입니다. 앱의 메모리 안내는 따로 보관합니다.",
  "instructions.pausing":
    "봇이 일시 중지하는 중이라 지금은 바꿀 수 없습니다. 봇을 다시 시작하거나 일시 중지될 때까지 기다리세요.",
  "instructions.waits":
    "저장하면 봇의 현재 작업이 끝나기를 기다린 뒤 봇을 다시 시작합니다.",
  "instructions.save": "저장",
  "instructions.saving": "저장하는 중…",
  "instructions.readFailed": "지침을 읽지 못했습니다: {reason}",
  "instructions.saveFailed": "지침을 저장하지 못했습니다: {reason}",

  "botLook.title": "모습",
  "botLook.change": "모습 변경",
  "botLook.save": "모습 저장",
  "botLook.saving": "저장하는 중…",
  "botLook.cancel": "취소",
  "botLook.saveFailed": "모습을 저장하지 못했습니다: {reason}",

  "newBot.title": "개인 비서를 만듭니다",
  "newBot.titleNew": "새 봇",
  "newBot.keepRunning":
    "계속 켜 두려면 조직 봇으로 만드세요(혼자인 조직도 됩니다).",
  "newBot.name": "이름",
  "newBot.purpose": "무엇을 위한 봇인가요?",
  "newBot.purposeHint": "한 주의 일정을 정리해 줍니다",
  "newBot.note": "더 알려 줄 내용이 있나요? (선택)",
  "newBot.noteHint": "한국어로 답합니다. 무언가를 보내기 전에 먼저 묻습니다.",
  "newBot.more": "추가 설정",
  "newBot.engine": "엔진",
  "newBot.model": "모델",
  "newBot.modelOwn": "{engine} 기본값",
  "newBot.sites": "접속할 수 있는 다른 사이트",
  "newBot.keepFiles": "작업 사이에도 파일과 기억을 유지합니다",
  "newBot.cancel": "취소",
  "newBot.creating": "만드는 중…",
  "newBot.createFirst": "비서 만들기",
  "newBot.create": "봇 만들기",
  "newBot.failed": "봇을 만들지 못했습니다: {reason}",
  "newBot.workerModel": "작업에 쓸 모델",
  "newBot.workerModelSame": "봇의 모델과 같게 합니다",

  "state.takesNoWork": "작업을 받지 않습니다",
  "state.since": "{time}부터",
  "state.noWord": "{time} 이후 응답이 없습니다",
  "state.noWordDuring": "{time} 이후 응답이 없습니다. 진행 중이던 작업: {task}",
  "state.invalid": "설정이 올바르지 않습니다",
  "state.afterTask": "현재 작업({task})이 끝난 뒤입니다",
  "state.afterItsTask": "현재 작업이 끝난 뒤입니다",
  "state.noReport": "이 봇의 보고가 아직 없습니다",
  "state.waiting": "새 메시지를 기다립니다",
  "state.notTaking": "아직 메시지를 받지 않습니다",
  "blocker.WaitingForWorkspace": "작업 공간을 기다립니다",
  "blocker.WaitingForGateway": "모델 게이트웨이를 기다립니다",
  "blocker.MessageSourceUnavailable": "메시지에 연결할 수 없습니다",
  "blocker.NoMessageSource": "메시지를 받을 곳이 없습니다",
  "blocker.NoWorkspace": "작업 공간이 없습니다",
  "blocker.HarnessMismatch": "에이전트가 설정과 맞지 않습니다",
  "blocker.AdapterUnavailable": "에이전트를 사용할 수 없습니다",
  "blocker.AuthExhausted": "준비된 AI 계정이 없습니다",
  "blocker.Queued": "클러스터의 대기열에서 머신을 기다립니다",
  "blocker.QueuedAt":
    "클러스터의 대기열에서 머신을 기다립니다: {waiting}개 중 {position}번째",
  "blocker.EgressLimit":
    "허용된 네트워크 사용량을 넘어 작업 공간이 중지되었습니다",
  "blocker.DiskFull":
    "요금제가 주는 디스크를 가득 채워 작업 공간이 중지되었습니다",

  "botScreen.dontPause": "일시 중지하지 않기",
  "botScreen.startWorkspace": "작업 공간 다시 시작",
  "botScreen.workspaceAsked":
    "작업 공간을 다시 시작하라고 garam에 요청했습니다. 장소가 이 요청을 읽으면 시작됩니다.",
  "botScreen.gone": "이 봇은 더 이상 이 PC에 없습니다.",
  "botScreen.changeWaits": "봇의 변경은 이 작업이 끝나기를 기다립니다.",
  "botScreen.cancelChange": "변경 취소",
  "botScreen.stopTask": "작업을 지금 중지…",
  "botScreen.resume": "다시 시작",
  "botScreen.done": "완료",
  "botScreen.failed": "실패",
  "botScreen.cancelled": "취소됨",
  "botScreen.ended": "종료됨",

  "place.downTitle": "이 PC의 봇이 실행되고 있지 않습니다",
  "place.downBody":
    "이 PC의 garam 봇 서비스가 멈췄습니다. 다른 곳의 봇은 영향을 받지 않으며 작업도 잃지 않습니다. 메시지는 서비스가 다시 돌아올 때까지 대기합니다.",
  "place.starting": "시작하는 중…",
  "place.start": "서비스 시작",
  "place.whatHappened": "무슨 일이 있었나요?",
  "place.passwordOnce": "비밀번호를 한 번 묻습니다.",
  "place.systemStateBody":
    "이 PC에 garam 봇 서비스의 이전 설치에서 쓰던 봇이 있습니다. 내 계정으로 옮기거나 옮기지 않고 시작하세요. 어느 쪽이든 이전 봇은 지워지지 않습니다.",
  "place.moveSystemState": "옮기기",
  "place.leaveSystemState": "옮기지 않고 시작",
  "place.moveAsksPassword": "옮길 때 관리자 비밀번호를 한 번 요청합니다.",
  "place.systemStateFound":
    "이전 설치의 봇이 봇 화면에서 답을 기다리고 있습니다.",
  "place.startFromTerminal": "{reason} 터미널에서 직접 시작할 수 있습니다:",
  "place.noPkexec": "이 PC에서는 비밀번호를 요청할 수 없습니다.",
  "place.refused": "비밀번호가 받아들여지지 않았습니다.",
  "place.startFailed": "서비스를 시작하지 못했습니다: {detail}.",
  "place.notAdmittedTitle": "이 계정으로는 이 PC의 봇을 볼 수 없습니다",
  "place.notAdmittedBody":
    "이 PC의 봇은 서비스가 허용한 계정과 공유됩니다. 비밀번호로 {user} 계정을 허용해 주세요.",
  "place.allowing": "허용하는 중…",
  "place.tryAgain": "다시 시도",
  "place.allow": "이 계정 허용",
  "place.allowFailed": "계정을 허용하지 못했습니다: {detail}.",
  "place.updateDaemonTitle":
    "이 PC를 보려면 garam 봇 서비스를 업데이트해 주세요",
  "place.updateAppTitle": "이 PC를 보려면 garam을 업데이트해 주세요",
  "place.daemonOlder":
    "이 PC의 garam 봇 서비스가 너무 오래되어 이 앱에서 읽을 수 없습니다. 봇은 그동안 계속 작동합니다.",
  "place.appOlder":
    "이 PC의 garam 봇 서비스가 업데이트되어 이 앱에서 읽을 수 없습니다. 봇은 그동안 계속 작동합니다.",
  "place.installDaemon":
    "이 앱을 설치한 방법 그대로 더 새로운 {package} 패키지를 설치한 뒤, 서비스를 다시 시작해 주세요.",
  "place.installApp":
    "이 앱을 설치한 방법 그대로 더 새로운 {package} 패키지를 설치한 뒤, garam을 다시 열어 주세요.",
  "place.checking": "확인하는 중…",
  "place.checkAgain": "다시 확인",
  "place.details": "자세히",
  "place.copy": "복사",
  "place.copied": "복사됨",
  "place.copyFailed": "복사하지 못했습니다",

  "isolation.label": "격리",
  "isolation.isolated": "격리됨: 이 봇만의 microVM에서 일합니다.",
  "isolation.asIs": "PC에 그대로: 이 PC를 다른 봇과 함께 씁니다.",
  "isolation.unknown":
    "알 수 없음: 이 PC가 어떻게 분리되어 있는지 알려 주지 않습니다.",
  "isolation.sharedKernel": "이 PC의 커널을 함께 씁니다.",
  "isolation.developerMode":
    "개발자 모드가 켜져 있습니다: PC의 파일과 다른 봇의 폴더가 보입니다.",
  "isolation.developerModeUnknown":
    "데몬이 개발자 모드가 켜져 있는지 알려 주지 않아 샌드박스를 보증할 수 없습니다.",
  "isolation.unreadable": "격리 상태를 읽지 못했습니다: {reason}",
  "isolation.mixed":
    "이 봇은 {count}개 조직의 자료를 다뤘습니다. 막는 것은 없습니다. 한 조직에서 알게 된 것이 다른 조직의 일에 나타날 수 있다는 점을 염두에 두세요.",
  "isolation.mixedUnreadable":
    "여러 조직의 자료를 다뤘는지 읽지 못했습니다: {reason}",
  "work.tab": "작업",
  "settings.tab": "설정",
  "work.inProgress": "진행 중",
  "work.upNext": "다음",
  "work.done": "완료",
  "work.steps": "{count}단계",
  "work.today": "오늘",
  "work.tomorrow": "내일",
  "work.panel": "{name}의 작업과 설정",
  "settings.memoryForget": "잊기",
  "settings.memoryForgetFailed": "잊지 못했습니다: {reason}",
  "settings.memoryState.daemonOlder":
    "데몬이 너무 오래되어 기억을 읽을 수 없습니다.",
  "settings.memoryState.noHome":
    "이 봇은 앱이 읽을 수 있는 기억을 두지 않습니다.",
  "settings.memoryState.stopped": "봇이 일시 중지되어 기억을 읽을 수 없습니다.",
  "settings.memoryState.tooLarge": "기억이 너무 커서 보여 줄 수 없습니다.",
  "settings.memoryState.forbidden": "이 봇의 기억을 읽을 권한이 없습니다.",
  "settings.memoryState.changed":
    "그 사이 줄이 바뀌었습니다. 다시 읽어 주세요.",
  "settings.memoryState.notFound": "그 기억은 더 이상 없습니다.",
  "work.quote": "채팅에 인용",
  "work.stepTool": "{tool} 사용",
  "work.stepAnswer": "{name}: {body}",
  "work.stepStart": "시작함",
  "work.readFailed": "작업을 읽지 못했습니다: {reason}",
  "botChat.message": "{name}에게 메시지",
  "botChat.send": "보내기",
  "botChat.readFailed": "채팅을 읽지 못했습니다: {reason}",
  "botChat.sendFailed": "보내지 못했습니다: {reason}",
  "botChat.title": "{name}과의 채팅",
  "botScreen.pauseButton": "일시 중지",
  "settings.memory": "기억",
  "settings.model": "모델",
  "settings.workspace": "작업 공간",
  "settings.access": "접근",
  "settings.stop": "멈추기 또는 지우기",
  "settings.memoryNone": "아직 기억한 것이 없습니다",
  "settings.memoryFailed": "기억을 읽지 못했습니다: {reason}",
  "settings.restart": "다시 시작…",
  "settings.delete": "지우기…",
  "delete.title": "{name}을(를) 지울까요?",
  "delete.action": "{name} 지우기",
  "delete.working": "지우는 중…",
  "delete.body":
    "{name}은(는) 작업이 끝나면 지침과 기억과 함께 이 PC에서 사라집니다.",
  "delete.tooOld":
    "데몬이 오래되어 작업이 끝나기를 기다리지 못해 {name}을(를) 그대로 두었습니다.",
};
