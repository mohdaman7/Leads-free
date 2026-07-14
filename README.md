# Gulf Leads

A tiny local tool to track hotel & restaurant prospects in the Gulf
(UAE, Saudi Arabia, Qatar, Kuwait, Bahrain, Oman) for web-dev outreach.
Flag which businesses have **no / weak website**, then export the list to PDF.

Standard library only — no dependencies to install.

## Run

```bash
cd gulf-leads
go run .
```

Then open **http://localhost:8080** in your browser.
(Use a different port with `PORT=9000 go run .`)

## Auto-import real businesses (OpenStreetMap)

Click **🗺 Import from map**, pick a country + city (English name, e.g. Dubai,
Doha, Riyadh) + category, and hit Import. It pulls real businesses from
OpenStreetMap's Overpass API — **free, no API key**. Businesses with no website
in the data are flagged as your "no website" leads.

- Big cities (Dubai, Doha, Riyadh, Jeddah) return the most results.
- If it says "all mirrors busy", the public servers are overloaded — wait a
  moment and retry (it already tries 4 mirrors automatically).
- "No website" here means OSM has no site recorded — usually a real gap, but
  worth a quick check before you pitch.

For richer/more complete data you'd use the **Google Places API** (needs a paid
Google Cloud API key) — not wired up yet; ask if you want it.

## How to use it manually

1. Research businesses on **Google Maps** ("Kerala restaurant Dubai", etc.).
   The listing shows a phone number and a **Website** button — no button
   usually means no website.
2. Click **+ Add business**, fill in name / city / phone / Instagram, and set
   **Has website? → No** (or Yes with a note like "outdated").
3. Tick **Only "no website"** to see just your best prospects.
4. Click **⬇ Export PDF** → downloads `gulf-master-list.pdf`: ALL leads on a
   single A4-landscape page, compact bordered table, businesses with **no
   website highlighted in red**. Rows and fonts shrink automatically so
   everything fits on one page.

Your list is saved to `leads.json` next to the program, so it survives restarts.

## Note on data

The app ships with two rows marked **EXAMPLE — replace me** so you can see the
format. Delete them and add real businesses you find yourself. This tool does
**not** scrape or invent business data — you research the real leads, it
organizes and exports them.
