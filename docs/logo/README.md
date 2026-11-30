# Logo

The ApCode icon is pixel art: "Ap" in a slanted pixel script, pale yellow,
above "Code" in a plain pixel font, white, on a beveled teal tile. The 16 x 16
version shows only "Ap".

The icon is drawn at two native sizes, 16 x 16 and 32 x 32. Every other size
is an exact integer enlargement of one of them, with no smoothing.

| File | Content |
| --- | --- |
| `icon-32.svg` | Source of the 32 x 32 icon, one rectangle per run of pixels. |
| `icon-16.svg` | Source of the 16 x 16 icon. |
| `png/icon-16.png` | 16 x 16, native. |
| `png/icon-32.png` | 32 x 32, native. |
| `png/icon-48.png` | 16 x 16 enlarged 3 times. |
| `png/icon-64.png`, `png/icon-128.png`, `png/icon-256.png`, `png/icon-512.png` | 32 x 32 enlarged 2, 4, 8 and 16 times. |
| `icon-512.png` | Same as `png/icon-512.png`, for packaging. |
| `icon.ico` | Windows icon with 16, 32, 48, 64, 128 and 256 pixel images. |
| `icon.icns` | macOS icon. |

## Colors

| Role | Color |
| --- | --- |
| Tile | `#008080` |
| Tile highlight | `#5fd7d7` |
| Tile shade | `#005f5f` |
| Outline | `#000000` |
| "Ap" | `#ffff87` |
| "Code" | `#ffffff` |
| Letter shadow | `#003f3f` |

When scaling the PNG files elsewhere, always use nearest-neighbor
interpolation, so the pixels stay sharp.
