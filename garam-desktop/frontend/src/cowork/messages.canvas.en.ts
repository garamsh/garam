// The words of a canvas, in English. Merged into `en` in messages.en.ts.
export const canvasEn = {
  "canvas.problem.position": "A position and a size stay within ±1e7.",
  "canvas.problem.stroke": "A stroke is at most {max} wide.",
  "canvas.problem.opacity": "Opacity is 0 to 100.",
  "canvas.problem.fontSize": "A font size is at most {max}.",
  "canvas.problem.points":
    "A drawing has at most {max} points: draw it in smaller strokes.",
  "canvas.problem.point": "A point stays within ±1e7.",
  "canvas.problem.text": "A text is at most {kib} KiB.",
  "canvas.problem.color": "“{color}” is not a colour.",
  "canvas.problem.pages": "A canvas has at most {max} pages.",
  "canvas.problem.pageName": "A page name is at most {max} characters.",
  "canvas.problem.elements": "A page has at most {max} elements.",
  "canvas.problem.drawing":
    "One drawing is over {kib} KiB: draw it in smaller strokes.",
  "canvas.problem.size":
    "The canvas is over {kib} KiB. Remove something to draw more.",
  "canvas.image.unreadable": "This image can’t be read.",
  "canvas.image.refused":
    "An image is a png, jpeg, gif or webp of at most {mib} MiB.",
  "canvas.unreadable": "This canvas can’t be read.",
  "canvas.page": "Page",
  "canvas.pages": "Pages",
  "canvas.addPage": "Add page",
  "canvas.exportPng": "Export PNG",
} as const;
