// The words of an organization's Chat screen (ADR-0274), in Korean: a
// record of every English word, so one missing here fails the type
// check. The terms follow the desktop's Chat (`messages.chat.ko.ts`).
import type { chatEn } from "./chat.en";

export const chatKo: Record<keyof typeof chatEn, string> = {
  "chat.title": "채팅",
  "chat.pageTitle": "채팅 — garam",
  "chat.subject": "이 조직의 채팅",
  "chat.list": "채팅 목록",
  "chat.groups": "그룹",
  "chat.direct": "1:1",
  "chat.new": "새 채팅",
  "chat.newTo": "대화 상대",
  "chat.nobody": "이 조직에는 아직 다른 사람이 없습니다.",
  "chat.empty": "아직 채팅이 없습니다. 새 채팅으로 시작하세요.",
  "chat.choose": "목록에서 채팅을 선택하세요.",
  "chat.noMessages": "아직 메시지가 없습니다.",
  "chat.group": "그룹",
  "chat.messageTo": "{name}에게 메시지",
  "chat.messageToGroup": "#{name}에 메시지",
  "chat.send": "보내기",
  "chat.sending": "보내는 중…",
  "chat.refused": "보내지 못했습니다. 작성한 내용을 확인하세요.",
  "chat.unread": "읽지 않음 {count}",
  "chat.messages": "메시지",
  "chat.you": "나",
};
