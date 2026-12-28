# Link & Signal brand

The approved Link & Signal brand handoff, kept here unchanged so every page, document and asset uses the same source. Start with the deck. Applying the brand to the public site is #547.

| File | Use |
|---|---|
| [Link-and-Signal-Visual-Identity-Deck.pdf](Link-and-Signal-Visual-Identity-Deck.pdf) | The approved visual identity: the mark, logo formats, spacing and sizes, the square icon, logo dimensions, colours, typography, and the brand on screen and on paper |
| [Link-and-Signal-Claude-Code-Brief.md](Link-and-Signal-Claude-Code-Brief.md) | The implementation brief: positioning, the homepage copy and order, identity rules and colour tokens |
| [link-and-signal-shallow-v.svg](link-and-signal-shallow-v.svg) | The master symbol, transparent, coloured with `currentColor` |
| [Link-and-Signal-Square-Icon.svg](Link-and-Signal-Square-Icon.svg) | The white symbol on a Deep Navy square: favicons, avatars and app icons |
| [Link-and-Signal-Wordmark-Proof.pdf](Link-and-Signal-Wordmark-Proof.pdf) | The wordmark proof: the lockups on the brand colours and the horizontal lockup at its 160 px header size |
| [logo-lockups/](logo-lockups/) | Horizontal lockups (headers, documents, email signatures), stacked lockups (covers, centered layouts) and the wordmark alone, each in Deep Navy and white. The white files are the navy ones with only their `color` changed |

The wordmark is outlined Century Gothic Bold artwork with fixed letter spacing, a slightly smaller ampersand, and angled cuts and round dots that echo the symbol. Use the SVGs wherever the name appears as a logo, so it renders the same on every device; never set it as live text. In running copy, write **Link & Signal** as text, which is also the logo's accessible name. Every lockup uses the same symbol paths, dot and signal arc: change only colour, canvas, placement and uniform scale.

## Using the logo

- **Light and dark:** Deep Navy (or Ink) on light surfaces and on Signal Orange; white on Deep Navy. Use the `-navy` or `-white` file to match, or the master symbol with `currentColor`.
- **Clear space:** keep at least one signal-dot diameter of empty space around the logo on every side.
- **Minimum sizes:** the horizontal lockup at least 160 px wide; the square icon at least 32 px (16 px only as a browser favicon, where the dot and wave run together).
- **What may change:** only colour, canvas, placement and uniform scale. Never redraw, stretch, re-space or restroke the symbol, or set the wordmark as live text.
- **Which lockup:** horizontal in headers, documents and email signatures; stacked in centered layouts, proposals and covers; the wordmark alone where the symbol already appears nearby; the square icon for favicons, avatars and app icons.

## On the public site

The site (`apps/site`) serves unchanged copies of the files it uses from `public/brand/`, and a unit test (`src/brand/brand.test.ts`) fails if one differs from this folder or its symbol differs from the master. Its colour and font tokens are in `src/tokens.css`. The PNG favicons are rendered from the square icon with `npm run icons --workspace apps/site`.

## On GitHub

The [link-and-signal](https://github.com/link-and-signal) GitHub organization, which holds our repos and client repos (`docs/decisions.md`, 2026-12-28), uses [link-and-signal-github-avatar.png](link-and-signal-github-avatar.png) as its profile picture: the square icon rendered at 500 × 500 px, since GitHub doesn't take SVG avatars. If the square icon changes, render it again the way `apps/site/scripts/render-icons.mjs` renders the favicons, and upload it in the organization's Settings → Profile.
