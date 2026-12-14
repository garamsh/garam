import type { canvasEn } from "./messages.canvas.en";

// 캔버스의 말입니다. messages.ko.ts에서 `ko`에 합칩니다.
export const canvasKo: Record<keyof typeof canvasEn, string> = {
  "canvas.problem.position": "위치와 크기는 ±1e7 이내여야 합니다.",
  "canvas.problem.stroke": "선 굵기는 최대 {max}입니다.",
  "canvas.problem.opacity": "불투명도는 0에서 100 사이입니다.",
  "canvas.problem.fontSize": "글꼴 크기는 최대 {max}입니다.",
  "canvas.problem.points":
    "그림 하나의 점은 최대 {max}개입니다. 더 짧게 나눠서 그리세요.",
  "canvas.problem.point": "점은 ±1e7 이내여야 합니다.",
  "canvas.problem.text": "텍스트는 최대 {kib} KiB입니다.",
  "canvas.problem.color": "“{color}”은(는) 색이 아닙니다.",
  "canvas.problem.pages":
    "캔버스에는 페이지가 최대 {max}개까지 있을 수 있습니다.",
  "canvas.problem.pageName": "페이지 이름은 {max}자 이하여야 합니다.",
  "canvas.problem.elements":
    "페이지에는 요소가 최대 {max}개까지 있을 수 있습니다.",
  "canvas.problem.drawing":
    "그림 하나가 {kib} KiB를 넘습니다. 더 짧게 나눠서 그리세요.",
  "canvas.problem.size":
    "캔버스가 {kib} KiB를 넘습니다. 더 그리려면 무언가를 지우세요.",
  "canvas.image.unreadable": "이 이미지를 읽을 수 없습니다.",
  "canvas.image.refused":
    "이미지는 {mib} MiB 이하의 png, jpeg, gif 또는 webp여야 합니다.",
  "canvas.unreadable": "이 캔버스를 읽을 수 없습니다.",
  "canvas.page": "페이지",
  "canvas.pages": "페이지",
  "canvas.addPage": "페이지 추가",
  "canvas.exportPng": "PNG로 내보내기",
};
