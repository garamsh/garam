import type { settingsEn } from "./messages.settings.en";

// The words of the Settings screens that sit beyond the first ones, in
// Korean. Every word of settingsEn is here, which the type checks.
export const settingsKo: Record<keyof typeof settingsEn, string> = {
  "secrets.title": "비밀 값",
  "secrets.new": "새 비밀 값",
  "secrets.kept": "값은 이 컴퓨터의 키링에 보관되며 다시 표시되지 않습니다.",
  "secrets.unreadable": "비밀 값을 읽지 못했습니다: {reason}",
  "secrets.none": "아직 비밀 값이 없습니다.",
  "secrets.noKeyring":
    "이 컴퓨터에는 비밀 값을 보관할 키링이 없습니다. GNOME Keyring 같은 Secret Service 키링을 설치하고 실행한 뒤 다시 시도해 주세요.",
  "secrets.locked":
    "키링이 잠겨 있습니다. 컴퓨터가 요청하면 잠금을 해제한 뒤 다시 시도해 주세요.",
  "secrets.refused": "키링이 거부했습니다: {detail}",
  "secrets.sites": "허용된 사이트",
  "secrets.addFailed": "비밀 값을 추가하지 못했습니다: {reason}",
  "secrets.name": "이름",
  "secrets.value": "값",
  "secrets.cancel": "취소",
  "secrets.adding": "추가하는 중…",
  "secrets.add": "비밀 값 추가",
  "secrets.changeFailed": "사이트를 변경하지 못했습니다: {reason}",
  "secrets.removeFailed": "비밀 값을 삭제하지 못했습니다: {reason}",
  "secrets.changeSites": "허용된 사이트 변경",
  "secrets.save": "저장",
  "secrets.givenTo": "이 값을 받은 봇",
  "secrets.notProtected": "보호되지 않음",
  "secrets.removeAsk": "{name}을(를) 삭제할까요?",
  "secrets.removeWarn":
    "{name}을(를) 삭제할까요? 모든 봇이 이 값을 잃고, 값은 키링에서 지워집니다.",
  "secrets.keep": "유지",
  "secrets.removeNamed": "{name} 삭제",
  "secrets.editSites": "사이트 편집",
  "secrets.remove": "삭제",
};
