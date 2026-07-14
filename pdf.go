package main

import (
	"bytes"
	"strings"

	"github.com/go-pdf/fpdf"
)

// sanitize maps common Unicode punctuation to Latin-1 equivalents and drops
// anything the core PDF font can't render (em dash, curly quotes, emoji…).
func sanitize(s string) string {
	s = strings.NewReplacer(
		"—", "-", "–", "-", "’", "'", "‘", "'",
		"“", "\"", "”", "\"", "…", "...", "•", "-",
	).Replace(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r <= 255 {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// fit truncates a sanitized string so it fits within width w (mm) at the
// current font, adding ".." if it had to cut. Keeps rows single-line.
func fit(pdf *fpdf.Fpdf, s string, w float64) string {
	s = sanitize(s)
	if pdf.GetStringWidth(s) <= w-1.5 {
		return s
	}
	for len(s) > 0 && pdf.GetStringWidth(s+"..") > w-1.5 {
		s = s[:len(s)-1]
	}
	return strings.TrimSpace(s) + ".."
}

// buildPDF renders ALL leads onto a SINGLE A4-landscape page with a compact,
// bordered table. Row height and font size shrink automatically to fit every
// row on one page. Businesses with NO website are highlighted.
//
// Columns: Name | Category | Country | City | Phone | Website
func buildPDF(leads []Lead, meta string) ([]byte, error) {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(10, 10, 10)
	pdf.SetAutoPageBreak(false, 0) // single page — never break
	pdf.AddPage()

	const (
		pageH   = 210.0
		left    = 10.0
		headerH = 6.5
	)

	// Title + meta.
	pdf.SetXY(left, 10)
	pdf.SetFont("Arial", "B", 15)
	pdf.SetTextColor(20, 20, 20)
	pdf.CellFormat(0, 8, "Gulf Master List - Business Leads", "", 1, "L", false, 0, "")
	pdf.SetX(left)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(0, 5, sanitize(meta), "", 1, "L", false, 0, "")
	pdf.Ln(1)

	headers := []string{"Name", "Category", "Country", "City", "Phone", "Website"}
	widths := []float64{72, 30, 34, 38, 52, 51} // sums to 277 (usable width)

	// Compute row height so all rows fit on one page, then scale the font.
	bodyTop := pdf.GetY()
	avail := (pageH - 10) - bodyTop - headerH
	n := len(leads)
	if n < 1 {
		n = 1
	}
	rowH := avail / float64(n)
	if rowH > 7 {
		rowH = 7 // don't blow up for a handful of rows
	}
	fontSize := rowH * 1.3
	if fontSize > 8 {
		fontSize = 8
	}
	if fontSize < 4 {
		fontSize = 4
	}

	// Header row.
	pdf.SetX(left)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetFillColor(28, 38, 58)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetDrawColor(205, 205, 205)
	for i, h := range headers {
		pdf.CellFormat(widths[i], headerH, h, "1", 0, "L", true, 0, "")
	}
	pdf.Ln(-1)

	if len(leads) == 0 {
		pdf.SetX(left)
		pdf.SetFont("Arial", "", 9)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, rowH, "No leads yet - add businesses in the app.", "", 1, "L", false, 0, "")
	}

	fill := false
	for _, l := range leads {
		website := "HAS SITE"
		if !l.HasWebsite {
			website = "NO SITE"
		}
		row := []string{l.Name, l.Category, l.Country, l.City, l.Phone, website}

		// Row background: NO-website rows highlighted; others alternate shading.
		if !l.HasWebsite {
			pdf.SetFillColor(255, 231, 231) // light red highlight
		} else if fill {
			pdf.SetFillColor(244, 246, 250)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}

		pdf.SetX(left)
		pdf.SetDrawColor(222, 222, 222)
		for i, c := range row {
			switch {
			case i == 5 && !l.HasWebsite:
				pdf.SetFont("Arial", "B", fontSize)
				pdf.SetTextColor(200, 40, 40) // red "NO SITE"
			case i == 5:
				pdf.SetFont("Arial", "", fontSize)
				pdf.SetTextColor(40, 140, 70) // green "HAS SITE"
			default:
				pdf.SetFont("Arial", "", fontSize)
				pdf.SetTextColor(30, 30, 30)
			}
			pdf.CellFormat(widths[i], rowH, fit(pdf, c, widths[i]), "1", 0, "L", true, 0, "")
		}
		pdf.Ln(-1)
		fill = !fill
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
