import type { chatEn } from "./messages.chat.en";

// The words of Chat, its dialogs and what waits for the owner, in
// Korean. Merged into `ko` in messages.ko.ts.
export const chatKo: Record<keyof typeof chatEn, string> = {
  "chat.list": "채팅 목록",
  "chat.new": "새 채팅",
  "chat.noMatch": "일치하는 봇이 없습니다",
  "chat.bots": "봇",
  "chat.chats": "채팅",
  "chat.working": "작업 중",
  "chat.manage": "{name} 채팅 관리",
  "chat.rename": "이름 바꾸기",
  "chat.name": "채팅 이름",
  "chat.save": "저장",
  "chat.archive": "보관",
  "chat.unarchive": "보관 해제",
  "chat.archived": "보관함",
  "chat.select": "선택",
  "chat.picked": "{count}개 선택",
  "chat.delete": "삭제",
  "chat.deleting": "삭제하는 중…",
  "chat.deleteTitle": "{name} 채팅을 삭제할까요?",
  "chat.deleteTitleMany": "채팅 {count}개를 삭제할까요?",
  "chat.deleteLine":
    "글과 파일이 영구히 지워집니다. 봇의 기억과 문서는 남습니다.",
  "chat.deleteFailed": "다 지우지 못했습니다: {reason} 다시 시도하세요.",
  "chat.deleteSomeFailed":
    "채팅 {count}개를 지우지 못했습니다. 다시 시도하세요.",
  "chat.deleteKept":
    "글과 파일은 지웠습니다. {engine}의 대화 기록은 남아 있습니다.",
  "chat.deleteKeptRemoved":
    "지운 봇의 엔진 대화 기록은 이 PC에 남을 수 있습니다.",
  "chat.ok": "확인",
  "chat.gone": "지운 봇",
  "chat.unread": "읽지 않은 메시지 {count}개",
  "chat.to": "받는 이",
  "chat.nameBot": "봇 이름",
  "chat.unpick": "{name} 빼기",
  "chat.cancel": "취소",
  "chat.start": "채팅 시작",
  "chat.newAbout": "채팅할 봇을 고릅니다.",
  "chat.newBot": "새 봇",
  "chat.noneTitle": "아직 대화할 봇이 없습니다",
  "chat.noClaudeCode":
    "이 PC에 Claude Code가 없어 {name} 봇이 답할 수 없습니다.",
  "chat.noSandbox":
    "{name} 봇은 작업 공간이 없습니다. 이 PC의 샌드박스가 막혀 있습니다. 고급에서 이유를 확인하세요.",
  "chat.tryAgain": "다시 시도",
  "chat.missing": "{name} 봇이 더 이상 없습니다.",
  "chat.clusterFailed":
    "{organization} 클러스터의 봇을 읽지 못했습니다: {reason}",
  "chat.whereFailed": "봇이 실행되는 위치를 읽지 못했습니다: {reason}",
  "chat.enginesFailed": "사용할 수 있는 엔진을 읽지 못했습니다: {reason}",
  "chat.workingFailed": "작업 중인 봇을 읽지 못했습니다: {reason}",
  "chat.chatsFailed": "채팅을 읽지 못했습니다: {reason}",
  "chat.hereFailed": "이곳에 누가 있는지 읽지 못했습니다: {reason}",

  "activity.title": "활동",
  "activity.queued": "차례를 기다리는 중",
  "activity.worked": "{time} 작업",
  "activity.steps": "도구 {count}번 사용",
  "activity.answers": "다른 봇의 답 {count}개",
  "activity.used": "{tool} 사용",
  "activity.answered": "{name}: {body}",
  "activity.seconds": "{count}초",
  "activity.minutes": "{minutes}분 {seconds}초",
  "transcript.today": "오늘",
  "transcript.title": "대화",
  "transcript.files": "파일",
  "transcript.said": "{name}의 말",
  "transcript.copy": "복사",
  "transcript.reply": "답장",
  "transcript.quoteGone": "지워진 메시지",
  "conversation.unreply": "답장 취소",
  "transcript.actions": "메시지 메뉴",
  "transcript.failed": "{name}이(가) 이 메시지에 답하지 못했습니다.",
  "transcript.noAnswer": "답을 받지 못했습니다.",
  "transcript.noAnswerYet": "아직 답이 없습니다.",
  "transcript.sendAgain": "다시 보내기",

  "waiting.useConnector": "{name}이(가) {connector} 커넥터의 사용을 요청합니다",
  "waiting.asksFor":
    "{name}이(가) {resource}에 대한 {action} 권한을 요청합니다",
  "waiting.refuse": "거부",
  "waiting.grant": "허용",
  "waiting.refuseFailed": "요청을 거부하지 못했습니다: {reason}",
  "waiting.grantFailed": "요청을 허용하지 못했습니다: {reason}",

  "ask.busy": "지금 작업을 진행하는 중입니다.",
  "ask.idle": "지금 보고된 작업이 없습니다.",
  "ask.doing": "지금 하는 일 · {age}",
  "ask.cancel": "취소",

  "age.minutes": "{count}분",
  "age.hours": "{count}시간",
  "age.days": "{count}일",

  "restart.title": "{name}을(를) 다시 시작할까요?",
  "restart.action": "{name} 다시 시작",
  "restart.working": "다시 시작하는 중…",
  "restart.cutsOff":
    "다시 시작하면 이 작업이 중단되고 처음부터 다시 시작합니다. 아직 저장하거나 게시하지 않은 작업은 사라집니다.",
  "restart.idle": "멈춘 뒤 몇 초 후에 다시 시작합니다.",

  "pause.title": "{name}을(를) 일시 중지할까요?",
  "pause.now": "지금 일시 중지",
  "pause.afterTask": "이 작업 후 일시 중지",
  "pause.when": "일시 중지 시점",
  "pause.afterLabel": "이 작업 후",
  "pause.afterDetail": "작업을 마친 뒤 새 작업을 받지 않습니다.",
  "pause.nowLabel": "지금",
  "pause.nowDetail":
    "작업 도중에 멈춥니다. 아직 저장하거나 게시하지 않은 작업은 사라집니다.",
  "pause.tooOld":
    "일시 중지되지 않았습니다. 이 PC의 garam 봇 서비스가 너무 오래되어 작업 후 일시 중지를 지원하지 않습니다. 대신 지금 일시 중지할 수 있습니다.",
  "pause.note":
    "일시 중지된 동안 {name}에게 보낸 메시지는 받은편지함에서 기다립니다. 언제든 다시 시작할 수 있습니다.",
  "pause.willPause": "{name}은(는) 이 작업 후 일시 중지됩니다",
  "pause.isPaused": "{name}은(는) 일시 중지되었습니다",
};
