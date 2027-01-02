import { prefixed } from "./prefixed";
import { coworkWordsKo } from "./cowork/messages.coworkUi.ko";
import { botsKo } from "./bots/messages.bots.ko";
import { chatKo } from "./chat/messages.chat.ko";
import { farKo } from "./far/messages.far.ko";
import { canvasKo } from "./cowork/messages.canvas.ko";
import { coworkKo } from "./cowork/messages.cowork.ko";
import type { Word } from "./messages.en";
import { inboxKo } from "./inbox/messages.inbox.ko";
import { emailKo } from "./inbox/messages.email.ko";
import { tasksKo } from "./tasks/messages.tasks.ko";
import { arrivalsKo } from "./inbox/messages.arrivals.ko";
import { enginesKo } from "./engines/messages.engines.ko";
import { linuxKo } from "./linux/messages.linux.ko";
import { settingsKo } from "./settings/messages.settings.ko";
import { seatsKo } from "./teams/messages.seats.ko";
import { orgKo } from "./orgs/messages.org.ko";
import { frameKo } from "./frame/messages.frame.ko";
import { shellKo } from "./menu/messages.shell.ko";
import { storeKo } from "./store/messages.store.ko";
import { taskWordsKo } from "./cowork/messages.tasks.ko";
import { commentWordsKo } from "./cowork/messages.comments.ko";

