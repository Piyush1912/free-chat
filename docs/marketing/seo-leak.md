# What Google's 2024 search leak teaches us

In 2024, thousands of pages of what look like Google's internal search API
documents (the "Content Warehouse") were published on GitHub, and SEO
writers (Rand Fishkin at SparkToro, Mike King at iPullRank) went through
them. Read this with two warnings:

- The documents show **what data Google keeps**, not how much each piece
  counts in ranking. No weights were leaked.
- Google says they lack context, and their authenticity was never fully
  confirmed.

So these are signals worth respecting, not a recipe.

## What the leak points to, and what Drift does about it

### 1. Clicks matter (NavBoost, "good" and "bad" clicks)

The documents describe a system called NavBoost that uses clicks to adjust
rankings, with clicks sorted into good, normal and bad. Google's VP of
Search had mentioned NavBoost in his testimony in the US antitrust case.
Google had long played down clicks as a ranking signal.

**For Drift:** a page that makes people hit "back" to Google loses ground.
Every city and intent page must answer the search at once:

- The title says exactly what the person searched ("Flirt and chat in
  Mumbai, tonight").
- The first screen shows the live room: people in it now, open hours, and
  one button to enter.
- The page is fast. The server already sends small, compressed pages; keep
  it that way.

A person who arrives and stays to chat is the best click there is.

### 2. A score for the whole site exists (siteAuthority)

The documents list a "siteAuthority" value among the quality signals kept
for pages. Google had publicly denied having a site-wide authority score.

**For Drift:** the whole domain is judged, not each page alone, so:

- Weak, copied pages hurt the strong ones. Never make thin city pages with
  only the name swapped (doorway pages, already ruled out).
- Links from real, known sites raise the whole domain: press from the
  controversy and poster tactics, listings, partner venues' websites.

### 3. Real visits, and Chrome data

Write-ups of the leak mention Chrome clickstream data among the signals.

**For Drift:** traffic from outside search probably helps search too. Brand
searches ("Drift app Mumbai"), people typing the address, and visitors from
creators and posters all show Google that real people want the site. Every
other tactic in this plan feeds search.

### 4. New sites: sandboxing fresh spam (hostAge)

The documents mention site age in connection with sandboxing "fresh spam"
when results are served. Google denies a sandbox for new sites in general.
Readers disagree whether this is aimed only at spam.

**For Drift:** a new domain with adult content that publishes hundreds of
pages at once looks like spam. So:

- Grow steadily: a few strong city pages first, more as cities go live.
- Earn real links early, before scaling up.
- Choose and register the domain soon: age may help, and it is still an
  open decision.

### 5. Hand-checked topics (whitelists)

Coverage of the leak mentions whitelists in sensitive areas such as travel,
COVID-19 and politics: in some topics, Google hand-picks what may rank.

**For Drift:** sensitive topics get extra scrutiny, and adult content is
one. Declare the site adult so SafeSearch files it correctly, keep the
public pages non-explicit (the app is behind the card), and make the
safety and legal pages complete. They are what a reviewer, human or
machine, checks.

### 6. Small sites are labelled (smallPersonalSite)

There is a flag for small personal sites and blogs. What Google does with
it is unclear.

**For Drift:** nothing to act on. Noted so nobody builds a plan on a
guess.

## In one line

Make pages people stay on, keep the whole site strong (no thin pages), earn
real links and brand searches through the other tactics, and grow steadily
from a domain registered early.

See also [growth/search-land-grab.md](growth/search-land-grab.md) and
[search.md](search.md).

## Sources

- [The Register: internal Google search documents](https://www.theregister.com/2024/05/29/internal_google_search_documents/)
- [Search Engine Land: Google search documentation leak](https://searchengineland.com/google-search-documentation-leak-ranking-442617)
- [Search Engine Land: Unpacking Google's search documentation leak](https://searchengineland.com/unpacking-googles-massive-search-documentation-leak-442716)
- [Search Engine Journal: conflicting signals, unanswered questions](https://www.searchenginejournal.com/google-search-leak-conflicting-signals-unanswered-questions/517669/)
- [Ahrefs: SEOs are making some wild assumptions](https://ahrefs.com/blog/google-documents-leaked-seos-are-making-some-wild-assumptions)
- [SE Ranking: internal docs leak reveals Google myths](https://seranking.com/blog/seo-news-google-api-data-leak)
- [Hobo Web: the Google Content Warehouse leak](https://www.hobo-web.co.uk/the-google-content-warehouse-leak-2024/)
- [Android Authority: alleged Google search algorithm leak](https://androidauthority.com/google-search-algorithm-alleged-leak-3446883)
- [HackerNoon: what's inside the Google search API leak](https://hackernoon.com/whats-inside-the-recent-massive-google-search-api-leak)
- [Gizmodo: Google search SEO leak](https://gizmodo.com/google-search-seo-leak-reveal-gatekeeps-internet-1851508410)
- [WordStream: Google algorithm documents leak](https://www.wordstream.com/blog/google-algorithm-documents-leak)
- [SEO Hacker: the search algorithm exposed](https://seo-hacker.com/google-search-document-leak/)

[Back to the marketing plan](README.md)
