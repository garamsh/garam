import type { farEn } from "./messages.far.en";

export const farKo: Record<keyof typeof farEn, string> = {
  "far.pcOff": "{name} 꺼짐",
  "far.willSend": "{name}{ga} 켜지면 보냅니다",
  "far.sending": "보내는 중…",
  "far.takeBack": "되돌리기",
  "far.undelivered": "{name}에 전달하지 못했습니다",
  "far.refused": "{name}{ga} 받지 않았습니다",
  "far.older": "이전 메시지",
  "far.rest": "나머지 보기",
  "far.files": "파일 {count}개, {name}에 있습니다",
  "far.filesOne": "파일 1개, {name}에 있습니다",
  "far.kept": "여기의 내용은 {name}에서만 읽습니다",
  "far.answerThere": "{name}에서 답해 주세요",
  "far.answered": "답했습니다",
  "far.failed": "하지 못했습니다: {reason}",
  "far.offTitle": "{name}{ga} 꺼져 있습니다",
  "far.offLine": "켜지면 그 PC의 봇과 채팅이 여기에 보입니다.",
  "far.use": "다른 PC의 봇 쓰기",
  "far.lost": "전달하지 못한 글",
  "far.lostCount": "{count}개",
  "far.forget": "지우기",
};