// The app's words in Korean. Every word of the English is here, which
// the type checks.
export const ko: Record<Word, string> = {
  "menu.chat": "채팅",
  "menu.products": "제품",
  "menu.mybots": "내 봇",
  "menu.documents": "내 문서",
  "menu.skills": "스킬",
  "menu.teams": "팀",
  "menu.tasks": "태스크",
  "team.reading": "팀을 읽는 중…",
  "menu.bots": "봇",
  "chat.myBot": "내 봇",
  "chat.moreTeams": "외 {count}",
  "menu.people": "사람",
  "menu.inbox": "인박스",
  "menu.store": "스토어",

  "shell.mine": "내 공간",
  "shell.organization": "조직",
  "shell.you": "나",
  "shell.joinOrg": "조직 참여 또는 만들기",
  "shell.newOrg": "새 조직",
  "shell.back": "뒤로",
  "shell.resizeMenu": "메뉴 너비",
  "shell.settings": "설정",
  "shell.console": "가람 콘솔",
  "shell.menu": "메뉴",
  "shell.switchOrg": "{name}, 조직 바꾸기",
  "shell.search": "찾기",
  "commands.title": "명령",
  "commands.viewAs": "보기: {view}",
  "commands.findInCowork": "찾기, 이동, 만들기…",
  "commands.find": "페이지, 봇, 사람, 설정 찾기",
  "commands.found": "찾은 것",
  "commands.none": "찾은 것이 없습니다",
  "commands.pages": "페이지",
  "commands.bots": "봇",
  "commands.people": "사람",
  "commands.settings": "설정",
  "commands.goTo": "바로 가기",

  "account.signIn": "로그인",
  "account.account": "계정",
  "account.noOrganization": "조직 없음",
  "account.signOut": "로그아웃",

  "aiAccounts.forbidden": "이 PC의 소유자만 계정에 로그인할 수 있습니다.",
  "aiAccounts.signIn": "로그인",
  "aiAccounts.signInAgain": "다시 로그인",
  "aiAccounts.code": "코드 붙여넣기",
  "aiAccounts.console": "Claude Console 계정으로 로그인",
  "aiAccounts.consoleBilled": "쓴 만큼 요금이 나갑니다",
  "aiAccounts.consoleName": "Console",
  "aiAccounts.consoleOlder":
    "이 PC의 garam-bot을 업데이트하면 Console 계정으로 로그인할 수 있습니다.",
  "aiAccounts.subscription": "Claude 구독으로 로그인",
  "aiAccounts.openAgain": "브라우저 다시 열기",
  "aiAccounts.useCode": "안 되면 코드로 로그인",
  "aiAccounts.codeNotSent": "코드를 보내지 못했습니다. 다시 보내 주세요.",
  "aiAccounts.wrongCode": "코드가 맞지 않습니다",
  "aiAccounts.signInFailed": "로그인하지 못했습니다",
  "aiAccounts.signInUnsupported": "이 로그인은 지금 쓸 수 없습니다",
  "aiAccounts.needed": "{engine} 로그인이 필요합니다",
  "help.menu": "도움말",
  "help.get": "도움말 보기",
  "help.keywords": "도움말 문의",
  "aiAccounts.old": "Claude Code 업데이트가 필요합니다",
  "aiAccounts.oldHow":
    "터미널에서 claude update를 실행하면 봇이 이어서 답합니다.",
  "aiAccounts.settingsNeeded": "로그인 필요",
  "aiAccounts.add": "계정 추가",
  "aiAccounts.ofPc": "이 PC의 로그인",
  "aiAccounts.risk":
    "봇이 이 로그인을 읽을 수 있습니다. 싫으면 API 키를 쓰세요.",
  "aiAccounts.apiKey": "API 키",
  "aiAccounts.inUse": "사용 중",
  "aiAccounts.use": "전환",
  "aiAccounts.cloudLeave": "그만 쓰기",
  "aiAccounts.cloudGone":
    "Claude Code 설정에 이 클라우드가 없거나 읽을 수 없어 봇이 기다립니다.",
  "aiAccounts.cloudNext":
    "Claude Code 설정이 이제 {next}를 가리킵니다. 전환할 때까지 봇은 기다립니다.",
  "aiAccounts.cloudEveryModel":
    "봇은 설정에 적힌 모델뿐 아니라 이 클라우드 계정의 모든 모델을 쓸 수 있습니다.",
  "aiAccounts.cloudSignIn":
    "이 클라우드의 로그인이 끝나 봇이 일할 수 없습니다.",
  "aiAccounts.cloudSignInSelf":
    "이 클라우드의 로그인이 끝났습니다. 터미널에서 그 클라우드의 도구로 다시 로그인하세요.",
  "aiAccounts.cloudUnusable.sign_in":
    "쓸 수 없음: {setting}의 로그인 방식은 앱이 쓰지 않습니다.",
  "aiAccounts.cloudUnusable.address":
    "쓸 수 없음: {setting} 설정이 요청을 다른 주소로 보냅니다.",
  "aiAccounts.cloudUnusable.several":
    "쓸 수 없음: {setting} 설정이 다른 클라우드나 방식을 함께 가리킵니다.",
  "aiAccounts.cloudUnusable.region":
    "쓸 수 없음: {setting}에 쓸 수 있는 지역이 없습니다.",
  "aiAccounts.cloudUnusable.project":
    "쓸 수 없음: {setting}에 쓸 수 있는 프로젝트가 없습니다.",
  "aiAccounts.cloudUnusable.region_unsupported":
    "쓸 수 없음: {setting}의 지역은 지원하지 않습니다.",
  "aiAccounts.cloudUnusable.credentials":
    "쓸 수 없음: {setting}의 자격 증명은 앱이 쓰지 않습니다.",
  "aiAccounts.cloudUnusable.model": "쓸 수 없음: 설정에 모델이 없습니다.",
  "aiAccounts.ofBot": "AI 계정",
  "aiAccounts.kept": "이 봇은 이 계정만 씁니다",
  "aiAccounts.keptSeveral": "이 봇은 정해 둔 계정만 씁니다",
  "aiAccounts.keptGone": "이 봇에 정해 둔 계정이 지워졌습니다",
  "aiAccounts.follow": "사용 중인 계정 따르기",
  "aiAccounts.following": "바꾸는 중",
  "aiAccounts.more": "{account} 더 보기",
  "aiAccounts.move": "{account} 순서 바꾸기",
  "aiAccounts.up": "위로",
  "aiAccounts.down": "아래로",
  "aiAccounts.remove": "연결 끊기",
  "aiAccounts.removeTitle": "{account} 연결을 끊을까요?",
  "aiAccounts.removeWarning": "이 계정의 로그인이 이 PC에서 지워집니다.",
  "aiAccounts.cancel": "취소",
  "aiAccounts.autoRegistered": "조직 자리에 등록한 봇에도 적용됩니다.",
  "aiAccounts.cloudRegistered":
    "전환하면 조직 자리에 등록한 봇도 이 클라우드를 씁니다.",
  "aiAccounts.auto": "한도에 닿으면 다음 계정으로 전환",
  "aiAccounts.autoAsk": "켜면 한도에 닿았을 때 다음 계정으로 이어서 일합니다.",
  "aiAccounts.openaiTerms":
    "OpenAI 약관은 사용 제한을 피해 가는 것을 금지합니다.",
  "aiAccounts.turnOn": "켜기",
  "aiAccounts.fiveHour": "5시간",
  "aiAccounts.week": "주간",
  "aiAccounts.month": "월간",
  "aiAccounts.resets": "{time} 풀림",
  "aiAccounts.asOf": "{time} 기준",
  "aiAccounts.limited": "한도에 닿음",
  "aiAccounts.command": "이 PC의 터미널에서 “{command}”로 로그인하세요.",
  "aiAccounts.loadFailed": "계정을 불러오지 못했습니다",
  "aiAccounts.changeFailed": "바꾸지 못했습니다. 다시 해 주세요.",
  "aiAccounts.retry": "다시 시도",
  "aiAccounts.openRecords": "옮기지 못한 기록 폴더 열기",
  "aiAccounts.openRecordsFailed": "폴더를 열지 못했습니다.",
  "transcript.notBegun": "시작하지 않음. 이 PC에서 새로 써 주세요",
  "transcript.noSandbox":
    "격리 없이 실행되어 멈췄습니다. 이 PC에서 새로 써 주세요",
  "transcript.byAutomation": "자동화로 시작했습니다: {task}",
  "transcript.automationOnLogin":
    "봇이 이제 로그인으로 돌아 자동화를 멈췄습니다",
  "transcript.woke": "{names}의 {what}를 보고 시작했습니다",
  "transcript.woke.stopped": "멈춰 있어 시작하지 않습니다: {names}의 {what}",
  "transcript.woke.unnamed": "{what}를 보고 시작했습니다",
  "transcript.woke.stopped.unnamed": "멈춰 있어 시작하지 않습니다: {what}",
  "transcript.woke.wait": "기다림이 끝나 시작했습니다",
  "transcript.woke.andWait": "{seen} (기다림도 끝났습니다)",
  "transcript.woke.workers": "작업자 {names}의 소식을 보고 시작했습니다",
  "transcript.woke.meeting": "{title} 회의가 시작해 시작했습니다",
  "transcript.woke.idle":
    "7일 동안 아무도 말을 걸지 않아 작업자 {name}을(를) 내보냈습니다",
  "transcript.woke.switched": "격리가 바뀌어 깨우지 않고 끝난 기다림: {waits}",
  "transcript.woke.message": "메시지 1개",
  "transcript.woke.messages": "메시지 {count}개",
  "transcript.woke.task": "태스크 변화 1개",
  "transcript.woke.tasks": "태스크 변화 {count}개",
  "transcript.woke.both": "{messages}와 {tasks}",
  "transcript.signInLost": "로그인이 끊겨 멈췄습니다",
  "transcript.balanceEmpty":
    "이 키의 잔액이 부족합니다. 충전한 뒤 다시 보내 주세요.",
  "transcript.orgBalanceEmpty":
    "이 봇이 쓰는 API 크레딧이 부족해 답하지 못했습니다. 조직의 관리자에게 알려 주세요",
  "transcript.orgKeyRefused":
    "이 봇이 쓰는 키가 거절되어 답하지 못했습니다. 조직의 관리자에게 알려 주세요",
  "transcript.orgUsageLimit":
    "이 봇의 AI가 사용 한도에 닿아 답하지 못했습니다. 나중에 다시 보내 주세요",
  "transcript.keyRefused": "이 키로는 쓸 수 없습니다.",
  "transcript.changeKey": "키 바꾸기",
  "transcript.keyLimit":
    "이 봇이 쓰는 키의 하루 한도를 다 써서 답하지 못했습니다",
  "transcript.keysUnread": "아직 키를 읽지 못해 기다리고 있습니다",
  "transcript.keyNotFound": "저장한 키를 찾지 못해 기다리고 있습니다",
  "transcript.keyNotUsable": "지금 이 봇이 쓸 수 없는 키라서 기다리고 있습니다",
  "transcript.noKey": "이 봇에게 준 키가 없어 기다리고 있습니다",
  "transcript.noModelOrKey":
    "모델 키로만 일하는 봇이라 기다리고 있습니다. 모델 키를 주거나 무료 모델을 고르세요",
  "transcript.engineUnanswered": "AI가 답하지 않아 다시 확인하고 있습니다",
  "transcript.organizationUnreached":
    "조직의 봇입니다. garam.sh에 연결되지 않아 기다리고 있습니다",
  "transcript.organizationSignedOut":
    "조직의 봇입니다. garam.sh에 로그인하면 시작합니다",
  "transcript.organizationRefused":
    "시작하지 않음. 지금은 조직이 이 봇의 일을 허용하지 않습니다",
  "transcript.organizationStopped":
    "시작하지 않음. 조직에서 이 일을 멈췄습니다",
  "transcript.restarted": "다시 시작함",
  "transcript.stoppedForMemory": "메모리가 모자라 명령을 멈췄습니다",
  "transcript.outOfMemory": "메모리가 모자라 작업을 멈췄습니다",
  "transcript.forgot": "이 채팅의 오래된 부분은 봇이 더는 기억하지 못합니다",
  "transcript.movedTo": "{account} 계정으로 전환했습니다",
  "transcript.usageLimit": "사용 한도를 다 써서 기다리고 있습니다",
  "transcript.usageLimitUntil":
    "사용 한도를 다 써서 기다리고 있습니다. {time}에 이어서 하겠습니다",
  "claude.invalid": "코드가 한 줄이 아닙니다. 확인한 뒤 다시 시도하세요.",
  "newBot.accountLogin":
    "이 봇은 이 PC의 {engine} 계정으로 일합니다. 아직 로그인하지 않았다면 설정의 AI 계정에서 로그인하세요.",
  "newBot.openAccounts": "AI 계정 열기",
  "newBot.runsOnKey":
    "{engine} 봇은 로그인이 아니라 모델 키로 일합니다. opencode의 무료 모델은 키가 없어도 됩니다.",
  "newBot.engineLogin":
    "이 봇은 직접 쓰실 때와 같은 이 PC의 {engine} 로그인을 씁니다. 아직 로그인하지 않았다면 이 PC에서 “{command}”를 실행하세요.",
  "settings.permissions": "권한",
  "settings.connectors": "커넥터",

  "look.languageFailed": "언어를 바꾸지 못했습니다: {reason}",

  "notifications.chats": "채팅",
  "notifications.chatsHint": "봇이 나에게 글을 쓰거나 답할 때.",
  "notifications.faults": "봇 문제",
  "notifications.faultsHint": "봇이 응답하지 않거나 시작하지 못할 때.",
  "notifications.readFailed": "알림 설정을 읽지 못했습니다: {reason}",
  "notifications.changeFailed": "알림 설정을 바꾸지 못했습니다: {reason}",
  "advanced.updates": "업데이트",
  "advanced.checks": "garam.sh에서 새 버전 확인",
  "advanced.checking": "확인하는 중…",
  "advanced.checkFailed": "새 버전을 확인하지 못했습니다: {reason}",
  "advanced.devBuild": "개발용 빌드라서 garam.sh에 묻지 않습니다.",
  "advanced.newest": "최신 버전입니다.",
  "advanced.available": "garam {latest}을(를) 받을 수 있습니다.",
  "advanced.download": "garam.sh에서 받기",
  "advanced.checkNow": "지금 확인",
  "advanced.daemon": "garam 봇 서비스",
  "advanced.daemonReading": "garam 봇 서비스를 읽는 중…",
  "advanced.daemonUnisolated": "격리 안 된 봇: {names}",
  "advanced.daemonBehind":
    "아직 이전 버전으로 일하는 봇: {names}. 새 버전이 문제없이 돌면, 하던 일을 마친 뒤 바뀝니다.",
  "advanced.daemonVersion": "버전 {version}",
  "advanced.providerReady": "{name}: 준비됨",
  "advanced.providerNotReady": "{name}: 준비되지 않음 ({reason})",
  "advanced.providerNotReadyBare": "{name}: 준비되지 않음",
  "advanced.daemonDown": "서비스를 읽지 못했습니다: {reason}",
  "advanced.daemonStart": "서비스 시작",
  "advanced.daemonStarting": "시작하는 중…",
  "advanced.daemonStartFailed": "서비스를 시작하지 못했습니다: {reason}",
  "advanced.daemonNotAdmitted":
    "{user} 계정은 서비스를 쓸 수 없습니다. 봇 화면에서 이 계정을 허용하세요.",
  "advanced.daemonOlder":
    "서비스가 이 앱보다 오래되었습니다. garam 봇 서비스를 업데이트하세요.",
  "advanced.daemonNewer":
    "이 앱이 서비스보다 오래되었습니다. garam을 업데이트하세요.",
  "advanced.daemonRefresh": "다시 읽기",
  "advanced.botsMemory": "모든 봇의 메모리 상한",
  "advanced.botsMemoryDetail":
    "봇이 함께 쓰는 메모리입니다. 지금보다 낮추면 쓰는 양이 줄면서 적용됩니다.",
  "advanced.botsMemorySize": "{size} GiB",
  "advanced.botsMemoryDefault": "{size} (기본값)",
  "advanced.botsMemoryFailed": "상한을 바꾸지 못했습니다: {reason}",
  "advanced.unlimitedNoRunnerUnit":
    "이 PC에서는 상한을 걸지 못합니다. 봇의 작업을 따로 나눌 유닛이 없습니다.",
  "advanced.unlimitedNotDelegated":
    "이 PC에서는 상한을 걸지 못합니다. 봇의 유닛에 제어 그룹이 위임되지 않았습니다.",
  "advanced.unlimitedNoMemoryController":
    "이 PC에서는 상한을 걸지 못합니다. 사용자 서비스에 메모리 컨트롤러가 없습니다.",
  "advanced.unlimitedNotInBotsSlice":
    "모든 봇을 합한 상한은 걸지 못합니다. 봇의 유닛이 garam의 묶음 밖에 있습니다.",
  "advanced.unlimitedRefused":
    "일부 상한을 걸지 못합니다. 시스템이 받아들이지 않았습니다.",
  "advanced.unlimitedOther": "이 PC에서는 상한을 걸지 못합니다: {reason}",
  "earlier.title": "개발자 모드가 없어졌습니다",
  "earlier.ask": "어느 봇을 격리 없이 실행할까요?",
  "earlier.alreadyOff":
    "{names}은(는) 이미 격리 없이 실행 중입니다. 모두 격리해 두면 격리를 켭니다.",
  "earlier.reaches":
    "격리를 끈 봇은 이 PC의 모든 파일과 로그인에 접근합니다. 다른 봇의 것도 포함됩니다.",
  "earlier.mayBeOff":
    "격리를 끄지 못했고 되돌리지도 못했습니다. 격리가 꺼진 봇이 있을 수 있으니 봇 설정에서 확인하고 켜 주세요. {reason}",
  "earlier.password": "고른 봇 전체에 암호를 한 번만 묻습니다.",
  "earlier.act": "격리 끄기",
  "earlier.keep": "모두 격리해 두기",
  "earlier.later": "나중에",
  "earlier.kept":
    "이전 버전의 garam을 이 PC에 다시 설치하면 남아 있는 개발자 모드 설정을 읽어 모든 봇의 격리를 끕니다.",
  "earlier.choose": "고르기…",
  "earlier.working": "바꾸는 중…",
  "earlier.refused": "암호를 입력하지 않아 아무것도 바뀌지 않았습니다.",
  "earlier.noPkexec": "이 PC에 pkexec가 없어 아무것도 바꾸지 않았습니다.",
  "earlier.needsSignIn":
    "{name}에는 자기 로그인이 먼저 필요합니다. 봇 화면에서 설정하거나 여기서는 빼 주세요.",
  "earlier.notAllowed": "{name}은(는) 격리 없이 실행할 수 없습니다.",
  "earlier.busy": "{name}이(가) 일하고 있거나 기다리는 일이 있습니다.",
  "earlier.failed": "바꾸지 못했습니다. {reason}",

  "profile.signIn": "로그인",
  "profile.disconnectedUnreached":
    "로그아웃했습니다. garam에 닿지 못해 garam에는 이 로그인이 남아 있습니다. 다른 기기의 목록이나 웹에서 끝낼 수 있고, 90일 동안 쓰지 않으면 저절로 끝납니다. 다시 쓰려면 로그인하세요.",
  "profile.ways.title": "로그인 방법",
  "profile.ways.google": "Google",
  "profile.ways.apple": "Apple",
  "profile.ways.email": "이메일",
  "profile.ways.emailPassword": "이메일과 비밀번호",
  "profile.ways.username": "사용자 이름",
  "profile.ways.other": "다른 방법",
  "profile.ways.addedOn": "{date} 연결",
  "profile.ways.connect": "연결",
  "profile.ways.disconnect": "연결 해제",
  "profile.ways.password": "비밀번호 변경",
  "profile.ways.named": "{way} {action}, 브라우저에서 열기",
  "profile.ways.readFailed": "로그인 방법을 읽지 못했습니다: {reason}",
  "profile.devices.browser": "브라우저",
  "profile.devices.app": "앱",
  "profile.devices.usedOn": "{date} 사용",
  "profile.devices.signedInOn": "{date} 로그인",
  "profile.devices.askTitle": "{name}에서 로그아웃할까요?",
  "profile.devices.askHere": "여기서 로그아웃됩니다.",
  "profile.devices.askHereRemote":
    "이 PC의 원격 사용 키와 기기 목록도 지워져, 휴대폰은 다시 연결해야 합니다.",
  "profile.devices.askElsewhere": "다음 요청부터 더는 쓸 수 없습니다.",
  "profile.devices.othersFailed":
    "기기 {count}곳에서 로그아웃하지 못했습니다. {reason}",
  "profile.devices.readFailed": "기기 목록을 읽지 못했습니다: {reason}",
  "profile.renameFailed": "이름을 변경하지 못했습니다: {reason}",

  "here.section": "조직 탈퇴",
  "here.title": "위험 구역",
  "here.leaveMembership": "{name}에서 탈퇴",
  "here.leaveMembershipAsk": "{name}에서 탈퇴하시겠습니까?",
  "here.leaveMembershipLoses":
    "모든 PC에서 {name}에 접근할 수 없게 되고 그룹과 프로젝트에서도 빠집니다. 다시 들어오려면 초대를 받아야 합니다. 이 PC의 봇과 문서는 그대로 남습니다.",
  "here.leaveMembershipConfirm": "탈퇴",
  "here.leaveMembershipFailed": "{name}에서 탈퇴하지 못했습니다: {reason}",
  "here.leftNotForgotten":
    "{name}에서 나갔지만 이 PC의 목록을 고치지 못했습니다: {reason}. 앱을 다시 열어 주세요.",
  "here.leaveShort": "탈퇴",
  "here.line": "탈퇴하면 모든 PC에서 접근할 수 없게 됩니다.",

  "join.createOnGaram": "garam.sh에서 만들기",
  "join.signInFirst": "조직을 보려면 로그인해 주세요.",
  "join.unread":
    "조직 목록을 읽지 못했습니다. 인터넷 연결을 확인하고 앱을 다시 열어 주세요.",

  "membership.title": "내 멤버십",
  "membership.role": "역할",
  "membership.joined": "이 PC에 더한 날",
  "membership.owner": "소유자",
  "membership.admin": "관리자",
  "membership.member": "구성원",

  "groups.groups": "그룹",
  "groups.title": "이 PC의 그룹",
  "groups.new": "새 그룹",
  "groups.lead":
    "그룹은 리더를 통해 움직입니다. 그룹이 관리하거나 소유하는 것은 리더가 다룹니다.",
  "groups.unreadable": "그룹을 읽지 못했습니다: {reason}",
  "groups.none": "아직 그룹이 없습니다.",
  "groups.leadOf": "리더: {name}",
  "groups.membersOf": "구성원: {names}",
  "groups.createFailed": "그룹을 만들지 못했습니다: {reason}",
  "groups.name": "이름",
  "groups.leadLabel": "리더",
  "groups.chooseLead": "리더 선택",
  "groups.members": "구성원",
  "groups.cancel": "취소",
  "groups.creating": "만드는 중…",
  "groups.create": "그룹 만들기",
  "groups.chooseWho": "대상 선택",
  "groups.participants": "참여자",
  "groups.leadShort": "그룹은 리더를 통해 움직입니다.",
  ...linuxKo,
  ...enginesKo,
  ...settingsKo,
  "error.app.unanswered": "제때 답이 없습니다",
  "error.task.assignee_changed":
    "담당자가 바뀌어 아무것도 공유하지 않았습니다.",
  "error.email.address_reserved":
    "메일 서비스가 쓰는 이름입니다. 다른 이름을 골라 주세요.",
  "error.email.address_used": "이미 쓴 이름입니다. 다른 이름을 골라 주세요.",
  "error.email.domain_state":
    "이 도메인의 메일이 멈췄습니다. 관리자가 도메인을 다시 확인해야 합니다.",
  "error.email.reader": "더한 사람 가운데 조직에 없는 사람이 있습니다.",
  "error.email.registration_ended": "봇이 더는 조직에 등록되어 있지 않습니다.",
  "error.email.settings_changed":
    "그사이 다른 사람이 바꿨습니다. 다시 보고 한 번 더 해 주세요.",
  "error.skill.changed": "본 뒤에 글이 바뀌었습니다. 다시 확인하세요.",
  "error.skill.tooMany": "스킬을 더 보관할 수 없습니다.",
  "error.skill.botFull": "봇에게 스킬을 더 줄 수 없습니다.",
  "error.skill.botFullReferred":
    "이 PC에서 어느 계정이든 켠 조직 스킬까지 더해, 봇에게 스킬을 더 줄 수 없습니다.",
  "error.skill.text":
    "스킬로 쓸 수 없는 글입니다. 이름은 100자, 본문은 64KB까지이고 보이지 않는 글자가 없어야 합니다.",
  "error.skill.textLine": "본문 {line}번째 줄에 보이지 않는 글자가 있습니다.",
  "error.skill.listOld": "목록을 다시 읽어야 추가할 수 있습니다.",
  "error.skill.notListed": "목록에서 빠진 스킬입니다.",
  "error.skill.address":
    "github.com의 저장소, 폴더 또는 SKILL.md 주소를 입력하세요.",
  "error.skill.githubNotFound": "그 주소에 공개된 것이 없습니다.",
  "error.skill.githubNoSkill": "그 주소에 SKILL.md가 없습니다.",
  "error.skill.githubWide":
    "저장소가 너무 커서 다 읽지 못합니다. 폴더 주소를 입력하세요.",
  "error.skill.githubLimited":
    "GitHub가 잠시 받지 않습니다. 몇 분 뒤에 다시 해 주세요.",
  "error.skill.githubUnreached": "GitHub에 연결하지 못했습니다.",
  "error.skill.tooBig": "스킬로 쓰기에는 파일이 너무 큽니다.",
  "error.skill.fileKind": ".md 또는 .txt 파일을 고르세요.",
  "error.skill.fileRead": "파일을 읽지 못했습니다.",
  "error.unreached.garam": "garam.sh에 닿지 못했습니다.",
  "error.unreached": "서버에 닿지 못했습니다.",
  "error.cloud.sign_in": "그 클라우드의 도구로 다시 로그인하세요.",
  "error.cloud.no_refresh":
    "Claude Code 설정에 이 클라우드에 로그인하는 명령이 없습니다.",
  "error.cloud.signing_in": "이 클라우드의 로그인이 이미 진행 중입니다.",
  "error.cloud.by_hand": "그 클라우드의 도구로 로그인하세요.",
  "error.cloud.unusable": "Claude Code의 클라우드 설정을 쓸 수 없습니다.",
  "error.secret.no_cloud":
    "Claude Code 설정에 봇이 쓸 수 있는 클라우드가 없습니다.",
  "error.secret.no_cloud_key": "그 클라우드의 도구로 로그인하세요.",
  "error.internal":
    "앱에 내부 오류가 발생했습니다. 앱을 다시 시작한 뒤 다시 시도하세요.",
  ...chatKo,
  ...farKo,
  ...botsKo,
  ...canvasKo,
  ...storeKo,
  ...inboxKo,
  ...emailKo,
  ...tasksKo,
  ...arrivalsKo,
  ...shellKo,
  ...frameKo,
  ...orgKo,
  ...seatsKo,
  ...coworkKo,
  ...prefixed("cowork.ui.", coworkWordsKo),
  ...prefixed("cowork.task.", taskWordsKo),
  ...prefixed("cowork.", commentWordsKo),
  "errand.read.tooMany": "읽게 될 사람이 너무 많아 허락할 수 없습니다.",
};
