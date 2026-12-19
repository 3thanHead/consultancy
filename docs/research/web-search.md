# Free web search for the leads agent

Checked on 2026-12-19, for #529 Give the leads agent a free web search API.

## The question

The leads agent's `search_web` tool used Gemini's built-in Google Search. The agents now run on local Ollama models (#536), which have no search of their own, and Gemini is too expensive for now; search grounding isn't on Gemini's free tier either. The agent needs a search that costs nothing, to find small and mid-sized businesses ([services.md](../services.md), "Who we work with") by kind and place, with their websites.

## Options

| Option | Cost | Key | Finds | Fit |
|---|---|---|---|---|
| OpenStreetMap: Nominatim and Overpass | Free, no account | None | Mapped businesses by kind (tags such as `office=accountant`, `craft=plumber`) in a place, with the website tag when there is one | Good for "a kind of business in a place"; thin where few businesses list a website |
| Tavily | Free monthly credits, then paid | Yes | Web pages for any query | Wider, but needs an account and a key, and costs past the free credits |
| Brave Search API | Free monthly queries on its free plan, then paid | Yes | Web pages for any query | As Tavily |
| Gemini search grounding | Paid only (not on the free tier) | Billed project | Google results | Ruled out: costs money, and there's no Gemini key project (#539) |

Free allowances and prices for Tavily and Brave change often; recheck them on their pricing pages before choosing one.

## What we built: OpenStreetMap

`AGENTS_SEARCH=osm` ([`apps/agents/internal/search/osm.go`](../../apps/agents/internal/search/osm.go)). It's the only option with no key, no account and no way to run up a bill. The agent searches "accountants in Bristol": Nominatim finds the place and its bounding box, and Overpass lists that kind of business with a website in the box.

Live checks on 2026-12-19, through the code, with the main Overpass instance failing and the mail.ru mirror answering:

| Search | Found with a website | Time |
|---|---|---|
| accountants in Bristol | 7 (for example Adams Root & Associates, Digby Associates) | 32s |
| plumbers near Austin, Texas | 7 (for example McDowd Plumbing, ROD Plumbing) | 37s |
| recruitment agencies in Leeds | 4 | 38s |
| law firms in Texas | refused: too big, asks for a town or city | 0s |

What we learned:

- **Nominatim's free-text search can't find businesses.** "dentist in Leeds" works, but "accountants in Bristol" and "plumber in Austin, Texas" return nothing, so the code maps kinds of business to tags itself and only asks Nominatim for the place.
- **Overpass is often overloaded.** That day the main instance timed out or answered 502, two other public mirrors (private.coffee, kumi.systems) answered 200 with an error page, and a mirror's query could time out with the error only in the JSON's `remark`. The code tries the main instance and then the mail.ru mirror, treats all of those as busy, and stops after 90 seconds.
- **A bounding box is much faster than a boundary.** The same accountants query took 11 seconds by box and timed out after 28 seconds by area on the mail.ru mirror.
- **Coverage is thin.** About one business in seven had a website tag (Bristol accountants: 52 mapped, 7 with a website). Each is real and current enough to be on the map, but a web search would find far more.

Usage policies: Nominatim allows at most one request a second and asks for an identifying User-Agent; Overpass asks for modest use. The code keeps to both, and caches each place. The data is © OpenStreetMap contributors, under the ODbL.

## Recommendation

Use OpenStreetMap now: it's free, it finds the kind of business we sell to, and it needs nothing from the owner. If its coverage turns out too thin in practice, add Tavily or Brave as a second searcher behind the same `Searcher` interface, with the owner's approval of the key and of what it costs past the free allowance.

Sources: [Nominatim usage policy](https://operations.osmfoundation.org/policies/nominatim/), [Overpass API](https://wiki.openstreetmap.org/wiki/Overpass_API) (public instances and their limits), [OpenStreetMap copyright](https://www.openstreetmap.org/copyright), [Gemini API pricing](https://ai.google.dev/gemini-api/docs/pricing).
