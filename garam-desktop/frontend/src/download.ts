// Hands a file to the person as a download.
export function download(name: string, mediaType: string, content: BlobPart) {
  const url = URL.createObjectURL(new Blob([content], { type: mediaType }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  URL.revokeObjectURL(url);
}

// The bytes a binding carries as base64.
export const bytesOf = (data: string) =>
  Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
