// gulf-leads: a tiny local tool to track Gulf-country hotel/restaurant leads
// for web-dev outreach. Run it, open the page, add businesses you find on
// Google Maps, flag which ones have NO website, then export to PDF.
//
// Dependency-free: standard library only. Data is stored in leads.json next
// to the program, so your list survives restarts.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Lead struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Category   string `json:"category"` // Hotel | Restaurant | Cafe | Other
	Country    string `json:"country"`  // UAE | Saudi Arabia | Qatar | Kuwait | Bahrain | Oman
	City       string `json:"city"`
	Phone      string `json:"phone"`
	Instagram  string `json:"instagram"`
	HasWebsite bool   `json:"hasWebsite"`
	SiteNote   string `json:"siteNote"` // e.g. "outdated", "delivery-app only"
	Notes      string `json:"notes"`
	CreatedAt  string `json:"createdAt"`
}

type store struct {
	mu     sync.Mutex
	path   string
	Leads  []Lead `json:"leads"`
	NextID int    `json:"nextId"`
}

func newStore(path string) *store {
	s := &store{path: path, NextID: 1}
	s.load()
	if len(s.Leads) == 0 {
		// Seed with clearly-marked EXAMPLES so the format is obvious.
		// Replace these with real businesses you research on Google Maps.
		s.Leads = []Lead{
			{ID: 1, Name: "EXAMPLE — Kerala Kitchen (replace me)", Category: "Restaurant",
				Country: "UAE", City: "Dubai", Phone: "+971 5X XXX XXXX",
				Instagram: "@example_handle", HasWebsite: false,
				SiteNote: "no website", Notes: "Found on Google Maps. Delete this sample.",
				CreatedAt: time.Now().Format("2006-01-02")},
			{ID: 2, Name: "EXAMPLE — Malabar Grand Hotel (replace me)", Category: "Hotel",
				Country: "Qatar", City: "Doha", Phone: "+974 XXXX XXXX",
				Instagram: "", HasWebsite: true,
				SiteNote: "outdated / not mobile-friendly", Notes: "Good upsell candidate.",
				CreatedAt: time.Now().Format("2006-01-02")},
		}
		s.NextID = 3
		s.save()
	}
	return s
}

func (s *store) load() {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return // no file yet — fine
	}
	_ = json.Unmarshal(b, s)
	if s.NextID == 0 {
		s.NextID = 1
	}
}

func (s *store) save() {
	b, _ := json.MarshalIndent(s, "", "  ")
	_ = os.WriteFile(s.path, b, 0644)
}

func (s *store) list() []Lead {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Lead, len(s.Leads))
	copy(out, s.Leads)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Country != out[j].Country {
			return out[i].Country < out[j].Country
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (s *store) add(l Lead) Lead {
	s.mu.Lock()
	defer s.mu.Unlock()
	l.ID = s.NextID
	s.NextID++
	if l.CreatedAt == "" {
		l.CreatedAt = time.Now().Format("2006-01-02")
	}
	s.Leads = append(s.Leads, l)
	s.save()
	return l
}

func (s *store) update(id int, l Lead) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Leads {
		if s.Leads[i].ID == id {
			l.ID = id
			l.CreatedAt = s.Leads[i].CreatedAt
			s.Leads[i] = l
			s.save()
			return true
		}
	}
	return false
}

func (s *store) existsByNameCity(name, city string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.Leads {
		if strings.EqualFold(l.Name, name) && strings.EqualFold(l.City, city) {
			return true
		}
	}
	return false
}

func (s *store) del(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Leads {
		if s.Leads[i].ID == id {
			s.Leads = append(s.Leads[:i], s.Leads[i+1:]...)
			s.save()
			return true
		}
	}
	return false
}

func listenOn(addr string) net.Listener {
	l, err := net.Listen("tcp", addr)
	if err == nil {
		return l
	}
	if strings.Contains(err.Error(), "address already in use") || strings.Contains(err.Error(), "Only one usage of each socket address") {
		fallback, ferr := net.Listen("tcp", ":0")
		if ferr == nil {
			return fallback
		}
		log.Fatal(ferr)
	}
	log.Fatal(err)
	return nil
}

