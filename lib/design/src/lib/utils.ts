import { createCn } from "cn/config";

/**
 * Joins class names so a later Tailwind utility beats an earlier one.
 * The shadcn CLI writes its primitives against the `cn` package itself;
 * everything else imports it from here. The sizes named in globals.css
 * are declared as sizes: unnamed, `text-page` reads as a colour, and a
 * colour joined after it takes the size off the text.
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
            "lead",
            "name",
            "page",
            "read",
            "table",
            "title",
          ],
        },
      ],
    },
  },
});
