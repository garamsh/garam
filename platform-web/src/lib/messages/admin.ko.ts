// The words of Admin's overview in Korean: a record of every English word.
import type { adminEn } from "./admin.en";

export const adminKo: Record<keyof typeof adminEn, string> = {
  "admin.overview.title": "개요",
  "admin.overview.pageTitle": "개요 — garam",
  "admin.overview.inviteMember": "사람 초대",
  "admin.overview.inviteBot": "봇 초대",
  "admin.overview.stats": "조직 현황",
  "admin.overview.people": "사람",
  "admin.overview.peopleWaiting": "수락 대기 {count}건",
  "admin.overview.bots": "봇",
  "admin.overview.botsRegistered": "구성원이 등록한 봇 {count}개",
  "admin.overview.requests": "요청",
  "admin.overview.requestsDetail":
    "등록 신청 {applications}건, 생성 요청 {asked}건",
  "admin.overview.products": "제품",
  "admin.overview.productsOpen": "진행 중인 항목 {count}개",
  "admin.overview.needs": "확인이 필요해요",
  "admin.overview.needsNone": "기다리는 일이 없어요.",
  "admin.overview.applied": "{owner}님이 {bot} 등록을 신청했어요",
  "admin.overview.appliedDetail": "실행 위치: {place} · {isolation}",
  "admin.overview.invitation": "{role} 역할 초대가 아직 수락되지 않았어요",
  "admin.overview.invitationDetail": "{when}에 보냄",
  "admin.overview.review": "검토",
  "admin.overview.open": "열기",
  "admin.overview.unreachable":
    "garam이 응답하지 않았어요. 잠시 후 다시 시도해 주세요.",
  "admin.overview.partRefused": "{subject}을(를) 볼 수 없어요.",
  "admin.overview.subject.members": "이 조직의 구성원",
  "admin.overview.subject.invitations": "대기 중인 초대",
  "admin.overview.subject.bots": "봇",
  "admin.overview.subject.registrations": "봇 등록 내역",
  "admin.overview.subject.requests": "봇 생성 요청",
  "admin.overview.subject.products": "제품",
  "admin.overview.noActivity":
    "garam은 아직 활동 기록을 남기지 않아 여기에 표시하지 않아요.",
};
