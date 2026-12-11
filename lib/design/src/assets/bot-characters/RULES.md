# Bot character kit

The round robot a bot is drawn as: one body per bot colour, plus parts
laid over it. Every layer is rendered on the same square canvas, with
the same front camera (125 mm) and the same lights (Blender 5.3, Cycles,
OptiX), so stacking the images is all it takes. `BotAvatar`
(`../../components/bot-avatar.tsx`) draws them.

## Files

| File                      | What it holds                                                                          |
| ------------------------- | -------------------------------------------------------------------------------------- |
| `body/body-<colour>.webp` | The body: `indigo`, `amber`, `teal`, `orange`, `rose` or `lime`, with its floor shadow |
| `parts/head-<name>.webp`  | Headwear: `headset`, `hardhat`, `cap`, `beanie`, `antenna`                             |
| `parts/face-<name>.webp`  | Face: `glasses`                                                                        |
| `parts/hand-<name>.webp`  | Hand tool: `clipboard`, `magnifier`, `wrench`, `pencil`                                |
| `hq.py`                   | The Blender script that renders every layer                                            |

The bot colour shows only in the glow of the eyes and mouth, the ear
pads, the neck ring and the chest light. The shell is white.

The files are 512 px lossless WebP, scaled down from 1024 px renders.

## Stacking

Draw `body`, then `face`, then `head`, then `hand`. A bot wears at most
one part per slot, and any slot may be empty.

A part's image holds the shadow it casts on the body, and the pieces of
the part that pass behind the body are already cut away. Overlaying it
as it is comes out almost the same as rendering the whole character at
once; the shadow under a hat is slightly darker.

## Anchors

Coordinates are in pixels of the 1024 px render; the shipped files are
half that. The body spans (186, 187) to (838, 928) and the soles sit at
y 928. The body's shape is fixed: changing it means rendering every part
again.

| Slot   | Anchor                                                  | Rule                                               |
| ------ | ------------------------------------------------------- | -------------------------------------------------- |
| `face` | Eyes (425, 455) and (599, 455), visor centre (512, 464) | Sits on the visor glass and stays inside it        |
| `head` | Crown (512, 189)                                        | Rests above the top of the visor and covers no eye |
| `hand` | Between the hands (512, 738)                            | Gripped between both hands and covers no face      |

In the scene's own coordinates the head's centre is (0, 0, 1.25), the
crown is at z 2.05, the front of the visor at y −0.88 and the hands at
(±0.22, −0.44, 0.28).

## Colours

- The shell is white, the joints, hands and feet are grey `#5C6068`, and
  the visor is dark glass.
- The six bot colours differ in hue, so they stay apart at 28 px.
- Each headwear differs in colour and in silhouette: a black headset
  band, a yellow hard hat with a brim, a navy cap with a peak, a dark
  grey knit beanie with a white pompom, an antenna with a glowing yellow
  bead.
- A part never uses a bot colour.

## Small sizes

At 28 px and below, the head alone is shown: the square from (152, 40)
to (872, 760) of the 1024 px canvas. At that size a bot is told apart by
the colour of its eyes and ears and by the silhouette of its headwear;
glasses and hand tools all but disappear. The crop stays square, never a
circle, which would cut off the headwear.

## Default characters

| Character  | Colour   | Head      | Face      | Hand        |
| ---------- | -------- | --------- | --------- | ----------- |
| Loa        | `indigo` | `headset` |           |             |
| Reviewer   | `amber`  |           | `glasses` | `clipboard` |
| Researcher | `teal`   | `antenna` |           | `magnifier` |
| Ops        | `orange` | `hardhat` |           | `wrench`    |
| Writer     | `rose`   | `beanie`  |           | `pencil`    |
| Guide      | `lime`   | `cap`     |           |             |

`../../lib/bot-look.ts` holds the same list for the app.

## Rendering

```sh
blender -b --python hq.py -- <outdir>
```

This writes every layer to `<outdir>/body` and `<outdir>/parts` as the
app ships them. It needs a GPU with OptiX. A second argument renders
only the names that start with it.

## Adding a part

1. In `hq.py`, add a function to `HEAD`, `FACE` or `HAND`, built from
   `sphere`, `rbox`, `cyl`, `capsule` and `torus` at the coordinates
   above.
2. Use the white, yellow, navy, dark grey, metal or ink materials, and
   no bot colour.
3. Render that part alone, and copy `<outdir>/parts/head-<name>.webp`
   into `parts/`:

   ```sh
   blender -b --python hq.py -- <outdir> head-<name>
   ```

4. Lay it over a body and check that it can still be told apart in the
   head crop at 28 px.
5. Add its name to `../../lib/bot-look.ts` and its image to
   `../../components/bot-avatar.tsx`.

A new body colour is added to `COL` and rendered with `body-<colour>` as
the name.
