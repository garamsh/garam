// Small PDF files made here, so the hostile ones are read as they are
// written: one that asks for a script to run as it opens, and one whose
// font carries script as CVE-2024-4367's sample does.

const latin1 = (text: string) => Uint8Array.from(text, (c) => c.charCodeAt(0));

function join(objects: string[]): Uint8Array<ArrayBuffer> {
  let body = "%PDF-1.7\n";
  const at = objects.map((object, i) => {
    const offset = body.length;
    body += `${i + 1} 0 obj\n${object}\nendobj\n`;
    return offset;
  });
  const xref = body.length;
  body += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`;
  for (const offset of at)
    body += `${String(offset).padStart(10, "0")} 00000 n \n`;
  body += `trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\n`;
  return latin1(`${body}startxref\n${xref}\n%%EOF\n`);
}

const stream = (content: string, more = "") =>
  `<< /Length ${content.length} ${more}>>\nstream\n${content}\nendstream`;

const page = (resources: string, more = "") =>
  `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 4 0 R /Resources ${resources} ${more}>>`;

const tree = [
  "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
  page("<< >>"),
] as const;

const link = (url: string, x: number) =>
  `<< /Type /Annot /Subtype /Link /Rect [${x} 20 ${x + 40} 40] /A << /S /URI /URI (${url}) >> >>`;

// Scripts on opening, on the page and on a link, beside two links a
// reader may follow.
export const scriptedPdf = () =>
  join([
    "<< /Type /Catalog /Pages 2 0 R /OpenAction << /S /JavaScript /JS (app.alert\\(1\\); alert\\(1\\)) >> >>",
    tree[0],
    page(
      "<< >>",
      "/AA << /O << /S /JavaScript /JS (app.alert\\(2\\)) >> >> /Annots [5 0 R 6 0 R 7 0 R] ",
    ),
    stream("10 10 100 100 re f"),
    link("javascript:alert(3)", 10),
    link("https://a.test/", 60),
    link("mailto:a@a.test", 110),
  ]);

// Type 1 encryption (Adobe Type 1 Font Format, chapter 7).
function scramble(plain: number[], key: number): number[] {
  let r = key;
  return [0, 0, 0, 0, ...plain].map((byte) => {
    const c = byte ^ (r >> 8);
    r = ((c + r) * 52845 + 22719) & 0xffff;
    return c;
  });
}

// A font of one glyph, a box for the letter A.
function type1(): string {
  const num = (n: number) =>
    n < 108 ? [n + 139] : [247 + ((n - 108) >> 8), (n - 108) & 255];
  const box = [
    ...[...num(0), ...num(500), 13],
    ...[...num(100), ...num(100), 21],
    // 251 192 is -300.
    ...[...num(300), 6, ...num(500), 7, 251, 192, 6, 9, 14],
  ];
  const text = (s: string) => [...latin1(s)];
  const glyph = (name: string) => {
    const code = scramble(box, 4330);
    return [...text(`/${name} ${code.length} RD `), ...code, ...text(" ND\n")];
  };
  const hidden = scramble(
    [
      ...text(
        "dup /Private 8 dict dup begin\n/RD {string currentfile exch readstring pop} executeonly def\n/ND {noaccess def} executeonly def\n/lenIV 4 def\n2 index /CharStrings 2 dict dup begin\n",
      ),
      ...glyph(".notdef"),
      ...glyph("A"),
      ...text(
        "end\nend\nreadonly put\nnoaccess put\ndup /FontName get exch definefont pop\nmark currentfile closefile\n",
      ),
    ],
    55665,
  );
  const clear =
    "%!PS-AdobeFont-1.0\n12 dict begin\n/FontName /Box def\n/FontType 1 def\n/Encoding StandardEncoding def\n/FontBBox {0 0 500 700} readonly def\ncurrentdict end\ncurrentfile eexec\n";
  return clear + String.fromCharCode(...hidden);
}

// The font's matrix holds a string where a number belongs, which pdf.js
// before 4.2.67 wrote into the code it built for a glyph. The embedded
// font names no matrix, or its own would stand in place of this one.
export const hostileFontPdf = () => {
  const font = type1();
  return join([
    "<< /Type /Catalog /Pages 2 0 R >>",
    tree[0],
    page("<< /Font << /F1 5 0 R >> >>"),
    stream("BT /F1 96 Tf 40 60 Td (AAA) Tj ET"),
    "<< /Type /Font /Subtype /Type1 /BaseFont /Box /FirstChar 65 /LastChar 65 /Widths [500] /FontDescriptor 6 0 R /FontMatrix [0.001 0 0 0.001 0 (0\\); alert\\('font'\\); //)] >>",
    "<< /Type /FontDescriptor /FontName /Box /Flags 4 /FontBBox [0 0 500 700] /ItalicAngle 0 /Ascent 700 /Descent 0 /CapHeight 700 /StemV 80 /FontFile 7 0 R >>",
    stream(font, `/Length1 ${font.length} `),
  ]);
};
