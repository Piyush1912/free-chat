# Drift: market research and go-to-market plan

Nov 20, 2026. Research only. Not legal advice.

Numbers in square brackets, like [6], point to the source list at the end.
Most traffic and keyword numbers are estimates from tools like Semrush and
Ahrefs. They are useful for comparing sites. They are not exact counts.
When a number is our own estimate, the text says so and says how we got it.

---

> **Update 2026-12-05:** Drift is now positioned as an 18+ place for
> flirting, sexting, dates and friends with benefits, not a "calm chat
> room". The plan for getting people in (women first, channel by channel,
> costs and budgets) is in [marketing/](marketing/README.md). This file
> stays as the background research: market, competitors and search.

## Summary

**Our position, in one line:** Drift is the calm chat room for adults. You
knock, they choose, and photos open only when you both say yes.

**Top 5 actions for launch week**

| # | Action | Why |
|---|---|---|
| 1 | Run "open hours" every night in one time zone (for example 9 pm to 1 am IST), with staff in the room | An empty room kills a chat app. Crowding people into the same 4 hours keeps it full |
| 2 | Launch on Show HN and Product Hunt on different days, with a clean, safe-for-work story (how the safety design and the one-core server work) | Free, allowed, and they bring links that help SEO |
| 3 | List Drift on AlternativeTo (on the Omegle page), SaaSHub and Uneed | People and listicle writers use these to find Omegle alternatives |
| 4 | Ship the SEO fixes: put real HTML on the home page, add `/omegle-alternative` and `/safety`, and submit the sitemap to Google and Bing | The home page HTML is empty today, so search engines see almost nothing on it |
| 5 | Count the funnel every day (visits, cards made, first message, chats opened, returns) and talk to the first 50 users | You can only fix the step you can see |

**Before any of that, the launch blockers:** fill in the operator, contact
and jurisdiction (the legal pages still say "[to be added]"). Publish a
safety page with a takedown form. Decide what to do about the UK and
Australia (section 6).

**Top 3 risks**

1. **The empty room and too few women.** Stranger chat skews heavily male
   (section 1). If a new visitor sees 4 people and no women, they leave and
   do not come back.
2. **Laws and app stores.** The UK and Australia now require real age
   checks, not a tick box, for services where adults can share sexual
   content. Apple now bans "random or anonymous chat" apps [10]. So for now
   Drift is a website only, and the UK may need to be blocked until Drift
   has real age checks.
3. **One bad incident.** The whole category is under pressure. Omegle
   closed after lawsuits [1][2], and OmeTV was pulled from Australian app
   stores [13]. Ofcom is investigating two chat-room sites [31]. One case of
   a minor or a leaked photo on Drift could end it. Spammy promotion could
   also get the domain banned on Reddit.

---

## 1. The market

### What happened after Omegle

- Omegle shut down on Nov 8, 2023, after 14 years [1].
- Its founder said running it was "no longer sustainable, financially nor
  psychologically" [3]. About a week earlier, Omegle settled a lawsuit over
  pairing an 11-year-old with a predator [2].
- At its peak, Omegle had about 70.6 million visits a month (Similarweb,
  January 2023, as reported by Statista) [4].
- People did not stop looking. "omegle" is still searched about 2.5 million
  times a month in the US [8] and about 5 million times a month in India
  [9]. omegle.com itself still got about 6.2 million visits in October 2026,
  probably from people typing the name [5].

### How big the category is now

We added up the October 2026 visits for the 16 biggest stranger-chat sites
we could find on Semrush [6]. **The total is about 164 million visits a
month.** This is our sum of Semrush estimates. It is not comparable to
Omegle's Similarweb number, because the two tools count differently. Semrush
also showed big jumps from September to October on several sites, which may
be a change in how it measures. So read October as noisy.

The **text** chat sites alone (Chatiw, Chatib, Y99, Talkwithstranger,
Chat-Avenue, 321Chat) had about **72 million visits** in October 2026 (our
sum of [6]). Drift is a text chat, so this is its closest market.

### Where the users are

| Site | Top countries (share of visits, Oct 2026) [6] |
|---|---|
| ome.tv | US 26%, India 8%, Brazil 6%, Germany 4%, UK 4% |
| chatib.us | India 29%, US 28%, Philippines 8%, Canada 5%, Pakistan 4% |
| chatiw.com | Germany 18%, France 12%, US 11%, Canada 11%, Pakistan 7% |
| y99.in | India 21%, US 16%, Pakistan 8%, Germany 7%, Canada 7% |
| talkwithstranger.com | India 56%, US 13%, Canada 9% |
| monkey.app | US 38%, India 24%, UK 3%, Philippines 2% |
| emeraldchat.com | US 53%, India 9%, UK 5%, Canada 4% |
| umingle.com | Indonesia 36%, Philippines 35% (Ahrefs, Nov 2026) [8] |

**What this means:** India and the US are the two big English-speaking
markets for text chat. The Philippines, Canada and Pakistan come next. Drift
is English only, and that fits all of these.

### Text sites keep people longer

| Type | Bounce rate | Average visit | Sites (Oct 2026) [6] |
|---|---|---|---|
| Text rooms | 9% to 17% | 8 to 18 minutes | Chatib, Chatiw, Y99, Talkwithstranger |
| Video roulette | 45% to 59% | 4 to 8 minutes | OmeTV, Chatroulette |

This is our reading of the Semrush numbers, not a published study. It
suggests that people who come for text chat stay. That is good news for
Drift.

### Who uses it and why (jobs to be done)

There are no good public surveys of why people use stranger chat. Below is
what the data supports, plus our judgement.

**Facts:**
- 1 in 6 people worldwide are lonely. Among people aged 13 to 29, it is 17%
  to 21% [16].
- In the US, 25% of men aged 15 to 34 felt lonely "a lot of the day
  yesterday". For other US adults it was 17% [17].
- Stranger chat skews male. A stats aggregator citing Similarweb puts
  Omegle at about 67% male, with 18 to 24 year olds the largest group [87].
  We could not check this against Similarweb itself, so treat it as rough.
  We found no study that measured it properly.

**Segments (our judgement):**

| Segment | Job to be done | What they need from Drift | Size |
|---|---|---|---|
| Lonely nights (mostly young men, 18 to 30) | "I can't sleep and I want someone to talk to." | A room that is alive at 1 am, a quick reply | Largest |
| Flirting adults | "I want a bit of flirting with no strings and no risk." | Tags, the get-closer ladder, photos only by consent | Large |
| Kink-curious adults | "I want to explore without my real name attached." | Tags (dom, sub, roleplay, kink curious), masks, privacy, blocking | Medium, very loyal |
| Women who want safe attention | "I want to chat, but not be swarmed." | Hide gender, the knocks-from setting, knock limits, fast moderation | Small, but the most valuable for liquidity |
| English practice (India, Philippines, Pakistan) | "I want to practise English with real people." | Patient people, text (less stressful than video) | Medium |
| Venting | "I need to say something to someone who doesn't know me." | Anonymity, kindness; helplines for crisis (Drift is not a crisis service) | Medium |

**The key insight:** the scarce side of the market is women (and, more
broadly, people who reply). Every product and marketing choice should make
Drift better for them. Do not target searches like "online chat with girl
free" (a rising search in India, from docs/naming.md). Those searches bring
more men who are looking for women, and the ratio gets worse.

### What drives retention in this category

- **Liquidity.** Someone must reply within seconds. Andrew Chen calls the
  smallest group that can sustain itself the "atomic network" [21]. For a
  chat room, that means enough people online at the same time. Our working
  guess, to test: at least 30 people online, at least a quarter of them
  women, and a room message every few seconds.
- **Reasons to come back tomorrow.** Drift already has "pick this up
  tomorrow" promises, letters, members who keep their name, and "you talked
  before". Competitors mostly do not. These are Drift's retention engine.
- **Safety.** One bad night (harassment, an unwanted photo) loses a user
  for good, especially a woman.
- **Benchmarks.** Social and chat apps keep about 32% of users on day 1,
  12% on day 7 and 6% on day 30 (median, US, Q3 2025 app cohorts) [19].
  Across all categories it is about 25% on day 1 and 11% to 13% on day 7
  [20]. A website with no push notifications will likely do worse, so our
  targets in section 5 are lower.

---

## 2. Competitors

Traffic is Semrush monthly visits for October 2026 [6] unless noted. "Not
found" means we could not verify it.

