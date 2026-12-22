// Small PDF files made here, so they are read as they are written: the
// hostile ones, one that asks for a script to run as it opens and one
// whose font carries script as CVE-2024-4367's sample does, and ones that
// lean on what the reader brings: Korean with no font in the file, the
// standard fonts, and a JPEG 2000 picture.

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

const catalog = "<< /Type /Catalog /Pages 2 0 R >>";

// Lines of text, each in the font of the same place.
const lines = (texts: string[]) =>
  stream(
    texts
      .map((t, i) => `BT /F${i + 1} 18 Tf 20 ${170 - i * 24} Td ${t} Tj ET`)
      .join("\n"),
  );

const fonts = (ids: number[]) =>
  `<< /Font << ${ids.map((id, i) => `/F${i + 1} ${id} 0 R`).join(" ")} >> >>`;

// Korean by the predefined CMap UniKS-UTF16-H, with no font in the file.
export const koreanPdf = (text: string) => {
  const hex = [...text]
    .map((c) => c.charCodeAt(0).toString(16).padStart(4, "0"))
    .join("");
  return join([
    catalog,
    tree[0],
    page(fonts([5])),
    lines([`<${hex}>`]),
    "<< /Type /Font /Subtype /Type0 /BaseFont /HYSMyeongJo-Medium /Encoding /UniKS-UTF16-H /DescendantFonts [6 0 R] >>",
    "<< /Type /Font /Subtype /CIDFontType0 /BaseFont /HYSMyeongJo-Medium /CIDSystemInfo << /Registry (Adobe) /Ordering (Korea1) /Supplement 2 >> /FontDescriptor 7 0 R /DW 1000 >>",
    "<< /Type /FontDescriptor /FontName /HYSMyeongJo-Medium /Flags 6 /FontBBox [0 -148 1001 880] /ItalicAngle 0 /Ascent 880 /Descent -148 /CapHeight 880 /StemV 93 >>",
  ]);
};

// Five of the fourteen fonts every reader is to bring, none in the file.
export const STANDARD_FONTS = [
  "Helvetica",
  "Times-Roman",
  "Courier-Bold",
  "Symbol",
  "ZapfDingbats",
];

export const standardPdf = () =>
  join([
    catalog,
    tree[0],
    page(fonts(STANDARD_FONTS.map((_, i) => 5 + i))),
    lines([
      "(Helvetica 0123)",
      "(Times Roman)",
      "(Courier Bold)",
      "(abgd)",
      "(123)",
    ]),
    ...STANDARD_FONTS.map(
      (name) => `<< /Type /Font /Subtype /Type1 /BaseFont /${name} >>`,
    ),
  ]);

// 64 by 64 pixels in four blocks of colour: red and blue over yellow and
// navy, written by opj_compress without loss.
const JP2 =
  "AAAADGpQICANCocKAAAAFGZ0eXBqcDIgAAAAAGpwMiAAAAAtanAyaAAAABZpaGRyAAAAQAAAAEAAAwcHAAAAAAAPY29scgEAAAAAABAAAANManAyY/9P/1EALwAAAAAAQAAAAEAAAAAAAAAAAAAAAEAAAABAAAAAAAAAAAAAAwcBAQcBAQcBAf9SAAwAAAABAQUEBAAB/1wAE0BASEhQSEhQSEhQSEhQSEhQ/2QAJQABQ3JlYXRlZCBieSBPcGVuSlBFRyB2ZXJzaW9uIDIuNS40/5AACgAAAAACxQAB/5PH1AgJ1KHlz7QUDB1lZ0/fgCgE1v4sXMHzhIfUCwPnCAlyDr8J+1mEPwlxcj/D6gWPtBoHzhAMA9/HXwxOluZ9PwAMe/PH2gsfaCwfUCgDEWF2QwxPihRZC7d2W+/D6gmH1BcD5wwZ5FKvwwYqJpMMZLJQlYiLpxJWHxX8LUCnysfaFR9oVA+cMBqbofJcGUdwAC4WqDiKJZDOdy0/FqgskOuEx9oVD6gqD6gcF7z9bMzQ3CnGvw8UuhGLTqZ5a4gWqC9OEkSCw+oOh9QfA+cOSc2XkLL4ByYRIIRYgbkAytFko7iIAmJQQCiUtM8k243Ur1dPx9ohH2hsH1BASSHZGJUtcR+JFTd1iTNnfwN62lED1jD5D1+se4AkLAjMchjIf8/ASj7RGD6ggCQh/enpDHHX9HrMPk8kD5NKeyQgycrtEWtWqRll9TtkbXhJJCwIvGikiVPD6haH1CsH1A6T5Oh7wdih0JIaxAzVC4BjvLR+DBW/Z2qBylOa188WgzEbmJSUmSKaqqgvgv87siLmB8faLx9onB9QOJO550dsWbvLZsOhF2Q8B5ARtz3K1CG/Zq3ylN8T+lODtLRN4h1saVuqv4MU9aXRqujPwGo+0dg+oIA2njme9SIIp2J1CBII6HGSUXzSVm5rIlmLs4MTb+BBlMez1sVewHVsZOOSzVKH7tW8UUSOCX4KgxUKFZrpot/D6hOH1CUD5wrQsVs8wYf87aGj0EgMI/kIQrbRxDDqBACE7OEP1kYHfxhILdEbyDH7aX/H2jEfaHQfUCDQppsaTABqPTz9eDj56lUhh7c2IBDJ5sPIN1A0FwfQYuJI6HkbT8g3YqfPwGY+0Xg+oFDIN1fxlMhuemXr0gMHLiH79uYK20OC0hCAyDdQNBcH0HPVnbObpd6CsL5AVwYfITfIN2IVv//Z";

export const jpxPdf = () => {
  const data = atob(JP2);
  return join([
    catalog,
    tree[0],
    page("<< /XObject << /Im 5 0 R >> >>"),
    stream("q 120 0 0 120 90 70 cm /Im Do Q"),
    `<< /Type /XObject /Subtype /Image /Width 64 /Height 64 /Filter /JPXDecode /Length ${data.length} >>\nstream\n${data}\nendstream`,
  ]);
};

// Helvetica by its own name, and Arial as a writer that leaves it out
// names it, with wide and narrow letters to show a fit gone wrong.
export const arialPdf = () => {
  const names = [
    "Helvetica",
    "Helvetica-Bold",
    "Helvetica-Oblique",
    "ArialMT",
    "Arial-BoldItalicMT",
  ];
  return join([
    catalog,
    tree[0],
    page(fonts(names.map((_, i) => 5 + i))),
    lines(names.map((name) => `(${name} WWMM illicit 0123456789)`)),
    ...names.map(
      (name) =>
        `<< /Type /Font /Subtype /${name.startsWith("Arial") ? "TrueType" : "Type1"} /BaseFont /${name} >>`,
    ),
  ]);
};
