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
    "한도를 모두 사용했습니다. 다음 달까지 봇은 중지된 상태로 유지됩니다.",
  "usage.close": "한도에 가까워졌습니다.",
  "usage.notices": "알림",
  "usage.warning": "경고",
  "usage.limit": "한도에 도달함",
  "usage.stopped": "봇이 중지됨",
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

  "botInbox.title": "{name}의 받은편지함",
  "botInbox.mailTo": "{name}에게 보내는 메일",
  "botInbox.mail": "메일",
  "botInbox.none": "아직 메일이 없습니다.",
  "botInbox.readFailed": "받은편지함을 읽지 못했습니다: {reason}",

  "instructions.title": "지침",
  "instructions.onThisPc": "이 PC에 저장된 지침입니다.",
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

  "botConversations.title": "{name}와(과) 다른 봇의 대화",
  "botConversations.list": "대화",
  "botConversations.none": "{name}은(는) 아직 다른 봇과 대화하지 않았습니다.",
  "botConversations.between": "{name}와(과) {other}",
  "botConversations.only": "{name}와(과) {other}만 여기에 쓸 수 있습니다.",
  "botConversations.readFailed": "대화를 읽지 못했습니다: {reason}",
  "botConversations.readOneFailed": "대화를 읽지 못했습니다: {reason}",

  "newBot.workerModel": "작업에 쓸 모델",
  "newBot.workerModelSame": "봇의 모델과 같게 합니다",
};