| Site | Model | Sign-up | Age check | Safety | Money | Visits/month | Strength | Weakness | SEO play |
|---|---|---|---|---|---|---|---|---|---|
| OmeTV (ome.tv) | Random 1:1 video + text | None | Tick box, easy to get past [27] | Pulled from AU app stores, Oct 2025, after eSafety action [13] | "Free", paid features not stated | 35.4M (+11.3M on ometv.chat) | Biggest name, huge volume | Video, nudity and grooming risk, regulator heat | Title "Omegle Random Cam Chat Alternative 2026"; no blog |
| Chatiw | Text 1:1 + rooms | Guest | "Adults only"; reviewers say many minors pretend [26] | Weak moderation [26] | VIP 4.95 USD/month, no ads [26] | 24.3M | 18-minute visits, mobile | Moderation, minors | Not readable (blocked) |
| Chatib (chatib.us) | Text rooms + private messages | None | Not verified | Not found | Not found | 19.5M [6] | "No registration", rooms by place and interest | Dated, little safety | "Free Chat Rooms, Free Online Chat With No Registration 2026" |
| Monkey (monkey.app) | Video + text | Social login required | States 18+ | AI moderation; pulled from iOS about 2020 after reports [15] | Not found | 14.4M | US brand, young audience | Sexual-misconduct history [15] | "Random Video Chat, Talk to Strangers" |
| Y99 (y99.in) | Group and private rooms | Guest | No clear minimum; has "teens only" rooms [25] | Report and block only [25] | Not found | 11.5M | India, rooms, no sign-up | Teens mixed with adults, weak safety | "Free Random Online Chat Rooms without Registration", long SEO copy |
| Talkwithstranger | Text, voice, video, rooms | Nickname; Google login optional | Says 18+ | Spam filter, volunteer moderators | Ads | 6.8M | Biggest content play | Ad-heavy | About 39 "/free-chat-rooms/" pages, 26 "/chatsites/" pages, blog |
| Chitchat.gg | Text + video 1:1 | Not found | Not found | Says "moderated, ad-free" | Not found | 6.8M | Modern, ad-free | Not found | Blog: "5 Best Omegle Alternatives 2026", "What happened to OmeTV" |
| Thundr | Video + text 1:1 | None | Self-declared 18+ | Says AI moderation | Free | 3.2M | Zero sign-up | Video risks | "best free video random chat app and Omegle alternative" |
| Chatroulette | Random 1:1 video | Tick box "I am 18" | Self-declared | AI nudity detection (Hive) | Not found | 3.0M | Famous name | Short visits (4 min), video | "Video Chat with the World" |
| Emerald Chat | Text + video 1:1, groups | Account (email, Google, Facebook) | Self-declared 18+; UK schools group judged it unsafe for minors [23] | Says 24/7 human moderation, karma | Paid gender, country, language filters | 2.8M | Karma, interests | Sexual content reports [23]; Trustpilot 3.9 from 66 reviews [24] | "Omegle alternative for Random Video Chat", blog |
| Uhmegle | Random 1:1 video + text | None | Self-declared 18+ | LBC found men propositioning a reporter and apparent minors [22] | Not verified | About 1.9M (May 2026, weak source) [7] | Rode the post-Omegle wave | Falling fast: 7.8M in Sep 2025, 1.9M in May 2026 [7] | Bills itself as "a top Omegle alternative" [22] |
| Umingle | Video + text by interest | None | 18+ tick box | Automated + human moderators | Not stated | About 2.6M organic (Ahrefs) [8] | Strong in Indonesia, Philippines | Not found | "Live Video & Text Chat", small blog, rules and safety pages |
| 321Chat | Moderated rooms (has a Teen room) | Guest | Teen and adult rooms side by side | Moderators | VIP 15 USD one time, sponsor slot | 0.58M | Long-running rooms | Teens and adults on one site | Many room landing pages |
| Azar (Match Group) | Swipe 1:1 video, app | Account | App rated 17+ (US) [30] | Not found | Gems; gender preference 19.99 USD [30]; 155.8M USD revenue in 2025 [12] | 9.5M MAU (company claim) | Real business, big budget | **Removed from Apple's App Store Feb 22, 2026** for "random or anonymous chat" [12] | App store, not web SEO |
| Wizz | Teen swipe-to-chat app | Account | Face age estimate (Yoti) since 2024 [29] | Pulled from both stores Jan 2024 over sextortion; Apple restored it [14] | Not found | Not found | Teens, Gen Z | Teen-safety scandal | App store |
| Yubo | Teen live-stream social app | Account | Yoti face age check for all users since 2022 [28] | Strong age checks | Not found | Not found | Leader in age checks | Teen-only, not a competitor for adults | App store |
| Discord (indirect) | Servers; "make friends" servers listed on Disboard | Account | 13+; teen-by-default settings rolling out in 2026 [42][43] | Platform rules + server mods | Nitro | Disboard about 15M visits/month [33] | Huge, free, sticky | Must find a server; slow start | Disboard pages rank for server topics |
| Reddit (indirect) | r/MakeNewFriendsHere (about 1.1M members) [34], r/r4r, r/Needafriend | Account | Per subreddit | Volunteer mods | Ads | Not found | Trust, huge reach | Slow; posts, not live chat | Ranks for everything |

### What the competitors' SEO tells us

- **Almost everyone fights for "Omegle alternative".** OmeTV, Emerald Chat
  and Thundr put it in their titles. Chitchat and Talkwithstranger write
  "best Omegle alternatives" blog posts about themselves.
- **"No registration" is the text-room keyword.** Chatib and Y99 both put it
  in the title.