func main() {
	addr := ":8080"
	if v := os.Getenv("PORT"); v != "" {
		addr = ":" + v
	}
	db := newStore("leads.json")
	listener := listenOn(addr)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, pageHTML)
	})

	http.HandleFunc("/api/leads", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, db.list())
		case http.MethodPost:
			var l Lead
			if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, db.add(l))
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	http.HandleFunc("/api/import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Country  string `json:"country"`
			City     string `json:"city"`
			Category string `json:"category"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		found, err := importFromOSM(req.City, req.Category, 80)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		added, skipped := 0, 0
		for _, l := range found {
			l.Country = req.Country
			if db.existsByNameCity(l.Name, l.City) {
				skipped++
				continue
			}
			db.add(l)
			added++
		}
		writeJSON(w, map[string]int{"found": len(found), "added": added, "skipped": skipped})
	})

	http.HandleFunc("/export.pdf", func(w http.ResponseWriter, r *http.Request) {
		// Master list: every lead, single-page dense PDF.
		rows := db.list()
		noSite := 0
		for _, l := range rows {
			if !l.HasWebsite {
				noSite++
			}
		}
		meta := fmt.Sprintf("Generated %s   -   %d businesses   -   %d with no website",
			time.Now().Format("2006-01-02"), len(rows), noSite)

		pdf, err := buildPDF(rows, meta)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="gulf-master-list.pdf"`)
		_, _ = w.Write(pdf)
	})

	http.HandleFunc("/api/leads/", func(w http.ResponseWriter, r *http.Request) {
		idStr := r.URL.Path[len("/api/leads/"):]
		id, err := strconv.Atoi(idStr)
		if err != nil {
			http.Error(w, "bad id", http.StatusBadRequest)
			return
		}
		switch r.Method {
		case http.MethodPut:
			var l Lead
			if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if !db.update(id, l) {
				http.NotFound(w, r)
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		case http.MethodDelete:
			if !db.del(id) {
				http.NotFound(w, r)
				return
			}
			writeJSON(w, map[string]bool{"ok": true})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	displayAddr := listener.Addr().String()
	if host, port, err := net.SplitHostPort(displayAddr); err == nil && (host == "" || host == "::" || host == "0.0.0.0") {
		displayAddr = "localhost:" + port
	}
	fmt.Printf("\n  Gulf Leads running →  http://%s\n", displayAddr)
	fmt.Printf("  Data file: leads.json  (add real businesses, delete the EXAMPLE rows)\n\n")
	log.Fatal(http.Serve(listener, nil))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

const pageHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Gulf Leads — Hotel & Restaurant Prospects</title>
<style>
  :root { --bg:#0f1115; --card:#171a21; --line:#262b36; --ink:#e6e9ef; --mut:#8a93a6; --acc:#4f8cff; --warn:#ffb020; --ok:#33c26a; }
  * { box-sizing:border-box; }
  body { margin:0; font:15px/1.5 system-ui,Segoe UI,Roboto,sans-serif; background:var(--bg); color:var(--ink); }
  header { padding:20px 24px; border-bottom:1px solid var(--line); display:flex; align-items:center; gap:16px; flex-wrap:wrap; }
  header h1 { font-size:18px; margin:0; }
  header .sub { color:var(--mut); font-size:13px; }
  .wrap { padding:24px; max-width:1200px; margin:0 auto; }
  .bar { display:flex; gap:12px; align-items:center; flex-wrap:wrap; margin-bottom:16px; }
  .bar .grow { flex:1; }
  button, select, input { font:inherit; }
  button { background:var(--acc); color:#fff; border:0; padding:9px 14px; border-radius:8px; cursor:pointer; }
  button.ghost { background:transparent; border:1px solid var(--line); color:var(--ink); }
  button.warn { background:var(--warn); color:#000; }
  input, select { background:var(--card); border:1px solid var(--line); color:var(--ink); padding:9px 11px; border-radius:8px; }
  .stat { color:var(--mut); font-size:13px; }
  .stat b { color:var(--ink); }
  table { width:100%; border-collapse:collapse; background:var(--card); border-radius:10px; overflow:hidden; }
  th, td { text-align:left; padding:11px 12px; border-bottom:1px solid var(--line); vertical-align:top; }
  th { font-size:12px; text-transform:uppercase; letter-spacing:.04em; color:var(--mut); }
  tr:last-child td { border-bottom:0; }
  .pill { display:inline-block; padding:2px 8px; border-radius:999px; font-size:12px; }
  .pill.no { background:rgba(255,176,32,.15); color:var(--warn); }
  .pill.yes { background:rgba(51,194,106,.15); color:var(--ok); }
  .muted { color:var(--mut); }
  .row-actions button { padding:5px 9px; font-size:13px; }
  dialog { background:var(--card); color:var(--ink); border:1px solid var(--line); border-radius:12px; padding:0; width:min(520px,92vw); }
  dialog form { padding:20px; }
  dialog h3 { margin:0 0 14px; }
  .grid { display:grid; grid-template-columns:1fr 1fr; gap:12px; }
  .grid label { display:flex; flex-direction:column; gap:5px; font-size:13px; color:var(--mut); }
  .grid label.full { grid-column:1 / -1; }
  .dlg-actions { display:flex; justify-content:flex-end; gap:10px; margin-top:16px; }
  @media print {
    header, .bar, .row-actions, .col-actions { display:none !important; }
    body { background:#fff; color:#000; }
    table { background:#fff; }
    th, td { border-color:#ccc; }
    .wrap { max-width:none; padding:0; }
    .print-title { display:block !important; }
  }
  .print-title { display:none; font-size:20px; font-weight:700; margin-bottom:4px; }
  .print-sub { display:none; color:#555; margin-bottom:16px; }
  @media print { .print-sub { display:block; } }
</style>
</head>
<body>
<header>
  <div>
    <h1>🌙 Gulf Leads</h1>
    <div class="sub">Hotel & restaurant prospects with no / weak website</div>
  </div>
</header>

<div class="wrap">
  <div class="print-title">Gulf Leads — Prospect List</div>
  <div class="print-sub" id="printMeta"></div>

  <div class="bar">
    <button onclick="openAdd()">+ Add business</button>
    <button class="ghost" onclick="openImport()">🗺 Import from map</button>
    <label class="stat"><input type="checkbox" id="onlyNoSite" onchange="render()"> Only "no website"</label>
    <select id="country" onchange="render()">
      <option value="">All countries</option>
      <option>UAE</option><option>Saudi Arabia</option><option>Qatar</option>
      <option>Kuwait</option><option>Bahrain</option><option>Oman</option>
    </select>
    <input id="search" placeholder="Search name / city…" oninput="render()" class="grow">
    <span class="stat" id="count"></span>
    <button class="ghost" onclick="exportPDF()">⬇ Export PDF</button>
  </div>

  <table>
    <thead>
      <tr>
        <th>Business</th><th>Category</th><th>Country</th><th>City</th>
        <th>Phone</th><th>Website</th><th>Notes</th><th class="col-actions">Actions</th>
      </tr>
    </thead>
    <tbody id="rows"></tbody>
  </table>
</div>

<dialog id="dlg">
  <form method="dialog" onsubmit="saveLead(event)">
    <h3 id="dlgTitle">Add business</h3>
    <input type="hidden" id="f_id">
    <div class="grid">
      <label class="full">Business name<input id="f_name" required placeholder="e.g. Malabar Palace"></label>
      <label>Category
        <select id="f_category"><option>Restaurant</option><option>Hotel</option><option>Cafe</option><option>Other</option></select>
      </label>
      <label>Country
        <select id="f_country"><option>UAE</option><option>Saudi Arabia</option><option>Qatar</option><option>Kuwait</option><option>Bahrain</option><option>Oman</option></select>
      </label>
      <label>City<input id="f_city" placeholder="Dubai"></label>
      <label>Phone / WhatsApp<input id="f_phone" placeholder="+971 …"></label>
      <label>Instagram<input id="f_instagram" placeholder="@handle"></label>
      <label>Has website?
        <select id="f_hasWebsite"><option value="false">No</option><option value="true">Yes</option></select>
      </label>
      <label class="full">Website note<input id="f_siteNote" placeholder="outdated / delivery-app only / none"></label>
      <label class="full">Notes<input id="f_notes" placeholder="Best time to contact, referral source…"></label>
    </div>
    <div class="dlg-actions">
      <button type="button" class="ghost" onclick="dlg.close()">Cancel</button>
      <button type="submit">Save</button>
    </div>
  </form>
</dialog>

<dialog id="impDlg">
  <form method="dialog" onsubmit="runImport(event)">
    <h3>🗺 Import from OpenStreetMap</h3>
    <p class="muted" style="margin-top:-6px;font-size:13px">
      Pulls real businesses (free, no API key). Big cities return the most.
      No website in the data = a lead worth pitching.
    </p>
    <div class="grid">
      <label>Country
        <select id="i_country"><option>UAE</option><option>Saudi Arabia</option><option>Qatar</option><option>Kuwait</option><option>Bahrain</option><option>Oman</option></select>
      </label>
      <label>Category
        <select id="i_category"><option>Restaurant</option><option>Hotel</option><option>Cafe</option><option>Other</option></select>
      </label>
      <label class="full">City (English name)
        <input id="i_city" list="cityList" placeholder="Dubai, Doha, Riyadh, Jeddah, Kuwait City, Manama, Muscat…" required>
        <datalist id="cityList">
          <option>Dubai</option><option>Abu Dhabi</option><option>Sharjah</option>
          <option>Doha</option><option>Riyadh</option><option>Jeddah</option>
          <option>Kuwait City</option><option>Manama</option><option>Muscat</option>
        </datalist>
      </label>
    </div>
    <div class="dlg-actions">
      <button type="button" class="ghost" onclick="impDlg.close()">Cancel</button>
      <button type="submit" id="impBtn">Import</button>
    </div>
    <div id="impStatus" class="muted" style="margin-top:10px;font-size:13px"></div>
  </form>
</dialog>

<script>
let LEADS = [];
const dlg = document.getElementById('dlg');
const impDlg = document.getElementById('impDlg');

function openImport() {
  document.getElementById('impStatus').textContent = '';
  impDlg.showModal();
}

async function runImport(e) {
  e.preventDefault();
  const btn = document.getElementById('impBtn');
  const status = document.getElementById('impStatus');
  const body = {
    country: document.getElementById('i_country').value,
    city: document.getElementById('i_city').value.trim(),
    category: document.getElementById('i_category').value,
  };
  btn.disabled = true;
  status.textContent = 'Querying OpenStreetMap… (can take 10–30s)';
  try {
    const r = await fetch('/api/import', {method:'POST', body: JSON.stringify(body)});
    if (!r.ok) { status.textContent = 'Error: ' + (await r.text()); btn.disabled = false; return; }
    const res = await r.json();
    status.textContent = ` + "`" + `Found ${res.found}, added ${res.added} new, skipped ${res.skipped} duplicates.` + "`" + `;
    btn.disabled = false;
    await load();
  } catch (err) {
    status.textContent = 'Error: ' + err.message;
    btn.disabled = false;
  }
}

async function load() {
  const r = await fetch('/api/leads');
  LEADS = await r.json();
  render();
}

function filtered() {
  const onlyNo = document.getElementById('onlyNoSite').checked;
  const country = document.getElementById('country').value;
  const q = document.getElementById('search').value.toLowerCase().trim();
  return LEADS.filter(l => {
    if (onlyNo && l.hasWebsite) return false;
    if (country && l.country !== country) return false;
    if (q && !(l.name.toLowerCase().includes(q) || (l.city||'').toLowerCase().includes(q))) return false;
    return true;
  });
}

function render() {
  const list = filtered();
  document.getElementById('count').textContent = list.length + ' of ' + LEADS.length;
  document.getElementById('printMeta').textContent =
    'Generated ' + new Date().toLocaleDateString() + ' · ' + list.length + ' businesses';
  const esc = s => (s||'').replace(/[&<>]/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;'}[c]));
  document.getElementById('rows').innerHTML = list.map(l => ` + "`" + `
    <tr>
      <td><b>${esc(l.name)}</b>${l.instagram? '<div class="muted">'+esc(l.instagram)+'</div>':''}</td>
      <td>${esc(l.category)}</td>
      <td>${esc(l.country)}</td>
      <td>${esc(l.city)}</td>
      <td>${esc(l.phone)}</td>
      <td>${l.hasWebsite
          ? '<span class="pill yes">has site</span>'
          : '<span class="pill no">no site</span>'}
          ${l.siteNote? '<div class="muted">'+esc(l.siteNote)+'</div>':''}</td>
      <td class="muted">${esc(l.notes)}</td>
      <td class="row-actions col-actions">
        <button class="ghost" onclick="openEdit(${l.id})">Edit</button>
        <button class="warn" onclick="delLead(${l.id})">Del</button>
      </td>
    </tr>` + "`" + `).join('') || '<tr><td colspan="8" class="muted">No leads yet. Click "Add business".</td></tr>';
}

function openAdd() {
  document.getElementById('dlgTitle').textContent = 'Add business';
  ['id','name','city','phone','instagram','siteNote','notes'].forEach(k => document.getElementById('f_'+k).value = '');
  document.getElementById('f_category').value = 'Restaurant';
  document.getElementById('f_country').value = 'UAE';
  document.getElementById('f_hasWebsite').value = 'false';
  dlg.showModal();
}

function openEdit(id) {
  const l = LEADS.find(x => x.id === id);
  if (!l) return;
  document.getElementById('dlgTitle').textContent = 'Edit business';
  document.getElementById('f_id').value = l.id;
  document.getElementById('f_name').value = l.name;
  document.getElementById('f_category').value = l.category || 'Restaurant';
  document.getElementById('f_country').value = l.country || 'UAE';
  document.getElementById('f_city').value = l.city || '';
  document.getElementById('f_phone').value = l.phone || '';
  document.getElementById('f_instagram').value = l.instagram || '';
  document.getElementById('f_hasWebsite').value = l.hasWebsite ? 'true' : 'false';
  document.getElementById('f_siteNote').value = l.siteNote || '';
  document.getElementById('f_notes').value = l.notes || '';
  dlg.showModal();
}

async function saveLead(e) {
  e.preventDefault();
  const id = document.getElementById('f_id').value;
  const body = {
    name: document.getElementById('f_name').value,
    category: document.getElementById('f_category').value,
    country: document.getElementById('f_country').value,
    city: document.getElementById('f_city').value,
    phone: document.getElementById('f_phone').value,
    instagram: document.getElementById('f_instagram').value,
    hasWebsite: document.getElementById('f_hasWebsite').value === 'true',
    siteNote: document.getElementById('f_siteNote').value,
    notes: document.getElementById('f_notes').value,
  };
  if (id) {
    await fetch('/api/leads/' + id, {method:'PUT', body: JSON.stringify(body)});
  } else {
    await fetch('/api/leads', {method:'POST', body: JSON.stringify(body)});
  }
  dlg.close();
  load();
}

async function delLead(id) {
  if (!confirm('Delete this lead?')) return;
  await fetch('/api/leads/' + id, {method:'DELETE'});
  load();
}

function exportPDF() {
  // Downloads the master list: ALL leads on a single-page PDF (gulf-master-list.pdf).
  window.location = '/export.pdf';
}

load();
</script>
</body>
</html>`
