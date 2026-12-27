// Where a picture sits under the round frame that cuts it. Lengths are in
// widths of the frame, so none of it depends on how large it is drawn.

export type Size = { width: number; height: number };

export type Frame = {
  // 1 where the picture's shorter side just fills the frame.
  zoom: number;
  // How far the picture's middle stands from the frame's.
  x: number;
  y: number;
};

export const ZOOM_MAX = 4;

export const WHOLE: Frame = { zoom: 1, x: 0, y: 0 };

// The picture's size as drawn, in frame widths.
export function drawn(picture: Size, zoom: number): Size {
  const short = Math.min(picture.width, picture.height);
  return {
    width: (picture.width / short) * zoom,
    height: (picture.height / short) * zoom,
  };
}

const within = (value: number, least: number, most: number) =>
  Math.min(most, Math.max(least, value));

// Holds the picture over the whole frame.
function held(picture: Size, { zoom, x, y }: Frame): Frame {
  const size = drawn(picture, zoom);
  const across = (size.width - 1) / 2;
  const down = (size.height - 1) / 2;
  return { zoom, x: within(x, -across, across), y: within(y, -down, down) };
}

export function moved(picture: Size, frame: Frame, x: number, y: number) {
  return held(picture, { ...frame, x: frame.x + x, y: frame.y + y });
}

// Sizes the picture about the middle of the frame.
export function zoomed(picture: Size, frame: Frame, zoom: number) {
  const next = within(zoom, 1, ZOOM_MAX);
  const by = next / frame.zoom;
  return held(picture, { zoom: next, x: frame.x * by, y: frame.y * by });
}

// The square of the picture the frame holds, in the picture's own pixels.
export function cut(picture: Size, { zoom, x, y }: Frame) {
  const side = Math.min(picture.width, picture.height) / zoom;
  return {
    left: picture.width / 2 - (x + 0.5) * side,
    top: picture.height / 2 - (y + 0.5) * side,
    side,
  };
}