- **Talkwithstranger has the biggest content play.** It has dozens of
  room and "chat site" pages. Some of these are thin. We should not copy
  them (Google's doorway rules, section 3).
- **Brand searches are huge.** "chatib" gets about 215K US searches a month,
  "emerald chat" 223K and "chatiw" 149K [8]. Once a site is known, people
  type its name. Drift's long-term goal is the same: people searching
  "drift chat".
- **Backlinks.** We could not see backlink data without paid tools. The
  "best Omegle alternatives" listicles are the main visible source of links
  (section 3).

### Drift's position

**One line:** The calm chat room for adults. You knock, they choose, and
photos open only when you both say yes.

**Three messaging pillars**

| Pillar | What we say | Proof in the product |
|---|---|---|
| 1. Consent first | "Every private chat is one you both wanted." | Knock before a chat opens; the get-closer ladder; photos only when both agree; view-once photos with the viewer's name on them; who-can-knock setting; hide your gender |
| 2. Calm, not roulette | "Read the room, then pick who to talk to." | One room, text first, cards to read, no endless skips, letters, "pick this up tomorrow" |
| 3. Private and kept clean | "No email, no ads, no trackers, real moderators." | Masked faces, guests leave no trace, data deleted after days, VPN and bot blocking, word filter, moderators' desk |

**Where Drift can win**

- **Women and careful people.** No competitor in the table has knocks, a
  consent ladder and gender hiding together. Use this to win the scarce side
  of the market.
- **Text chat that feels like a place.** Text sites keep people for 8 to 18
  minutes (above). Drift adds reasons to return: promises, letters and kept
  names.
- **Safety as a brand, while regulators close in.** OmeTV, Azar, Wizz,
  Monkey, Omegle and Uhmegle all have safety stories against them (table
  above). Drift can be the one that journalists and listicle writers
  describe as the safe choice.

**Where Drift is weak**

| Weakness | Why it matters | What to do |
|---|---|---|
| No video | The biggest sites are video (OmeTV, Monkey) | Own text. Do not chase video |
| Unknown brand, new domain | New domains take months to rank | Lean on directories, listicles, Show HN, word of mouth |
| One room | It feels empty at 10 people and unreadable at a few hundred active talkers (our judgement) | Open hours now; topic rooms or overflow rooms later |
| No app in the stores | Apple now bans random and anonymous chat apps [10]; Google Play requires blocking minors [76] | Web first. Add to home screen (PWA) instead |
| Guests vanish when they leave | Hard to bring them back | Push "keep your name" (become a member) after a good chat |
| VPN block | Turns away some privacy-minded users | Explain it ("so bans stick"), keep iCloud Private Relay allowed |
| Kink tags | Ad networks, Product Hunt, Peerlist and top.gg reject sexual themes (section 4); SafeSearch may filter the site | Keep kink words inside the app, off public pages |
| The name "Drift" | Salesloft's "Drift" chat software is still widely known. It is being shut down in 2026, so "drift chat" searches show it for now [79] | Get a trademark check before spending on the brand. Choose a domain that sets Drift apart (section 3) |

---

## 3. SEO plan

### Keyword research

US monthly search volume is from Ahrefs [8]. India figures are from Semrush
[9]. We could not get free, reliable difficulty scores. So **difficulty is
our estimate**: "Hard" means the top results are sites with millions of
visits a month; "Medium" means smaller sites and listicles; "Easier" means
few pages answer it directly.

| Keyword | Intent | US volume/month | India | Difficulty (our estimate) | Drift page |
|---|---|---|---|---|---|
| omegle | Go to a dead site | 2.5M | 5M | Do not target (brand) | none |
| omegle alternatives | Compare | 89K | not found | Hard | `/omegle-alternative` (new) |
| omegle alternative | Compare | 22K | not found | Hard | `/omegle-alternative` (new) |
| talk to strangers | Do it now | 57K | not found | Hard | `/talk-to-strangers` |
| talk with strangers | Do it now | 14K | not found | Medium | `/talk-to-strangers` |
| random chat | Do it now | 41K | not found | Hard | `/random-chat` |
| chat with strangers | Do it now | 27K | not found | Hard | `/chat-with-strangers` and home |
| online chat | Mixed | 25K | not found | Hard, vague | home (secondary) |
| stranger chat | Do it now | 12K | not found | Medium | `/chat-with-strangers` |
| chat rooms | Do it now | 40K | not found | Hard | `/chat-rooms` (new, later) |
| free chat rooms | Do it now | 21K | not found | Hard | `/chat-rooms` |
| chat room / chatrooms | Do it now | 16K / 11K | not found | Medium | `/chat-rooms` |
| free chat | Mixed (ChatGPT) | 61K | not found | Avoid | none |
| omegle kids | Children | 20K | not found | **Never target** | none |
| anonymous chat | Do it now | not found | not found | Medium (our guess) | `/anonymous-chat` |
| text chat with strangers | Do it now | not found | not found | Easier (our guess) | `/text-chat` (new) |
| omegle text chat | Do it now | not found | not found | Medium | `/text-chat` |
| chat with strangers no sign up | Do it now | not found | not found | Easier | `/chat-with-strangers` |
| chatib / chatiw / emerald chat / y99 | Go to that site | 215K / 149K / 223K / 28K | not found | Do not target (their brands) | none |

**How to fill the "not found" gaps for free:** after launch, use Google
Search Console. It shows the real searches that bring up Drift's pages and
how many times they were seen. Google Keyword Planner also gives ranges once
you have an ads account (no spend needed).

**Countries:** "omegle" searches are about twice as common in India as in
the US [8][9]. Text-chat traffic is strongest in India, the US, Canada, the
Philippines and Pakistan (section 1). The pages stay global and in English.
Do not make country pages (they would be doorway pages [52]).

### Pages to add (real, useful pages only)

| Page | Main keyword | What makes it real, not a doorway page | Priority |
|---|---|---|---|
| `/omegle-alternative` | omegle alternative(s), 111K US together | The honest story: Omegle closed on Nov 8, 2023 [1]. What people miss and what went wrong. How Drift is different (text, knock, consent, 18+). A plain feature table vs video roulette, with no made-up claims about other sites. Replaces the "Omegle alternative or Y99 alternative" line in the home page footer | 1 |
| `/safety` | (trust, not traffic) | The rules, how reports work, how fast they are handled, a form to report a leaked intimate image (needed for the US TAKE IT DOWN Act [69]), a public standard against child sexual abuse (needed for Google Play [77]), a safety contact, crisis helplines. Journalists and listicle writers check for this page | 1 |
| `/text-chat` | text chat with strangers, omegle text chat | Why text: no camera, calmer, works on bad connections, good for English practice. How Drift's room and knocks work | 2 |
| `/about` | Drift (brand) | Who runs Drift, how to reach them, why it exists, how it is built. Builds trust (Google's quality raters look for who is behind a site) and gives the EU contact points (section 6) | 2 |
| `/chat-rooms` | chat rooms, free chat rooms | Be honest: one main room today. Explain how the room works, the last 20 lines, the people list. Add it when Drift has more than one room, or keep it about "the room" | 3 |
| `/faces` (exists) | (links and shares) | The face maker is a fun toy that people share. Give it a share image (see the technical list) | 2 |

**Do not build:** one page per competitor ("chatib alternative", "y99
alternative") unless each one has real, different content. Do not build
country or city pages, or one page per tag. Google calls these doorway pages
and scaled content abuse, and it can remove the whole site [52]. One honest
`/omegle-alternative` page can mention other sites by name.

**A page for lonely nights, done with care.** People search for things like
"talk to someone when lonely". If Drift ever adds a page for this, it must
list crisis helplines near the top and say clearly that Drift is not a
crisis service. Never target searches about self-harm.

### On-page fixes for the existing pages

The four landing pages in `internal/site/pages.go` are good. Titles are 40
to 53 characters and descriptions 146 to 152 characters, both within the
usual limits. The copy is honest and specific. The fixes are mostly about
the home page and about sharing.

| # | Where | Fix | Why |
|---|---|---|---|
| 1 | `web/index.html` | The page body is only `<div id="app"></div>`. The H1, pitch and footer links are drawn by JavaScript (`enterPage` in `web/session/enter.js`). Put the same hero text, the three points, the SEO paragraph and the footer links in the HTML inside `#app`, and let the app replace them | Google can run JavaScript, but later and not always. Link previews (Slack, WhatsApp, X, Discord) and Bing see nothing today |
| 2 | `web/index.html` | Add `<link rel="canonical" href="https://<domain>/">` | The landing pages have one; the home page does not |
| 3 | `page.tmpl` and `index.html` | Add `og:image` (1200 by 630: a few masked faces and the line "You knock, they choose"), `og:url`, and change `twitter:card` to `summary_large_image` | Shares on X, Reddit, WhatsApp and Discord show no picture today. A picture gets more clicks |
| 4 | `web/core/words.js` `seoP` | Remove "Looking for an Omegle alternative or a Y99 alternative?". Link to `/omegle-alternative` instead | A footer that lists competitor names looks like keyword stuffing. A real page does that job better |
| 5 | Home H1 | Keep "Walk in. Say hi. Leave no trace." Add a short visible line under it with the main phrase, for example "Chat with strangers. No sign-up, adults 18+." | The H1 has no search words. One plain line fixes that without losing the voice |
| 6 | `/random-chat` title | "Random text chat without the roulette \| Drift" | "Text" sets the right expectation and catches "random text chat" |
| 7 | Every landing page | Add one picture (a card with a masked face, or the get-closer ladder) with alt text that describes it | Pages with only text look thin, and pictures can show up in image search |
| 8 | Footer (`page.tmpl`) | Add `/safety`, `/about` and `/faces` links | Trust, and it spreads link value to the new pages |
| 9 | FAQ blocks | Keep them for readers. Do not expect FAQ boxes in Google | Since Aug 8, 2023, Google shows FAQ rich results only for well-known government and health sites [54] |
| 10 | Home JSON-LD | Add `Organization` (name, logo, links to social profiles) and `WebSite` next to the `WebApplication` block | Helps Google show the brand name and logo |
| 11 | In-app words | The line "Kink-friendly, consent first" (`fine` in `web/core/words.js`) is drawn on the home page. Consider showing it after the visitor opens the form, not in the first view | Google may filter a whole site from SafeSearch results if it looks explicit [53]. The landing pages do not mention kink, which is right. This is a trade-off for you to decide |

### Technical SEO checklist

| Item | Status | Action |
|---|---|---|
| robots.txt | Exists, sensible | Keep. If a face share image is added (row 3 above), serve it from a path that is not under `/avatar/`, because `Disallow: /avatar/` also blocks link-preview bots |
| sitemap.xml | Exists | Add `lastmod` for `/`. Submit to Google Search Console and Bing Webmaster Tools on launch day |
| Canonical links | Landing pages yes, home no | Fix (row 2 above). Set `PUBLIC_URL` so canonicals never use a stray host |
| Server-rendered content | Landing pages yes, home no | Fix (row 1 above) |
| HTTPS | Ready: docs/deploy.md (HAProxy, Let's Encrypt, HSTS, post-quantum key exchange) | Turn it on with the domain. A `.app` domain forces HTTPS in browsers anyway |
| Speed | The bundle, Brotli and caching are done | Test the home page and one landing page in PageSpeed Insights (mobile). Self-host the fonts: it removes a connection to Google and matches the privacy page's spirit |
| 404s | Not checked | Make sure unknown paths return a real 404, not the app with status 200 |
| VPN and hosting-provider block | Applies to sign-up and signed-in requests only (SPEC.md section 1) | Keep it that way. Googlebot and link-preview bots come from data centres. Add a test that public pages are never blocked |
| Country blocks (if UK or Australia are blocked) | Not built | Block the room, not the public pages. Show a plain page explaining why |
| Duplicate hosts | Unknown | Redirect `www` to the bare domain (or the reverse) with a 301 |
| Adult rating tag | None | Do not add `rating=adult` to the public pages. They are not explicit |
| Analytics | None, by design ("no trackers") | Use Search Console plus Drift's own server counts (section 5). Do not add Google Analytics; it would contradict the privacy page |
| Language | `lang="en"` | No hreflang needed (English only) |

### Domain choice

Checked on Nov 20, 2026 with WHOIS and the registries' RDAP services [81].
"Free" means not registered. Prices were not checked; some names can carry a
premium price.

| Domain | Status | For | Against |
|---|---|---|---|
| onlinechatwithstrangers.com | Free | .com, matches a phrase | 26 letters, hard to say, looks like the clone sites, does not say "Drift" |
| chatwithstrangers.chat | Free | Short, matches "chat with strangers" (27K US) | Generic; people will not remember it as "Drift" |
| chatwithstrangers.in | Free (the .in registry says "available", so it was released or never bought) | Exact match | Google treats a country domain like `.in` as aimed at India [86]. Wrong for a global site |
| driftchat.app | Free | Says the brand, short, `.app` forces HTTPS | "drift chat" searches show Salesloft's Drift for now [79] |
| driftroom.chat | Free | Says the brand, avoids the Salesloft clash, "room" matches the product | `.chat` is less familiar |
| driftchat.chat, joindrift.chat, thedrift.chat | Free | Brand | Weaker than the two above |
| drift.chat, driftchat.com, driftroom.app, joindrift.com, driftroom.com, chatwithstrangers.com | Taken | | |

**Advice:** make a **brand domain** the main site (driftroom.chat or
driftchat.app). Let the landing pages do the keyword work.

- Exact-match domains no longer get a special boost. Google cut low-quality
  exact-match domains in its 2012 "EMD" update [84].
- A chat site lives on people coming back and telling friends. That needs a
  name people remember.
- If you also want the keyword domains, register `chatwithstrangers.chat`
  and `onlinechatwithstrangers.com` and 301-redirect them to the main
  domain. Do not build separate sites on them.

You register the domains. This is your decision.

### Content that earns links

| Idea | Who links | Effort |
|---|---|---|
| "One room, 16,000 people, one CPU core": the load-test write-up from `docs/perf` | Show HN, Lobsters, r/golang, Go newsletters | Low (the data exists) |
| "How we built consent into a stranger chat": knocks, the get-closer ladder, view-once with watermarks, face blur | Trust-and-safety people, journalists covering Omegle's successors, online-safety charities | Medium |
| "Stranger chat in 2026": a public data report using the numbers in this doc, with sources | Journalists, bloggers writing "Omegle alternatives" | Medium |
| The face maker (`/faces`): "what animal is your name?" | Social shares, small blogs | Low |
| Monthly "Drift by the numbers": busiest hour, most-used tags, letters sent (counts only, nothing personal) | Small press, social posts | Low, after launch |

### Link-building plan (90 days)

**Target: 20 to 40 linking domains by day 90.** This is our estimate:
about 8 directories, 1 to 2 launch sites, 2 to 5 listicles, 3 to 10 blogs or
newsletters, and a few forum mentions. Most directory links are `nofollow`.
They still bring visitors and help Google find the site.

| Where | How | Cost | Notes |
|---|---|---|---|
| AlternativeTo | Add Drift yourself, then "Suggest alternatives" on the Omegle page, which lists 64 alternatives and marks Omegle discontinued [41] | Free | Moderated. Write a plain, honest description |
| SaaSHub | Free submission; you must list competitors [40] | Free | It refuses waitlist pages and products that are not live |
| Product Hunt | Launch day (section 4) | Free | Keep the listing safe for work |
| Uneed | Free (date about 50 days out) or 39.99 USD to choose the date [38] | 0 to 40 USD | |
| BetaList | Paid only; refunded if not picked [37] | Price shown at checkout | Needs your own domain |
| Peerlist Launchpad | Weekly launches, free [39] | Free | Reported to remove "adult content" (secondary source) [39]. Medium risk |
| Indie Hackers | A build-in-public post | Free | |
| "Best Omegle alternatives" listicles | Email the writers through contact pages: softwaretestinghelp (invites suggestions), Techloy, MakeTechEasier, ProPrivacy, Comparitech, SlashGear [32] | Free | Send a short note: what is new, the safety design, a test login. Expect 1 to 3 yeses out of 20 emails (our estimate) |
| Paid list placements | top10.com says payments affect order and scores [32] | Varies | Only if the link is marked `rel="sponsored"`. Unmarked paid links break Google's link spam rules [52]. We would skip this |

---

## 4. Where to promote at launch

### Channels ranked

Reach and fit are our judgement. Rules are from each platform's own pages
where we could read them.

| Rank | Channel | Reach | Cost | Fit | Ban risk | Verdict |
|---|---|---|---|---|---|---|
| 1 | Google search (SEO) | Highest, slow (months) | Free | High | Low if no doorway pages | Do from day 1 |
| 2 | AlternativeTo, SaaSHub, Uneed | Medium | Free to 40 USD | High (people looking for Omegle alternatives) | Low | Do in launch week |
| 3 | Short video (TikTok, Reels, Shorts) | High if one video hits | Free (time) | Medium | Medium (sexual themes lose reach) | Test 3 posts a week |
| 4 | Show HN | One-day spike | Free | Low audience fit, high link value | Low | Do it once, with the tech story |
| 5 | Product Hunt | One-day spike | Free | Low to medium | Low if safe for work | Do it once |
| 6 | Listicle outreach | Slow, lasting | Free | High | None | Weekly |
| 7 | Reddit (a few allowed places) | Medium | Free | Medium | **High** | Careful, rules first |
| 8 | X | Low at start | Free | Medium | Low | Build-in-public posts |
| 9 | Paid: creators | Medium | Paid | Medium | Low if disclosed | In the 500 and 5,000 USD plans |
| 10 | Paid: Google, Meta, TikTok ads | High | Paid | Blocked or gated | Account bans | Not before the checks below |
| 11 | Adult ad networks | High, poor quality | Paid | Wrong audience | Brand damage | Do not use |
| 12 | Discord server lists | Low | Free | Poor (sends people to Discord) | Medium | Skip |

### Rules for each channel

**Hacker News (Show HN)** [35]
- "Show HN is for something you've made that other people can play with."
- "Make it easy for users to try your thing out, ideally without barriers
  such as signups or emails." Drift fits, because guests need no sign-up.
- "Please don't ask friends to upvote or comment."
- **Angle:** the engineering (Go, no build step, 16,000 people on one core)
  and the safety design. Expect hard questions about moderation and minors.
  Have honest answers ready.

**Product Hunt** [36]
- Launches go live at 12:01 am Pacific time and run for one day.
- "Never ask for upvotes." No paid votes, no extra accounts, no mass DMs.
- Its guidelines ban "sexually explicit" language. Keep the listing, the
  screenshots and the tags safe for work. Do not mention kink.
- You need a personal account; company accounts cannot post.

**Reddit**
- We could not read Reddit's own pages from our tools (blocked). The rules
  below are from secondary sources. **Read each subreddit's sidebar rules on
  the day before posting.**
- Reddit dropped its "1 in 10" self-promotion rule as a site-wide policy in
  2017. Each subreddit now sets its own rules [80]. Spam and vote
  manipulation are still banned site-wide. Reddit can ban a domain across
  the whole site.

| Subreddit | Self-promotion | Notes |
|---|---|---|
| r/SideProject | Generally allowed, for feedback | Post as "I built this, what do you think?" |
| r/webdev | Showoff Saturday only; "commercial promotion" not allowed | Lead with the tech |
| r/startups | Only in the pinned "Share your startup" thread | |
| r/golang | Not verified | A technical write-up, not an ad |
| r/alphaandbetausers, r/InternetIsBeautiful, r/indiehackers | Not verified | Read the rules first |
| r/MakeNewFriendsHere | 18+, "No NSFW" (secondary source) [34]; promotion rule not found | Assume no promotion |
| r/r4r, r/Needafriend, r/lonely, r/chat, r/kik, r/dirtypenpals, r/BDSMcommunity, r/roleplay | Not verified | **Assume promotion is banned.** Posting links to your site in lonely and friend subreddits reads as spam that targets vulnerable people. This is the fastest way to get the domain banned |

**TikTok, Instagram Reels, YouTube Shorts**
- TikTok bans sexual services. It keeps sexually suggestive videos up but
  keeps them off the For You feed. This is from a secondary summary
  (desking.app, Aug 2026), because TikTok's own page did not load. A link in
  the bio needs 1,000 followers or a business account (also secondary: Buffer
  and rocketlink.io).
- YouTube bans "links to pornography" in descriptions and comments [45].
  Drift is not porn. But do not tease sexual content next to the link.
- Omegle-style reaction and prank videos earned millions of views. In May
  2026, Twitch explicitly allowed streaming from random video-chat sites
  [46]. Those are video formats. Drift is text, so it needs different ideas.
- **Content ideas for a text app:**
  - "Letters from strangers": read out real letters, with the writer's
    permission and no names.
  - "Knocks that worked": the best first lines, sent in by users who opted
    in.
  - "What animal is your name?" (the face maker).
  - "3 am in the room": a staged screen recording with staff accounts, not
    real users.
  - Founder build-in-public clips.
  - Never film real users' chats without their consent.

**X**
- Consensual adult content is allowed when it is marked sensitive, but not
  in profile pictures or banners. We could not read X's help pages, so this
  is from news reports. For Drift, use X for build-in-public posts and
  support. No sexual content.

**Discord**
- 13+ platform [42]. Server lists (Disboard, top.gg, discord.me) require
  sexual themes to be marked NSFW. top.gg bans any mature terms on a listing
  page [44].
- A Discord server sends people to Discord, a competitor. Skip it, except
  perhaps a small safe-for-work feedback server for early users.

### Paid ads: does Drift qualify?

| Platform | Rule | Drift today |
|---|---|---|
| Google Ads | "Dating and companionship" ads need Google certification. "Sexual fetish dating" and "chat apps that feature nudity, partial nudity, or sexually suggestive content" are restricted [47]. Sexual ads cannot run on Display, YouTube or AdMob, and must not target minors [48] | The dom, sub and kink tags put Drift in the restricted group. Apply for certification, and only advertise if approved. Expect "restricted" at best |
| Meta (Facebook, Instagram) | "Ads for dating services are only allowed with prior written permission." 18+ targeting only. No sexual emphasis [49] | Likely treated as dating. Needs written permission first. Do not run ads without it |
| TikTok Ads | Dating, friendship and chat-room ads must target 18+, through a TikTok sales rep. Apps "purely designed for casual sex" are banned (secondary source) | Possible only through a rep. Low priority |
| X Ads | Dating needs prior authorisation and 21+ targeting. "Sex-focused dating" falls under adult rules [50] | Possible, needs authorisation |
| Reddit Ads | Ads for "adult-oriented products and services" banned since April 2019 [51]. The current dating rule was not verified | Probably not allowed |
| Adult ad networks (ExoClick, TrafficJunky, JuicyAds, TrafficStars) | Allowed, with small minimum deposits (third-party blogs; not verified) | **Do not use.** Wrong audience (people looking for porn), bot traffic, and it ties the brand to porn ads. That hurts with payment companies and press, and might affect how Google classifies the site |

**Bottom line on paid ads:** for the first 90 days, paid budget is safer
spent on creators who disclose the ad (#ad) than on ad platforms.

### Things that would get Drift or its accounts banned (never do these)

- Fake users, bots that act like people, or staff pretending to be ordinary
  users. **Never run `cmd/simulate` bots on the live site.** They are for
  load tests only.
- Fake reviews (on Product Hunt, AlternativeTo, Trustpilot or app stores),
  or asking friends to upvote.
- Many accounts, or paid votes or comments.
- Posting the link in friend, lonely or kink subreddits without clear
  permission in the rules.
- Mass DMs on Discord, Reddit or X.
- Doorway pages, or pages written only for keywords (search for "omegle
  kids" must never be targeted).
- Paid links not marked `rel="sponsored"`.
- Ads that suggest sex, or ads that could reach under-18s.

---

## 5. Launch plan

### The cold-start problem, solved honestly

An empty room is the biggest risk. Fix it by putting people in the same
place at the same time, not by faking activity.

1. **Open hours.** Pick one window and keep it every night: for example
   9 pm to 1 am India time (IST), or 9 pm to 1 am US Eastern time. Show the
   hours on the home page: "The room is busiest 9 pm to 1 am IST." Outside
   those hours the room stays open, and members can leave letters and
   "pick this up tomorrow" promises.
2. **Launch one time zone first.** India has the largest share of
   text-chat traffic (section 1), and the moderators can be awake then. US
   evening is India's morning, so add it only when you have moderators for
   it. This is your decision.
3. **Waitlist.** Before launch, collect emails on a simple "We open on
   [date] at 9 pm IST" page. Email everyone 1 hour before the first open
   hour. Collect the emails with consent and delete the list after launch.
4. **Staff in the room, clearly marked.** The founder and moderators chat
   in the room during open hours with a visible staff badge. They ask a
   "question of the night". This is honest seeding.
5. **Theme nights.** One a week, for example "Sunday letters" or "English
   practice hour", to give people a reason to arrive at the same time.
6. **Bring a friend.** Members can share a link to Drift. Do not reward
   invites with anything that would make people spam.
7. **Women first.** Ask early women users what made them stay or leave.
   Feature the safety tools on the landing pages and in videos. Do not
   market with "girls" keywords.

### 90-day plan

**Pre-launch (4 weeks before)**

| Week | Actions |
|---|---|
| -4 | Choose and register the domain. Fill in `SITE_OPERATOR`, `SITE_CONTACT` and `SITE_JURISDICTION`. Decide on the UK and Australia (section 6). Start a trademark check for "Drift" |
| -3 | Build `/safety`, `/omegle-alternative` and `/about`. Do the on-page fixes (section 3). Add the funnel counters (below). Set up Search Console and Bing Webmaster Tools |
| -2 | Waitlist page live. Recruit 10 to 20 friendly testers (aim for half women) and run 3 test open hours. Write the Show HN and Product Hunt text. Make the share image |
| -1 | Submit to AlternativeTo and SaaSHub (once the site is live and public). Book a Uneed date. Email 20 listicle writers. Brief the moderators and set their rota |

**Launch week (week 1)**

| Day | Action |
|---|---|
| Mon | Soft open: waitlist only, first open hour |
| Tue | Show HN (tech and safety story). Answer every comment |
| Wed | Open hour plus fixes from Tuesday's feedback |
| Thu | Product Hunt (12:01 am Pacific). Do not ask for upvotes |
| Fri | r/SideProject post. Indie Hackers post |
| Sat | r/webdev Showoff Saturday |
| Sun | First theme night. Review the week's funnel numbers |

**Weeks 2 to 13**

| Weeks | Focus | Actions |
|---|---|---|
| 2 to 3 | Fix the funnel | Find the biggest drop (usually card to first message). Change one thing at a time. Talk to 5 users a week. Post 3 short videos a week |
| 4 to 5 | Content | Publish the "16,000 on one core" post and the consent-design post. Pitch both to newsletters. Add `/text-chat` |
| 6 to 7 | Listicles and press | Follow up with the listicle writers. Pitch the consent design to journalists covering Omegle's successors. Apply for Google Ads certification if you want ads |
| 8 to 9 | Retention | Push "keep your name" (become a member) after good chats. Measure promises kept and letters. Add a second open-hours window only if there are moderators for it |
| 10 to 11 | Paid test (500 or 5,000 USD plans only) | Creator posts with #ad. Measure the cost per person who sends a first message |
| 12 to 13 | Review | Compare against the KPI targets. Decide: more rooms? A second time zone? Monetisation? |

### Budget, three scenarios

| Item | 0 USD | About 500 USD | About 5,000 USD |
|---|---|---|---|
| Domain | Your cost | Your cost | Your cost |
| Directories | Free listings only | Uneed "skip the line" (39.99 USD) [38]; BetaList (price at checkout, refunded if not picked) [37] | Same |
| Creators (TikTok, Reels, Shorts), ads disclosed | Your own videos | 2 to 3 small creators, about 300 USD | 8 to 12 creators, about 2,000 USD |
| Ad platforms | None | None | About 1,000 USD, only if Google certification or Meta permission is granted; otherwise move it to creators |
| Lawyer review of the terms, privacy and safety pages | None (higher risk) | None | About 1,000 USD (our guess at a small fixed-fee review; get quotes) |
| Age checks (if you serve the UK) | Block the UK | Block the UK | Test a vendor (pricing not checked) |
| Design (share image, video edits) | You | About 100 USD | About 500 USD |
| Spare | | About 60 USD | About 500 USD |

Every price not marked with a source is our estimate. Get real quotes.

### Funnel and what to measure

```
Visit a public page
  -> Open the card form           (counted by GET /auth/challenge)
    -> Enter the room             (guest created or member signed in)
      -> First message            (in the room, or a knock)
        -> Chat opened            (a knock answered: the door opens)
          -> Get closer           (both agreed)
            -> Come back          (next day, next week)
```

Opening the form already fetches a proof-of-work challenge
(`GET /auth/challenge`), so counting challenges gives "form opened" for free.

**Counts to add** (server-side counts only; no personal data, no tracking
cookies, in keeping with the privacy page):

| Count | How | Where to show |
|---|---|---|
| Page views by landing path and referrer domain | A counter in `internal/site` handlers (path plus `Referer` host only) | Admin overview, daily |
| Forms opened | Count `GET /auth/challenge` | Overview |
| Entered, by channel | Save a short `ref` code (from `?ref=hn`, `?ref=ph`, `?ref=tiktok`) on the guest or member at sign-up | Overview, "by channel" |
| First message | First room message or knock per person | Overview |
| Knocks sent, answered, declined, unanswered | Already in the knock flow; add daily counts | Overview |
| Chats opened, get-closer reached | Door open and closer events per day | Overview |
| Online by gender (share of women) | The overview already has country and tags; add gender | Overview, live |
| Time to first reply in the room (median) | The time between a newcomer's first room line and the first reply mentioning them | Overview |
| Members' return on day 1 and day 7 | From sign-in dates | Overview, weekly |
| Guests coming back | Count "Continue as <name>" uses (the card already lives in the browser) | Overview |
| Reports and blocks per 1,000 chats | Already counted; turn into a rate | Overview |
| Peak concurrent | Already in the capacity monitor | Capacity tile |
| Daily snapshot table | Store the day's totals, because messages and guests are deleted after a few days | For trends |

### KPIs and targets

These targets are our estimates for planning, not forecasts. They assume the
0 to 500 USD plans. Use the 5,000 USD plan to aim higher on visitors only.

| KPI | Definition | Day 30 target | Day 90 target |
|---|---|---|---|
| Visitors | People a day on public pages and home | 300 | 1,500 |
| Entry rate | Entered the room / opened the form | 60% | 70% |
| First message rate | Sent a room message or knock / entered | 50% | 60% |
| Chats opened | Doors opened per day | 50 | 400 |
| Knock answer rate | Answered / sent | 30% | 40% |
| Women online | Share of people online who chose "woman" | 15% | 25% |
| Day 1 return (members) | Came back the next day | 20% | 25% |
| Day 7 return (members) | Came back on day 7 | 8% | 12% |
| Peak concurrent | Most people online at once | 40 | 200 |
| Time to first reply | Median, in open hours | Under 60 s | Under 20 s |
| Reports per 1,000 chats | Lower is better | Track | Falling |
| CAC (paid only) | Spend / people who sent a first message | Track | Under 0.30 USD (India), under 1 USD (US): our ceilings, not benchmarks |

Why these numbers: social apps keep about 32% on day 1 and 12% on day 7
[19]. A website without push notifications should expect less, so we start
below that. 200 peak concurrent is about 1.3% of the tested capacity of 16,000,
so the server will not be the limit.

---

## 6. Legal and trust: what shapes marketing

This is a practical summary, not legal advice. Get a lawyer before
advertising in any of these markets.

### What applies where

| Market | What applies | Before serving or advertising there |
|---|---|---|
| **UK** (Online Safety Act) | Illegal-harms duties apply to every user-to-user service, whatever its size [60]. Every service needs a children's access assessment. You can only conclude children cannot get in "if you have highly effective age assurance" [56]. **Self-declaration of age is not enough** [55]. Ofcom has fined a porn company 1M GBP for weak age checks [57] and fined 4chan [58]. It is investigating two chat-room sites (Teen-Chat, Chat-Avenue) over grooming and private messaging [31] | Written risk assessment and children's access assessment. Then either **real age checks** (face age estimate, photo ID, credit card and similar [55]) before the room or private photos, **or block the UK** until you have them. Our advice: block the UK at launch |
| **EU** (Digital Services Act, GDPR) | Micro and small companies are exempt from most platform duties, including Article 28 on minors [63]. Still required: contact points for authorities and users, a legal representative in the EU if you have no office there, clear terms, a notice-and-action system, and a statement of reasons when you remove content or ban someone [63]. GDPR: tags like "dom", "sub" and "kink curious" and private photos are probably "sex life" data, which needs explicit consent | Name an EU representative (DSA and GDPR). Add a "report illegal content" route and send a reason with every removal or ban. Ask for explicit consent for sensitive tags. The EU's age-check app should be live in member states by Dec 31, 2026 [65]; watch it as a cheap way to check age |
| **US** | About 27 states require age checks for sites where more than a third of the material is sexual and harmful to minors [68][66]. The Supreme Court upheld Texas's law in June 2025 [67]. Drift does not publish porn, so it is probably outside these laws (our reading; untested). **TAKE IT DOWN Act:** platforms must remove reported intimate images shared without consent within 48 hours. The FTC has enforced it since May 19, 2026 [69]. Child sexual abuse material must be reported to NCMEC, and the material kept for 1 year [70]. Section 230 does not cover helping prostitution (FOSTA) | A takedown form for intimate images, a 48-hour process, NCMEC CyberTipline registration and a written process. Keep banning "selling sex" (already in the terms) |
| **Australia** | Since Mar 9, 2026, an industry code covers messaging, chat rooms and dating. It requires age checks stronger than self-declaration before access to sexual material [73]. The under-16 social media ban (from Dec 10, 2025) excludes messaging services; whether it covers stranger chat is untested [72]. eSafety got OmeTV pulled from Australian app stores [13] | Real age checks before private photos, or block Australia. Our advice: block at launch |
| **India** | IT Rules: a grievance officer named on the site. 2026 changes: act on government orders within 3 hours, remove intimate images within 2 hours, resolve complaints within 7 days [74]. The data law (DPDP Rules 2025) needs verified parental consent for anyone under 18, phasing in by about May 2027 [75] | Name a grievance officer on the site. A 2-hour takedown path for intimate images. Since Drift is 18+, plan how to keep under-18s out by May 2027 |

### App stores (if a Capacitor app is planned)

- **Apple:** Guideline 1.2 now says apps "used primarily for... Chatroulette-
  style experiences, random or anonymous chat... do not belong on the App
  Store and may be removed without notice" [10]. This was added in February
  2026 [11], and Apple removed Azar soon after [12]. Apple also wants apps
  to be more than "a repackaged website" (4.2) [10]. **An iOS Drift app is
  very likely to be rejected.**
- **Google Play:** apps that randomly connect strangers, or let users talk
  anonymously, "are required to use the Play Console functionality and tools
  to block minors" [76]. They also need a public standard against child
  sexual abuse, an in-app feedback tool and a child-safety contact [77].
  Possible, but only with these in place.
- **Plan:** stay on the web. Make Drift installable from the browser (a
  PWA: manifest and icons). Revisit app stores only if Drift ever has real
  age checks.

### Trust items that help every channel

- A `/safety` page with the rules, the report flow, response times, the
  intimate-image takedown form and a child-safety statement.
- A named operator and a real contact (today the pages say "[to be added]").
- Moderator coverage during every open hour.
- An image hash check against known abuse material before any photo is
  shown (strongly advised; several of the laws above expect it).

---

## 7. Making money (briefly)

Money is not needed in the first 90 days. When it is, choose options that do
not hurt trust:

| Option | Fit | Notes |
|---|---|---|
| Supporter membership (monthly) | Good | Perks that do not hurt others: keep more letters, longer chat history, extra auras, a supporter mark. Never sell priority over other people's attention |
| One-time "keep my name" or custom face colour | Good | Small, honest |
| Paid gender filter | **Avoid** | Emerald Chat and Azar charge for it [30]. It turns women into a product and goes against Drift's gender-hiding design |
| Ads | **Avoid** | The landing pages promise "no ads". Adult ad networks would damage the brand |
| Selling data | **Never** | It goes against the privacy page |

Payment companies treat anything kink-related as high risk. Check the
payment provider's rules before building paid features.

---

## Decisions for you

1. **Domain:** driftroom.chat or driftchat.app as the main site (our
   advice), with keyword domains redirecting to it if you want them.
2. **First market and open hours:** India evening (IST), US evening, or
   both. Both needs two moderator shifts.
3. **UK and Australia:** block them at launch, or pay for real age checks.
4. **Budget:** 0, about 500 or about 5,000 USD.
5. **Nudity in private photos:** allowing it raises the legal bar in the
   UK, Australia and app stores. Banning it lowers that bar.
6. **Kink words on the home page:** keep them in the first view, or move
   them inside the form.
7. **Operator, contact and jurisdiction** for the legal pages, plus the EU
   representative and an Indian grievance officer.
8. **Trademark:** a check on "Drift" for chat software before you spend on
   the brand.

---

## Sources

All web sources were seen between Nov 19 and Nov 20, 2026 unless a date is
given.

1. NPR, "Omegle shuts down", 2023-11-09. https://www.npr.org/2023/11/09/1211807851/omegle-shut-down-leif-k-brooks
2. NBC News, Omegle shutdown, 2023-11-09. https://www.nbcnews.com/tech/social-media/omegle-shut-down-did-why-leif-k-brooks-shutdown-alternatives-rcna124393
3. Fast Company, Omegle founder's goodbye message, Nov 2023. https://www.fastcompany.com/90980182/omegle-founder-shutdown-wild-goodbye-message
4. Statista (Similarweb data), monthly visits to omegle.com, Nov 2022 to Jan 2023 (read from the search summary; the page was blocked). https://statista.com/statistics/1368245/global-monthly-visits-to-omegle
5. Semrush, omegle.com, Oct 2026 data, updated 2026-11-11. https://www.semrush.com/website/omegle.com/competitors
6. Semrush website overviews, Oct 2026 data, updated 2026-11-11: https://www.semrush.com/website/ome.tv/overview/ and the same path for chatiw.com, chatib.us, monkey.app, omegleweb.io, y99.in, ometv.chat, talkwithstranger.com, chitchat.gg, thundr.com, chatroulette.com, emeraldchat.com, 321chat.com, omegle.fm. Chat-avenue.com (9.6M) and chatspin.com (2.38M) are from Semrush competitor lists, e.g. https://www.semrush.com/website/ome.tv/competitors
7. ToolMage, Uhmegle traffic, updated 2026-06-15 (an aggregator that does not name its source; weak). https://www.toolmage.com/en/tool/uhmegle/
8. Ahrefs keyword and traffic pages (ahrefstop.com, branded "AhrefsTop", "(c) 2026 Ahrefs"), US volumes, seen 2026-11-20: https://ahrefstop.com/websites/ome.tv, https://ahrefstop.com/websites/talkwithstranger.com, https://ahrefstop.com/websites/chitchat.gg, https://ahrefstop.com/websites/chatib.us, https://ahrefstop.com/websites/y99.in, https://ahrefstop.com/websites/emeraldchat.com, https://ahrefstop.com/websites/umingle.com
9. Semrush, omegleweb.io overview (India keyword volumes), Oct 2026. https://semrush.com/website/omegleweb.io/overview
10. Apple, App Review Guidelines (1.2 and 4.2), fetched 2026-11-20. https://developer.apple.com/app-store/review/guidelines/
11. 9to5Mac, "Apple says random or anonymous chat apps no longer welcome", 2026-02-06. https://9to5mac.com/2026/02/06/apple-says-random-or-anonymous-chat-apps-no-longer-welcome-on-the-app-store/
12. Match Group 2025 Annual Report and 10-K (Azar revenue; Apple removal on Feb 22, 2026). https://s203.q4cdn.com/993464185/files/doc_financials/2025/ar/Match-Group-2025-Annual-Report.pdf and https://www.sec.gov/Archives/edgar/data/891103/000089110326000025/mtch-20251231.htm
13. eSafety Commissioner, OmeTV removed from app stores in Australia, 2025-10-28. https://www.esafety.gov.au/newsroom/media-releases/eSafety-secures-removal-of-video-chat-service-used-for-child-grooming
14. NBC News, Wizz removed from Apple and Google stores, Jan 2024. https://www.nbcnews.com/tech/social-media/wizz-tinder-app-aimed-teens-removed-apple-google-stores-rcna136607
15. CBS News on the Washington Post's App Store analysis (Monkey), Nov 2019. https://www.cbsnews.com/news/more-than-1500-reports-of-unwanted-sexual-behavior-in-the-apple-app-store-washington-post-reports/
16. WHO, Commission on Social Connection, 2025-06-30. https://www.who.int/news/item/30-06-2025-social-connection-linked-to-improved-heath-and-reduced-risk-of-early-death
17. Gallup, "Younger men among the loneliest in the West", 2025-05-21. https://news.gallup.com/poll/690788/younger-men-among-loneliest-west.aspx
18. Gallup, loneliness in America, 2024. https://news.gallup.com/poll/651881/loneliness-america-rising-particularly-young-people.aspx
19. MWM, N-day retention benchmarks (social and communication apps, US, Q3 2025 cohorts; vendor data). https://mwm.ai/glossary/n-day-retention
20. Stream, app retention guide (compiles Adjust and AppsFlyer benchmarks). https://getstream.io/blog/app-retention-guide
21. Andrew Chen, The Cold Start Problem. https://andrewchen.com/solve-a-hard-problem-cold-start-problem/
22. LBC, video chatrooms investigation (Uhmegle), 2025-10-09, updated 2026-02-10. https://www.lbc.co.uk/news/exclusive/video-chatrooms-british-children/
23. Safer Schools, Emerald Chat safeguarding update, 2023-08-10. https://oursaferschools.co.uk/2023/08/10/emerald-chat-safeguarding-update/
24. Trustpilot, Emerald Chat reviews. https://ca.trustpilot.com/review/emeraldchat.com
25. Internet Matters, Y99 guide. https://www.internetmatters.org/advice/apps-and-platforms/social-media/y99-chat/
26. DatingScout, Chatiw review, Jun 2026. https://www.datingscout.com/chatiw/review
27. Wikipedia, OmeTV. https://en.wikipedia.org/wiki/OmeTV
28. Yubo newsroom, age verification for all users. https://www.yubo.live/newsroom/yubo-to-become-first-major-social-media-platform-to-age-verify-100-of-its-users
29. Biometric Update, Wizz adds Yoti age checks, Feb 2024. https://www.biometricupdate.com/202402/wizz-dials-up-biometrics-from-yoti-to-prevent-sextortion-achieve-eu-compliance
30. Apple App Store, Azar listing (in-app purchases, age rating). https://apps.apple.com/in/app/azar-video-chat-meet-friends/id972558973
31. Ofcom, investigations into Teen-Chat and Chat-Avenue, 2026-04-21 (widened 2026-08-20). https://www.ofcom.org.uk/online-safety/illegal-and-harmful-content/ofcom-investigates-telegram-and-teen-chat-sites and https://www.ofcom.org.uk/online-safety/illegal-and-harmful-content/investigation-into-the-provider-of-chat-avenue-and-its-compliance-with-duties-to-protect-its-users-from-illegal-content
32. "Best Omegle alternatives" listicles: https://www.softwaretestinghelp.com/sites-like-omegle/ (updated 2026-09-27); https://top10.com/best-lists/best-omegle-alternatives (2025-12-22); https://www.techloy.com/best-omegle-alternatives-in-2026-from-introvert-friendly-women-approved-platforms-to-high-speed-extrovert-roulettes/ (2026-06-29); https://proprivacy.com/vpn/guides/best-omegle-alternatives (2024-05-24); https://comparitech.com/blog/vpn-privacy/best-omegle-alternatives (2024-04-24); https://www.slashgear.com/1486731/best-omegle-alternatives-online-chatting (2024-01-07); https://maketecheasier.com/best-omegle-alternatives/ (2024-02-01)
33. Semrush, disboard.org overview. https://cw.semrush.com/website/disboard.org/overview
34. The Hive Index, r/MakeNewFriendsHere. https://thehiveindex.com
35. Hacker News, Show HN guidelines. https://news.ycombinator.com/showhn.html
36. Product Hunt help center: launch timing https://help.producthunt.com/en/articles/17734355 ; upvote rules https://help.producthunt.com/en/articles/17734384 ; community guidelines https://help.producthunt.com/en/articles/3615694
37. BetaList FAQ. https://betalist.com/faq
38. Uneed pricing. https://www.uneed.best/pricing
39. Peerlist Launchpad help. https://help.peerlist.io/individual/launchpad/introduction (the "adult content" removal claim is from a secondary source, saascity.io)
40. SaaSHub, submit a product. https://www.saashub.com/services/submit
41. AlternativeTo, Omegle page. https://alternativeto.net/software/omegle/about/
42. Discord Terms of Service and Community Guidelines. https://discord.com/terms and https://discord.com/guidelines
43. Discord, teen-by-default settings press release, 2026-02-09 (rollout delayed to H2 2026 on 2026-02-24). https://discord.com/press-releases/discord-launches-teen-by-default-settings-globally
44. Discord server lists: Disboard guidelines https://disboard.org/site/guidelines ; discord.me NSFW guidelines https://discord.me/nsfw-guidelines ; top.gg listing rule (from a search summary)
45. YouTube policies: nudity and sexual content https://support.google.com/youtube/answer/2802002 ; external links https://support.google.com/youtube/answer/9054257
46. Tubefilter, Twitch allows random video-chat streaming after the "Omoggle" trend, 2026-05-06. https://www.tubefilter.com/2026/05/06/
47. Google Ads policy, Dating and companionship. https://support.google.com/adspolicy/answer/15327789
48. Google Ads policy, Sexual content. https://support.google.com/adspolicy/answer/6023699
49. Meta advertising standards, Dating. https://transparency.meta.com/policies/ad-standards/restricted-goods-services/dating-ads/
50. X Ads policy, adult or sexual products and services. https://business.x.com/en/help/ads-policies/ads-content-policies/adult-or-sexual-products-and-services.html
51. Free Speech Coalition, on Reddit's April 2019 ban of adult ads (2019). https://www.freespeechcoalition.com
52. Google Search, spam policies (doorway abuse, scaled content abuse, link spam). https://developers.google.com/search/docs/essentials/spam-policies
53. Google Search, explicit content and SafeSearch guidelines. https://developers.google.com/search/docs/specialty/explicit/guidelines
54. Google Search Central blog, "Changes to HowTo and FAQ rich results", 2023-08-08. https://developers.google.com/search/blog/2023/08/howto-faq-changes
55. Ofcom, age assurance (methods that can and cannot be highly effective), updated 2026-11-16. https://www.ofcom.org.uk/online-safety/protecting-children/age-assurance
56. Ofcom, children's access assessment duties. https://www.ofcom.org.uk/cy/online-safety/illegal-and-harmful-content/childrens-access-assessment-duties-under-the-online-safety-act
57. Ofcom, AVS Group fined 1M GBP, 2025-12-04. https://www.ofcom.org.uk/online-safety/protecting-children/ofcom-fines-porn-company-1million-for-not-having-robust-age-checks
58. Ofcom, 4chan fined, 2026. https://www.ofcom.org.uk/online-safety/illegal-and-harmful-content/4chan-fined-450000-for-not-protecting-children-from-online-pornography
59. Ofcom, online suicide forum fined 950,000 GBP, 2026. https://www.ofcom.org.uk/online-safety/illegal-and-harmful-content/ofcom-fines-online-suicide-forum-950000
60. Pinsent Masons, Ofcom's illegal harms regime, 2025. https://www.pinsentmasons.com/en-gb/out-law/analysis/ofcom-provides-online-safety-act-illegal-harms-regime
61. White & Case, Protection of Children Codes in force, 2025. https://www.whitecase.com/insight-alert/uk-online-safety-act-protection-children-codes-come-force
62. Ofcom, register of categorised services, 2026-07-10. https://www.ofcom.org.uk/online-safety/illegal-and-harmful-content/register-of-categorised-services-and-list-emerging-category-1-services
63. Digital Services Act, Article 19 (micro and small enterprise exemption). https://www.springlex.eu/en/packages/dsa/dsa-regulation/article-19/
64. European Commission, guidelines on protection of minors (Article 28), 2025-07-14. https://digital-strategy.ec.europa.eu/en/library/commission-publishes-guidelines-protection-minors
65. European Commission, EU age verification app rollout, Apr 2026. https://digital-strategy.ec.europa.eu/en/news/commission-urges-member-states-rollout-eu-age-verification-app
66. Texas Civil Practice and Remedies Code, chapter 129B. https://statutes.capitol.texas.gov/Docs/CP/htm/CP.129B.htm
67. Congressional Research Service, Free Speech Coalition v. Paxton (2025-06-27). https://www.everycrsreport.com/reports/LSB11354.html
68. Free Speech Coalition, age verification FAQ (27 states as of June 2026). https://www.freespeechcoalition.com/faq ; Mayer Brown, children's privacy mid-year update, Aug 2026. https://www.mayerbrown.com/es/insights/publications/2026/08/childrens-privacy-mid-year-update-key-legislative-developments-and-emerging-trends-for-businesses
69. FTC, begins enforcing the TAKE IT DOWN Act, May 2026. https://www.ftc.gov/news-events/news/press-releases/2026/05/ftc-begins-enforcing-take-it-down-act
70. REPORT Act, Public Law 118-59, 2024-05-07. https://www.congress.gov/118/plaws/publ59/PLAW-118publ59.htm
71. 28 CFR 75.1 (2257 record-keeping definitions). https://www.ecfr.gov/current/title-28/chapter-I/part-75/section-75.1
72. eSafety, social media minimum age FAQs. https://www.esafety.gov.au/about-us/industry-regulation/social-media-age-restrictions/faqs
73. eSafety industry codes page https://www.esafety.gov.au/node/1467 ; HSF Kramer, new codes require age checks for explicit content, Sep 2025. https://www.hsfkramer.com/fr/insights/2025-09/new-online-safety-codes-require-age-verification-for-explicit-content
74. MeitY, IT Rules 2021 FAQ https://static-ai.asianetnews.com/FAQ_Intermediary_Rules_2021.pdf ; Drishti IAS, IT Amendment Rules 2026, 2026-02-12. https://www.drishtiias.com/daily-updates/daily-news-analysis/information-technology-amendment-rules-2026/print_manually
75. Business Today, DPDP Rules 2025 notified, 2025-11-19. https://www.businesstoday.in/tech-today/news/story/final-dpdp-rules-2025-notified-global-tech-platforms-to-face-stricter-obligations-higher-penalties-502827-2025-11-19
76. Google Play, Age-restricted content and functionality policy (random and anonymous chat must block minors). https://support.google.com/googleplay/android-developer/answer/17036597
77. Google Play, Child Safety Standards policy. https://support.google.com/googleplay/android-developer/answer/14747720
78. TechCrunch, Apple's new age ratings, 2025-07-25. https://techcrunch.com/2025/07/25/apple-broadens-app-stores-age-rating-system
79. Salesloft Drift being sunset (secondary sources): Kommunicate, updated 2026-09-10 https://www.kommunicate.io/blog/drift-alternatives/ ; Warmly https://www.warmly.ai/p/blog/blogdrift-shutting-down-best-alternative-2026
80. Reddit r/modnews admin post on spam and the 1-in-10 guideline, 2017 (read through a mirror; Reddit itself was blocked). https://reddit.rtrace.io/r/modnews/comments/6bj5de/state_of_spam
81. Our own domain checks, 2026-11-20: `whois` for .com and the .in registry (whois.nixiregistry.in); RDAP at rdap.identitydigital.services for .chat and pubapi.registry.google for .app.
82. ISPreview, Ofcom sets out age checks for the UK under-16 social media ban, Oct 2026. https://www.ispreview.co.uk/index.php/2026/10/ofcom-sets-out-highly-effective-uk-age-checks-for-under-16s-social-media-ban.html
83. Crowell, House advances kids online safety bill, 2026. https://www.crowell.com/en/insights/client-alerts/house-advances-bipartisan-kids-online-safety-bill-but-senate-showdown-looms
84. Search Engine Roundtable, Google EMD update, Sep 2012. https://www.seroundtable.com/google-emd-update-15776.html
85. Ofcom, enforcement programme on age assurance, Jul 2025. https://www.ofcom.org.uk/online-safety/protecting-children/enforcement-bulletin-enforcement-programme-to-protect-children-from-harmful-content-through-the-use-of-age-assurance
86. Google Search, managing multi-regional and multilingual sites (country domains signal a country). https://developers.google.com/search/docs/specialty/international/managing-multi-regional-sites
87. Helplama, Omegle statistics (aggregator citing Similarweb; not verified). https://helplama.com/omegle-stats

**Gaps we could not fill:** Similarweb pages, Reddit's own rule pages,
TikTok's guidelines page and X's help pages would not load from our tools.
We found no free keyword difficulty scores and no Google Trends commentary
since 2023. We found no reliable study of stranger-chat users' gender or
motives, and no traffic for Uhmegle or Umingle on Semrush. Fill these with
Search Console data after launch and by reading Reddit rules by hand.
