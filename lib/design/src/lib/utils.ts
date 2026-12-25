import { createCn } from "cn/config";

/**
 * Joins class names so a later Tailwind utility beats an earlier one.
 * Every component imports it from here, a primitive the shadcn CLI
 * writes against the `cn` package included, because the sizes named in
 * globals.css are declared here: unnamed, `text-page` reads as a
 * colour, and a colour joined after it takes the size off the text.
 */
export const cn = createCn({
  extend: {
    classGroups: {
      "font-size": [
        {
          text: [
            "badge",
            "caption",
            "display",
            "heading-1",
            "heading-2",
            "lead",
            "name",
            "page",
            "read",
            "stamp",
            "table",
            "title",
          ],
        },
      ],
      "font-weight": [{ font: ["choice"] }],
    },
  },
});
