import type { BinaryFileData, DataURL } from "@excalidraw/excalidraw/types";

import type { HubCore } from "../core/hub";
import type { Word } from "../messages.en";

// What the hub keeps an image of a canvas within (ADR-0238).
export const MAX_IMAGE_BYTES = 2 << 20;
export const IMAGE_MIMES = [
  "image/png",
  "image/jpeg",
  "image/gif",
  "image/webp",
];

// An image the page refuses before it reaches the hub: the word that says
// why, which the editor words in the person's language with t.
export class ImageRefused extends Error {
  constructor(
    readonly word: Word,
    readonly values?: Record<string, string>,
  ) {
    super(word);
  }
}

// A canvas's images, kept by the hub: read when the canvas opens, put
// when one is added.
export interface CanvasImages {
  list(): Promise<BinaryFileData[]>;
  put(file: BinaryFileData): Promise<void>;
}

const DATA_URL = /^data:([^;,]+);base64,(.*)$/s;

// The bytes of a data URL in base64, the size they decode to and their
// type.
function split(file: BinaryFileData) {
  const match = DATA_URL.exec(file.dataURL);
  if (!match) throw new ImageRefused("canvas.image.unreadable");
  const [, mime, data] = match;
  const padding = data.endsWith("==") ? 2 : data.endsWith("=") ? 1 : 0;
  return { mime, data, size: (data.length / 4) * 3 - padding };
}

// canvasImagesOf is the images of the canvas document id.
export function canvasImagesOf(core: HubCore, id: string): CanvasImages {
  return {
    list: async () =>
      (await core.canvasImages(id)).map((i) => ({
        id: i.id as BinaryFileData["id"],
        mimeType: i.mime as BinaryFileData["mimeType"],
        dataURL: `data:${i.mime};base64,${i.data}` as DataURL,
        created: Date.parse(i.createdAt) || Date.now(),
      })),
    put: async (file) => {
      const { mime, data, size } = split(file);
      if (!IMAGE_MIMES.includes(mime) || size > MAX_IMAGE_BYTES)
        throw new ImageRefused("canvas.image.refused", {
          mib: `${MAX_IMAGE_BYTES >> 20}`,
        });
      await core.putCanvasImage(id, {
        document: id,
        id: file.id,
        mime,
        data,
        createdAt: new Date(file.created).toISOString(),
      });
    },
  };
}
